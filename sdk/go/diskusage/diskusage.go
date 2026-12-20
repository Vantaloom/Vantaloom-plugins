// Package diskusage measures how much a directory tree holds — the content size and the space it really takes on disk —
// using each platform's fast path (see walk_windows.go / walk_other.go). Storage providers (`storage.usage.*`) use it
// to report what they keep under the data directory.
//
// Symbolic links, junctions and other reparse points count as entries but are never followed. A hard-linked file is
// counted wherever it appears (a forked conversation's attachments are hard links), so per-owner sizes are right and a
// sum over owners can exceed what the disk really holds.
package diskusage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
)

// Size is what a directory tree (or a single file) holds.
type Size struct {
	// Logical is the sum of the files' content sizes.
	Logical uint64
	// Allocated is the space the files take on disk (cluster / block rounded; smaller for compressed or sparse files).
	Allocated uint64
	// Files counts regular files (directories and links are not counted).
	Files uint64
}

// Add accumulates o into s.
func (s *Size) Add(o Size) {
	s.Logical += o.Logical
	s.Allocated += o.Allocated
	s.Files += o.Files
}

// Of measures path: a directory is walked, a file is measured on its own. A path that does not exist is an error
// (errors.Is(err, fs.ErrNotExist)); callers that treat "not there" as empty check for it themselves.
func Of(path string) (Size, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return Size{}, err
	}
	if !st.IsDir() {
		return fileSize(path, st), nil
	}
	var total Size
	if err := walkDir(path, &total); err != nil {
		return total, err
	}
	return total, nil
}

// OfOrEmpty is Of where a missing path is simply empty.
func OfOrEmpty(path string) (Size, error) {
	s, err := Of(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Size{}, nil
	}
	return s, err
}

// Result is one path's measurement from Many.
type Result struct {
	Path string
	Size Size
	Err  error
}

// Many measures paths concurrently (at most workers at once, at least 1) and returns results in the input order.
// Missing paths are empty. Cancelling ctx stops starting new paths; their results carry ctx.Err().
func Many(ctx context.Context, paths []string, workers int) []Result {
	if workers < 1 {
		workers = 1
	}
	out := make([]Result, len(paths))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, max(1, len(paths))) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if err := ctx.Err(); err != nil {
					out[i] = Result{Path: paths[i], Err: err}
					continue
				}
				s, err := OfOrEmpty(paths[i])
				if err != nil {
					err = fmt.Errorf("measure %s: %w", paths[i], err)
				}
				out[i] = Result{Path: paths[i], Size: s, Err: err}
			}
		}()
	}
	for i := range paths {
		next <- i
	}
	close(next)
	wg.Wait()
	return out
}
