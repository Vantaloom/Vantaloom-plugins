package filehistory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"vantaloom.dev/sdk/go/config"
)

type Journal struct {
	Operation, State, Digest string
	Changes                  []RollbackPath
}
type WriteProgress func(done, total int64)

func (l *Ledger) journalPath(name string) string {
	return filepath.Join(filepath.Dir(l.path), name+".json")
}
func (l *Ledger) readJournal(name string) (*Journal, error) {
	b, e := os.ReadFile(l.journalPath(name))
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var j Journal
	if e = json.Unmarshal(b, &j); e != nil {
		return nil, e
	}
	if j.Operation == "" || j.State == "" {
		return nil, errors.New("invalid rollback journal")
	}
	return &j, nil
}
func (l *Ledger) Journal() (*Journal, error) {
	j, e := l.readJournal("rollback-pending")
	if j != nil || e != nil {
		return j, e
	}
	return l.readJournal("undo-state")
}
func (l *Ledger) writeJournal(name string, j *Journal) error {
	b, e := json.Marshal(j)
	if e != nil {
		return e
	}
	return config.WriteFileAtomic(l.journalPath(name), b, 0600)
}

func (l *Ledger) ApplyRollback(ctx context.Context, plan RollbackPlan, choices map[string]Selection, id string, progress WriteProgress) error {
	if id == "" || plan.Digest == "" || plan.LedgerBytes != l.Size() {
		return errors.New("stale rollback preview")
	}
	pending, e := l.readJournal("rollback-pending")
	if e != nil {
		return e
	}
	if pending != nil {
		return errors.New("interrupted rollback pending")
	}
	if prev, err := l.readJournal("undo-state"); err != nil {
		return err
	} else if prev != nil && prev.Operation == id && prev.Digest == plan.Digest && prev.State == "committed" {
		return nil
	}
	rows, e := plan.Chosen(choices)
	if e != nil {
		return e
	}
	j := &Journal{Operation: id, State: "applying", Digest: plan.Digest, Changes: rows}
	// Backup all originals before the first replacement. Never infer ownership
	// from an absent directory or invent missing parent directories.
	if e = processRows(ctx, rows, false, nil, func(r *RollbackPath) error {
		cur, data, e := readCurrent(ctx, r.Root, r.Path)
		if e != nil || !sameRollbackState(cur, r.Current) {
			return fmt.Errorf("changed before backup: %s", r.Path)
		}
		if cur.Exists && !cur.IsDir {
			sha, err := l.store.Put(data)
			if err != nil {
				return err
			}
			r.Current.ObjectRef = ObjectRefForSHA(sha)
		}
		if r.Target.Exists && !r.Target.IsDir {
			body, err := l.store.ReadSnapshot(r.Target)
			if err != nil || sha256Hex(body) != r.Target.SHA256 {
				return fmt.Errorf("missing preimage: %s", r.Path)
			}
			if r.Target.Mode == 0 {
				r.Target.Mode = cur.Mode
				if r.Target.Mode == 0 {
					r.Target.Mode = 0600
				}
			}
		}
		return nil
	}); e != nil {
		return e
	}
	if e = l.writeJournal("rollback-pending", j); e != nil {
		return e
	}
	if e = processRows(ctx, rows, false, progress, func(r *RollbackPath) error {
		if err := l.replace(ctx, r.Root, r.Path, r.Current, r.Target); err != nil {
			return fmt.Errorf("rollback interrupted at %s: %w", r.Path, err)
		}
		return nil
	}); e != nil {
		return e
	}
	j.State = "committed"
	if e = l.writeJournal("undo-state", j); e != nil {
		return e
	}
	if e = os.Remove(l.journalPath("rollback-pending")); e != nil {
		return e
	}
	// Retain externally overwritten versions in the normal version browser.
	var audit []MutationChange
	for _, r := range rows {
		if r.Conflict {
			audit = append(audit, MutationChange{MachineID: LocalMachineID, Path: r.Path, Before: r.Current, After: r.Target, Kind: changeKind(r.Current.Exists, r.Target.Exists)})
		}
	}
	if len(audit) > 0 {
		return l.Append(&MutationRecord{RunID: id, Operation: "rollback-audit", ToolName: "vantaloom_rollback", Status: "completed", Changes: audit})
	}
	return nil
}

// Recover or undo only if each affected path still agrees with a valid state
// of this transaction. A later edit never becomes part of an implicit undo.
func (l *Ledger) UndoRollback(ctx context.Context, id string, checkOnly bool, progress WriteProgress) error {
	j, e := l.Journal()
	if e != nil {
		return e
	}
	if j == nil || j.Operation != id {
		return errors.New("no matching undo slot")
	}
	if j.State == "undone" {
		return nil
	}
	if j.State != "committed" && j.State != "applying" && j.State != "undoing" {
		return errors.New("invalid journal state")
	}
	if e = processRows(ctx, j.Changes, true, nil, func(r *RollbackPath) error {
		cur, _, err := readCurrent(ctx, r.Root, r.Path)
		if err != nil {
			return err
		}
		if j.State != "committed" && sameRollbackState(cur, r.Current) {
			return nil
		}
		if !sameRollbackState(cur, r.Target) {
			return fmt.Errorf("changed after rollback: %s", r.Path)
		}
		if r.Current.Exists && !r.Current.IsDir {
			raw, err := l.store.ReadSnapshot(r.Current)
			if err != nil || sha256Hex(raw) != r.Current.SHA256 {
				return fmt.Errorf("undo content missing: %s", r.Path)
			}
		}
		return nil
	}); e != nil {
		return e
	}
	if checkOnly {
		return nil
	}
	j.State = "undoing"
	if e = l.writeJournal("rollback-pending", j); e != nil {
		return e
	}
	if e = processRows(ctx, j.Changes, true, progress, func(r *RollbackPath) error {
		cur, _, err := readCurrent(ctx, r.Root, r.Path)
		if err != nil {
			return err
		}
		if sameRollbackState(cur, r.Current) {
			return nil
		}
		return l.replace(ctx, r.Root, r.Path, r.Target, r.Current)
	}); e != nil {
		return e
	}
	prev, err := l.readJournal("undo-state")
	if err != nil {
		return err
	}
	if prev == nil || prev.Operation == id {
		j.State = "undone"
		if e = l.writeJournal("undo-state", j); e != nil {
			return e
		}
	}
	return os.Remove(l.journalPath("rollback-pending"))
}

func (l *Ledger) replace(ctx context.Context, root, path string, from, to FileSnapshot) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	check := func() error {
		cur, _, e := readCurrent(ctx, root, path)
		if e != nil {
			return e
		}
		if !sameRollbackState(cur, from) {
			return errors.New("disk changed since preview")
		}
		return nil
	}
	if !to.Exists || to.IsDir {
		if e := check(); e != nil {
			return e
		}
	} else if e := checkPath(root, path); e != nil {
		return e
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return e
	}
	defer r.Close()
	rel, e := filepath.Rel(root, path)
	if e != nil {
		return e
	}
	if !to.Exists {
		return r.Remove(rel)
	}
	mode := os.FileMode(to.Mode).Perm()
	if to.IsDir {
		if !from.Exists {
			if mode == 0 {
				mode = 0700
			}
			return r.Mkdir(rel, mode)
		}
		return r.Chmod(rel, mode)
	}
	data, e := l.store.ReadSnapshot(to)
	if e != nil {
		return e
	}
	if sha256Hex(data) != to.SHA256 {
		return errors.New("invalid object checksum")
	}
	name := filepath.Join(filepath.Dir(rel), ".vtl-restore-"+NewMutationID())
	f, e := r.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer r.Remove(name)
	n, e := f.Write(data)
	if e == nil && n != len(data) {
		e = io.ErrShortWrite
	}
	if e == nil {
		e = f.Chmod(mode)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	for attempt := 0; attempt < 5; attempt++ {
		if e = check(); e != nil {
			return e
		}
		if !from.Exists {
			// Link is exclusive, avoiding replacement of a concurrently created file.
			e = r.Link(name, rel)
		} else {
			e = r.Rename(name, rel)
		}
		if e == nil || runtime.GOOS != "windows" || os.IsExist(e) {
			return e
		}
		time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
	}
	return e
}
func CollectRollbackRefs(path string, refs map[string]bool) error {
	if !strings.HasSuffix(path, ".json") {
		return nil
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return e
	}
	var j Journal
	if e = json.Unmarshal(b, &j); e != nil {
		return e
	}
	if j.State == "undone" {
		return nil
	}
	for _, r := range j.Changes {
		for _, s := range []FileSnapshot{r.Current, r.Target} {
			if sha, ok := ParseObjectRef(s.ObjectRef); ok {
				refs[sha] = true
			}
		}
	}
	return nil
}
