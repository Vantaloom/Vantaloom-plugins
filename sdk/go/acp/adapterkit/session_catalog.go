package adapterkit

// The list behind 「导入已有会话」(L45): every adapter finds its session files (stat only), peeks each one for what a
// list row shows (id, title, folder), and pages the result. The peeks are cached for the life of the adapter process
// by path + size + modification time, so a store of thousands of sessions is read once and then answered from memory.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
	"vantaloom.dev/sdk/go/fsutil"
)

// SessionFile is one candidate session file an adapter found in its store.
type SessionFile struct {
	Path    string
	Size    int64
	ModTime time.Time
}

// SessionPeek is what an adapter reads from a session file for its list row.
type SessionPeek struct {
	ID    string
	Title string
	Cwd   string
	// Hidden: not a session of the user's own (a sub-agent's transcript, a file with no user message): not listed.
	Hidden bool
	// Extra carries adapter data from the peek to the adapter's own grouping (Codex pages of one thread).
	Extra any
}

// SessionEntry is one listed session: its (newest) file and what the peek read. Size may be the sum of several
// files when an adapter folds pages of one session together.
type SessionEntry struct {
	SessionFile
	SessionPeek
}

// SessionPeeker reads one file's list row. A file that vanished between the scan and the peek is skipped; any other
// error fails the whole list (with the file named), never an empty list.
type SessionPeeker func(path string) (SessionPeek, error)

// SessionCatalog caches peeks by path + size + modification time.
type SessionCatalog struct {
	mu    sync.Mutex
	cache map[string]cachedSessionPeek
}

type cachedSessionPeek struct {
	size int64
	mod  time.Time
	peek SessionPeek
}

// NewSessionCatalog returns an empty catalog (one per adapter process).
func NewSessionCatalog() *SessionCatalog {
	return &SessionCatalog{cache: map[string]cachedSessionPeek{}}
}

const sessionPeekWorkers = 8

// Peek reads the list rows of files (cached ones from memory, the rest by up to 8 readers at once), in input order.
func (c *SessionCatalog) Peek(ctx context.Context, files []SessionFile, peek SessionPeeker) ([]SessionEntry, error) {
	out := make([]SessionEntry, len(files))
	ok := make([]bool, len(files))
	var todo []int
	c.mu.Lock()
	for i, f := range files {
		if hit, found := c.cache[f.Path]; found && hit.size == f.Size && hit.mod.Equal(f.ModTime) {
			out[i], ok[i] = SessionEntry{SessionFile: f, SessionPeek: hit.peek}, true
			continue
		}
		todo = append(todo, i)
	}
	c.mu.Unlock()

	if len(todo) > 0 {
		jobs := make(chan int)
		var (
			wg       sync.WaitGroup
			errMu    sync.Mutex
			firstErr error
		)
		workers := min(sessionPeekWorkers, len(todo), max(1, runtime.NumCPU()))
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range jobs {
					f := files[i]
					p, err := peek(f.Path)
					if err != nil {
						if errors.Is(err, fs.ErrNotExist) {
							continue
						}
						errMu.Lock()
						if firstErr == nil {
							firstErr = fmt.Errorf("read %s: %w", f.Path, err)
						}
						errMu.Unlock()
						continue
					}
					out[i], ok[i] = SessionEntry{SessionFile: f, SessionPeek: p}, true
					c.mu.Lock()
					c.cache[f.Path] = cachedSessionPeek{size: f.Size, mod: f.ModTime, peek: p}
					c.mu.Unlock()
				}
			}()
		}
	feed:
		for _, i := range todo {
			select {
			case jobs <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(jobs)
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if firstErr != nil {
			return nil, firstErr
		}
	}

	entries := make([]SessionEntry, 0, len(files))
	for i := range out {
		if ok[i] {
			entries = append(entries, out[i])
		}
	}
	return entries, nil
}

// StatSessionFile stats one candidate (a file that is gone or a folder is not a candidate).
func StatSessionFile(path string) (SessionFile, bool, error) {
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return SessionFile{}, false, nil
	}
	if err != nil {
		return SessionFile{}, false, err
	}
	if st.IsDir() || st.Size() == 0 {
		return SessionFile{}, false, nil
	}
	return SessionFile{Path: path, Size: st.Size(), ModTime: st.ModTime()}, true, nil
}

// PageSessions drops hidden entries, keeps those of the requested folder and search words, sorts newest first and
// returns the requested page with the total that matched.
func PageSessions(entries []SessionEntry, runtimeID string, storeDirs []string, req *acphostv1.AcpAdapterServiceListExternalSessionsRequest) *acphostv1.AcpAdapterServiceListExternalSessionsResponse {
	cwd := strings.TrimSpace(req.GetWorkspaceCwd())
	query := strings.ToLower(strings.TrimSpace(req.GetQuery()))
	kept := make([]SessionEntry, 0, len(entries))
	for _, e := range entries {
		if e.Hidden {
			continue
		}
		if cwd != "" && !fsutil.SameWorkspacePathForOS(runtime.GOOS, e.Cwd, cwd) {
			continue
		}
		if query != "" && !sessionMatches(e, query) {
			continue
		}
		kept = append(kept, e)
	}
	slices.SortStableFunc(kept, func(a, b SessionEntry) int {
		if c := b.ModTime.Compare(a.ModTime); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	total := len(kept)
	offset := min(int(req.GetOffset()), total)
	end := total
	if limit := int(req.GetLimit()); limit > 0 {
		end = min(offset+limit, total)
	}
	out := make([]*acphostv1.ExternalSessionSummary, 0, end-offset)
	for _, e := range kept[offset:end] {
		out = append(out, &acphostv1.ExternalSessionSummary{
			SessionId:       e.ID,
			RuntimeId:       runtimeID,
			Title:           e.Title,
			Cwd:             e.Cwd,
			SourcePath:      e.Path,
			UpdatedAtUnixMs: e.ModTime.UnixMilli(),
			SizeBytes:       uint64(max(e.Size, 0)),
		})
	}
	return &acphostv1.AcpAdapterServiceListExternalSessionsResponse{
		Sessions:  out,
		Total:     uint32(total),
		StoreDirs: slices.Clone(storeDirs),
	}
}

func sessionMatches(e SessionEntry, lowerQuery string) bool {
	for _, field := range []string{e.Title, e.Cwd, e.ID} {
		if strings.Contains(strings.ToLower(field), lowerQuery) {
			return true
		}
	}
	return false
}

// OverrideEnvOr is a store location the user may set per agent: the agent's own extra environment variable first, then
// this process's environment, then def.
func OverrideEnvOr(ov *acphostv1.RuntimeOverrideConfig, name, def string) string {
	if ov != nil {
		if v := strings.TrimSpace(ov.GetExtraEnv()[name]); v != "" {
			return v
		}
	}
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return def
}

// SessionStoreOverride is the session store folder the user chose for this agent in the import dialog (L54), resolved:
// the folder itself, or its child `child` (e.g. "projects", "sessions", "brain") when the user picked the level above
// and that child exists. set is false when none was chosen. A chosen path that is not a folder is an error — never the
// default store.
func SessionStoreOverride(ov *acphostv1.RuntimeOverrideConfig, child string) (dir string, set bool, err error) {
	chosen := strings.TrimSpace(ov.GetSessionStoreDir())
	if chosen == "" {
		return "", false, nil
	}
	st, err := os.Stat(chosen)
	if err != nil || !st.IsDir() {
		return "", true, fmt.Errorf("session store %s does not exist or is not a folder", chosen)
	}
	if child != "" && !strings.EqualFold(filepath.Base(filepath.Clean(chosen)), child) {
		if cst, err := os.Stat(filepath.Join(chosen, child)); err == nil && cst.IsDir() {
			return filepath.Join(chosen, child), true, nil
		}
	}
	return chosen, true, nil
}

// ShortTitle is a one-line list title: whitespace folded, at most n runes (an ellipsis marks the cut).
func ShortTitle(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
