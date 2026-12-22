package filehistory

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// Skip rendering-only diffs and command arguments. A large full record is
// never kept in memory across callbacks. Truncated trailing writes are ignored.
type RollbackRecord struct {
	ID, RunID, Operation, ToolName, Status string
	CreatedAt                              time.Time
	RunStartedAt                           *time.Time
	Changes                                []struct {
		MachineID, Path, Kind string
		Before, After         FileSnapshot
	}
}

func (l *Ledger) StreamChanges(ctx context.Context, offset int64, visit func(*RollbackRecord) error, progress func(int64, int64)) error {
	f, e := os.Open(l.path)
	if errors.Is(e, os.ErrNotExist) {
		return nil
	}
	if e != nil {
		return e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return e
	}
	if offset < 0 || offset > st.Size() {
		return errors.New("filehistory: ledger replaced")
	}
	if _, e = f.Seek(offset, 0); e != nil {
		return e
	}
	b := bufio.NewReaderSize(io.LimitReader(f, st.Size()-offset), 128<<10)
	var row RollbackRecord
	var extra []byte
	last := offset
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		line, err := b.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			extra = append(extra, line...)
			continue
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		if len(extra) != 0 {
			line = append(extra, line...)
			extra = extra[:0]
		}
		if len(line) == 0 && err == io.EOF {
			break
		}
		// Reset omitted fields when reusing slices, including embedded snapshots.
		clear(row.Changes)
		row = RollbackRecord{Changes: row.Changes[:0]}
		if e := json.Unmarshal(line, &row); e != nil {
			if err == io.EOF {
				break
			}
			return fmt.Errorf("filehistory: corrupt ledger at %d: %w", offset, e)
		}
		if e := visit(&row); e != nil {
			return e
		}
		offset += int64(len(line))
		if progress != nil && (offset-last > 2<<20 || offset == st.Size()) {
			progress(offset, st.Size())
			last = offset
		}
		if err == io.EOF {
			break
		}
	}
	return nil
}
func (l *Ledger) Size() int64 {
	if s, e := os.Stat(l.path); e == nil {
		return s.Size()
	}
	return 0
}

type RollbackSpan struct {
	Path                                        string
	Before, After                               FileSnapshot
	Explicit, Discontinuous, Observed, TypeFlip bool
	First                                       time.Time
}

func (l *Ledger) RollbackSpans(ctx context.Context, rounds map[string]bool, cutoff time.Time, progress func(int64, int64)) (map[string]*RollbackSpan, error) {
	spans := map[string]*RollbackSpan{}
	e := l.StreamChanges(ctx, 0, func(r *RollbackRecord) error {
		if r.Status == "failed" || r.Operation == "rollback-audit" {
			return nil
		}
		when := r.CreatedAt
		if r.RunStartedAt != nil {
			when = *r.RunStartedAt
		}
		// Stable IDs take precedence over wall clocks. Orphaned rounds after
		// a context-only cut are carried forward by the caller's retained ID set.
		if !rounds[r.RunID] && (r.RunID != "" || cutoff.IsZero() || when.Before(cutoff)) {
			return nil
		}
		for _, c := range r.Changes {
			if NormalizeMachineID(c.MachineID) != LocalMachineID {
				continue
			}
			key := comparePath(c.Path)
			v := spans[key]
			if v == nil {
				v = &RollbackSpan{Path: c.Path, Before: c.Before, First: when}
				spans[key] = v
			} else {
				if !sameRollbackState(v.After, c.Before) {
					v.Discontinuous = true
				}
				if when.Before(v.First) {
					v.First = when
					v.Before = c.Before
				}
			}
			if c.Before.Exists && c.After.Exists && c.Before.IsDir != c.After.IsDir {
				v.TypeFlip = true
			}
			if r.Operation == RunDiffOperation || r.Operation == "command" || r.RunID == "" {
				v.Observed = true
			} else {
				v.Explicit = true
			}
			if !strings.EqualFold(v.Path, c.Path) {
				v.Discontinuous = true
			}
			v.After = c.After
		}
		return nil
	}, progress)
	return spans, e
}
func sameRollbackState(a, b FileSnapshot) bool {
	if a.Exists != b.Exists {
		return false
	}
	if !a.Exists {
		return true
	}
	if a.IsDir != b.IsDir {
		return false
	}
	if a.Mode != 0 && b.Mode != 0 && a.Mode != b.Mode {
		return false
	}
	return a.IsDir || (a.SHA256 != "" && a.SHA256 == b.SHA256)
}
