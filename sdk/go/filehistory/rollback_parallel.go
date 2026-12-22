package filehistory

import (
	"context"
	"errors"
	"sync"
)

// Only independent regular files run concurrently. Directory operations are
// barriers in plan order (and in reverse order for undo). Wait for writers
// on failure, so the journal can be replayed without overlapping old writes.
func processRows(ctx context.Context, rows []RollbackPath, reverse bool, progress WriteProgress, work func(*RollbackPath) error) error {
	count := int64(0)
	update := func() {
		count++
		if progress != nil {
			progress(count, int64(len(rows)))
		}
	}
	get := func(i int) *RollbackPath {
		if reverse {
			i = len(rows) - 1 - i
		}
		return &rows[i]
	}
	serial := func(v *RollbackPath) bool {
		return v.Target.IsDir || v.Current.IsDir || v.Target.Size > 2<<20 || v.Current.Size > 2<<20
	}
	for i := 0; i < len(rows); {
		if err := ctx.Err(); err != nil {
			return err
		}
		if serial(get(i)) {
			if err := work(get(i)); err != nil {
				return err
			}
			update()
			i++
			continue
		}
		limit := i
		for limit < len(rows) && !serial(get(limit)) {
			limit++
		}
		start := i
		var mu sync.Mutex
		var wg sync.WaitGroup
		var failed error
		for range min(4, limit-i) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					mu.Lock()
					if start >= limit || failed != nil || ctx.Err() != nil {
						mu.Unlock()
						return
					}
					v := get(start)
					start++
					mu.Unlock()
					e := work(v)
					mu.Lock()
					if e != nil {
						failed = errors.Join(failed, e)
					} else {
						update()
					}
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if failed != nil {
			return failed
		}
		if e := ctx.Err(); e != nil {
			return e
		}
		i = limit
	}
	return nil
}
