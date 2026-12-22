package filehistory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type RollbackPath struct {
	Key, Root, Path, Action, Reason, Preference string
	Decision                                    Decision
	Current, Target, Expected                   FileSnapshot
	Selected, Conflict, Blocked                 bool
}
type RollbackPlan struct {
	Paths       []RollbackPath
	Digest      string
	Excluded    int
	LedgerBytes int64
}
type RollbackOptions struct {
	Roots       []string
	Rounds      []string
	Cutoff      time.Time
	Preferences map[string]string
	Scores      map[string]Decision
	Progress    func(phase string, done, total int64)
	Filter      *Filter
}
type Selection struct{ Include, Overwrite bool }

func Digest(v any) string            { raw, _ := json.Marshal(v); return sha256Hex(raw) }
func RollbackKey(path string) string { return sha256Hex([]byte(comparePath(filepath.Clean(path)))) }
func within(root, path string) bool {
	rel, e := filepath.Rel(root, path)
	return e == nil && rel != "." && filepath.IsLocal(rel)
}
func fileRoot(roots []string, path string) string {
	var best string
	for _, root := range roots {
		if len(root) > len(best) && filepath.IsAbs(root) && filepath.Dir(root) != root && within(root, path) {
			best = root
		}
	}
	return best
}
func preference(prefs map[string]string, root, path string) string {
	for p := filepath.Clean(path); within(root, p); p = filepath.Dir(p) {
		if v := prefs[RollbackKey(p)]; v != "" {
			return v
		}
	}
	return ""
}

// Reject a symlink in ANY component, including the root. os.Root also
// constrains final operations when a parent is concurrently replaced.
func checkPath(root, path string) error { return checkParents(root, path, nil) }
func checkParents(root, path string, cache *sync.Map) error {
	if root == "" || IsProtectedPath(path) || !filepath.IsAbs(path) || !within(root, path) || filepath.Clean(path) != path {
		return errors.New("outside_scope")
	}
	for p := path; ; p = filepath.Dir(p) {
		if cache != nil && p != path {
			if _, ok := cache.Load(p); ok {
				break
			}
		}
		info, e := os.Lstat(p)
		if e != nil && !os.IsNotExist(e) {
			return e
		}
		if e == nil {
			if info.Mode()&os.ModeSymlink != 0 || (!info.Mode().IsRegular() && !info.IsDir()) {
				return errors.New("link")
			}
			if p != path && !info.IsDir() {
				return errors.New("type_flip")
			}
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	if cache != nil {
		cache.Store(filepath.Dir(path), true)
	}
	return nil
}

func readCurrent(ctx context.Context, root, path string) (FileSnapshot, []byte, error) {
	return inspectCurrent(ctx, root, path, nil)
}
func inspectCurrent(ctx context.Context, root, path string, cache *sync.Map) (FileSnapshot, []byte, error) {
	if e := checkParents(root, path, cache); e != nil {
		return FileSnapshot{}, nil, e
	}
	r, e := os.OpenRoot(root)
	if e != nil {
		return FileSnapshot{}, nil, e
	}
	defer r.Close()
	rel, _ := filepath.Rel(root, path)
	st, e := r.Lstat(rel)
	if errors.Is(e, os.ErrNotExist) {
		return FileSnapshot{}, nil, nil
	}
	if e != nil {
		return FileSnapshot{}, nil, e
	}
	s := FileSnapshot{Exists: true, Mode: uint32(st.Mode().Perm()), IsDir: st.IsDir(), Size: st.Size()}
	if st.IsDir() {
		s.Size = 0
		return s, nil, nil
	}
	if !st.Mode().IsRegular() || st.Size() > maxObjectBytes {
		return s, nil, errors.New("oversize_or_special")
	}
	if e = ctx.Err(); e != nil {
		return s, nil, e
	}
	f, e := r.Open(rel)
	if e != nil {
		return s, nil, e
	}
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, maxObjectBytes+1))
	if e != nil {
		return s, nil, e
	}
	now, e := f.Stat()
	if e != nil || !os.SameFile(now, st) || int64(len(data)) != st.Size() || !st.ModTime().Equal(now.ModTime()) {
		return s, nil, errors.New("changed_while_reading")
	}
	s.SHA256 = sha256Hex(data)
	return s, data, nil
}

func (l *Ledger) PlanRollback(ctx context.Context, opt RollbackOptions) (RollbackPlan, error) {
	plan := RollbackPlan{LedgerBytes: l.Size()}
	progress := func(phase string, i, n int64) {
		if opt.Progress != nil {
			opt.Progress(phase, i, n)
		}
	}
	ids := map[string]bool{}
	for _, id := range opt.Rounds {
		ids[id] = true
	}
	spans, e := l.previewSpans(ctx, ids, opt.Cutoff, func(i, n int64) { progress("ledger", i, n) })
	if e != nil {
		return plan, e
	}
	tracks := map[string]bool{}
	for _, root := range opt.Roots {
		for k := range TrackedFiles(ctx, root) {
			tracks[k] = true
		}
	}
	// Bound concurrent disk reads. Hash checks still run again under the
	// write fence. Keep decoded preimages out of the result and progress data.
	var parents, objects sync.Map
	inspect := func(key string, v *RollbackSpan) RollbackPath {
		p := RollbackPath{Root: fileRoot(opt.Roots, v.Path), Path: v.Path, Key: RollbackKey(v.Path), Target: v.Before, Expected: v.After, Action: "restore"}
		if !v.Before.Exists {
			p.Action = "delete"
			if v.After.IsDir {
				p.Action = "rmdir"
			}
		} else if v.Before.IsDir {
			p.Action = "mkdir"
		}
		cur, data, err := inspectCurrent(ctx, p.Root, v.Path, &parents)
		p.Current = cur
		p.Preference = preference(opt.Preferences, p.Root, v.Path)
		isDir := cur.IsDir || v.Before.IsDir || v.After.IsDir
		p.Decision = Classify(v.Path, isDir, tracks[key], v.Explicit, data)
		if p.Decision.Source == "heuristic" {
			if score, ok := opt.Scores[p.Key]; ok {
				p.Decision = score
			}
		}
		rel, _ := filepath.Rel(p.Root, v.Path)
		if opt.Filter != nil && p.Root != "" && !tracks[key] && opt.Filter.Skip(p.Root, filepath.ToSlash(rel), isDir) {
			p.Decision = Decision{"rule", "ignored", 0, confidence(1), true}
		}
		switch {
		case !v.Before.Exists && !v.After.Exists:
			p.Blocked = true
			p.Reason = "unchanged"
		case err != nil:
			p.Blocked = true
			p.Reason = err.Error()
		case v.TypeFlip || cur.Exists && (cur.IsDir != v.After.IsDir && v.After.Exists || cur.IsDir != v.Before.IsDir && v.Before.Exists):
			p.Blocked = true
			p.Reason = "type_flip"
		case sameRollbackState(cur, v.Before):
			p.Blocked = true
			p.Reason = "unchanged"
		case v.Before.Exists && !v.Before.IsDir && (v.Before.ObjectRef == "" || v.Before.Unsaved || v.Before.SHA256 == ""):
			p.Blocked = true
			p.Reason = "missing_snapshot"
		case (v.After.Exists && !v.After.IsDir && v.After.SHA256 == ""):
			p.Blocked = true
			p.Reason = "missing_fingerprint"
		default:
			if v.Before.Exists && !v.Before.IsDir {
				id := v.Before.ObjectRef + "|" + v.Before.SHA256
				compiled, cached := objects.Load(id)
				valid := true
				if !cached {
					raw, readErr := l.store.ReadSnapshot(v.Before)
					valid = readErr == nil && sha256Hex(raw) == v.Before.SHA256
					if valid {
						compiled = IsBuildBinary(raw)
						objects.Store(id, compiled)
					}
				}
				if !valid {
					p.Blocked = true
					p.Reason = "missing_snapshot"
				} else if compiled == true {
					p.Decision = Decision{"rule", "compiled", 0, confidence(1), true}
				}
			}
			if !p.Blocked {
				p.Conflict = v.Discontinuous || !sameRollbackState(cur, v.After)
				switch {
				case p.Preference == "ignore":
					p.Reason = "user_ignore"
				case p.Conflict:
					p.Reason = "external"
				case v.Observed && !v.Before.Exists:
					p.Reason = "unattributed"
				case p.Preference == "keep":
					p.Reason = "user_keep"
					p.Selected = true
				case p.Decision.Excluded:
					p.Reason = p.Decision.Reason
				case v.Observed:
					p.Reason = "unattributed"
				default:
					p.Selected = true
					p.Reason = p.Decision.Reason
				}
			}
		}
		return p
	}
	queue := make(chan string)
	results := make(chan RollbackPath, 8)
	var workers sync.WaitGroup
	for range min(4, len(spans)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for key := range queue {
				if ctx.Err() != nil {
					return
				}
				results <- inspect(key, spans[key])
			}
		}()
	}
	go func() {
		defer close(queue)
		for k := range spans {
			select {
			case queue <- k:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() { workers.Wait(); close(results) }()
	for p := range results {
		if p.Decision.Excluded || p.Preference == "ignore" {
			plan.Excluded++
		}
		plan.Paths = append(plan.Paths, p)
		n := len(plan.Paths)
		if n%64 == 0 || n == len(spans) {
			progress("inspect", int64(n), int64(len(spans)))
		}
	}
	if err := ctx.Err(); err != nil {
		return plan, err
	}
	if opt.Filter != nil && opt.Filter.Err() != nil {
		return plan, opt.Filter.Err()
	}
	sort.Slice(plan.Paths, func(i, j int) bool { return plan.Paths[i].Path < plan.Paths[j].Path })
	if plan.LedgerBytes != l.Size() {
		return plan, fmt.Errorf("ledger changed during preview")
	}
	// Exclude live advisory scoring from the confirmation digest. A change of
	// selection, disk content, root, order or stored snapshots invalidates it.
	identity := make([]any, 0, len(plan.Paths))
	for _, p := range plan.Paths {
		identity = append(identity, []any{p.Key, p.Root, p.Current, p.Target, p.Expected, p.Selected, p.Conflict, p.Blocked, p.Preference})
	}
	plan.Digest = Digest([]any{opt.Rounds, opt.Roots, plan.LedgerBytes, identity})
	return plan, nil
}

func (p RollbackPlan) Chosen(choices map[string]Selection) ([]RollbackPath, error) {
	var rows []RollbackPath
	removals := map[string]bool{}
	for _, r := range p.Paths {
		sel, custom := choices[r.Key]
		if custom {
			r.Selected = sel.Include
		}
		if !r.Selected {
			continue
		}
		if r.Blocked || r.Conflict && !sel.Overwrite {
			return nil, fmt.Errorf("cannot overwrite %s without confirmation", r.Path)
		}
		rows = append(rows, r)
		if !r.Target.Exists {
			removals[comparePath(r.Path)] = true
		}
	}
	for _, r := range rows {
		if r.Action != "rmdir" {
			continue
		}
		entries, e := os.ReadDir(r.Path)
		if e != nil {
			return nil, e
		}
		for _, child := range entries {
			if !removals[comparePath(filepath.Join(r.Path, child.Name()))] {
				return nil, fmt.Errorf("directory not empty: %s", r.Path)
			}
		}
	}
	// Create parents first, then files, then remove empty directories deepest first.
	rank := func(p RollbackPath) int {
		switch p.Action {
		case "mkdir":
			return 0
		case "rmdir":
			return 2
		}
		return 1
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if rank(a) != rank(b) {
			return rank(a) < rank(b)
		}
		if a.Action == "rmdir" {
			return len(a.Path) > len(b.Path)
		}
		return len(a.Path) < len(b.Path)
	})
	return rows, nil
}
