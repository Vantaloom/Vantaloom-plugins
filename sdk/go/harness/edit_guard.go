package harness

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"vantaloom.dev/sdk/go/fsutil"
)

type fileReadStamp struct {
	size   int64
	sha256 [32]byte
}

// EditOperation specifies a single exact substring replacement inside a file.
type EditOperation struct {
	OldString  string `json:"old_string"`
	NewString  string `json:"new_string"`
	ReplaceAll bool   `json:"replace_all,omitempty"`
}

// EditGuard enforces Devin & DeepSeek-Reasonix style read-before-edit optimistic concurrency:
//  1. Path containment (`ResolveSafePath`) prevents escaping authorized workspace roots.
//  2. Editing an existing file requires a prior `ReadFile` in the same `conversationID`.
//  3. Before writing, `EditGuard` re-hashes the disk file and aborts with `ErrStaleFileConflict`
//     if the user or an external process modified the file after the agent last read it!
//  4. Multi-edits apply atomically in memory — if any `old_string` fails to match, 0 bytes are written.
type EditGuard struct {
	mu     sync.RWMutex
	stamps map[string]map[string]fileReadStamp // conversationID -> canonicalLowerOrExactPath -> stamp
}

func NewEditGuard() *EditGuard {
	return &EditGuard{
		stamps: make(map[string]map[string]fileReadStamp),
	}
}

func stampKey(absPath string) string {
	clean := filepath.Clean(absPath)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// SanitizeIncomingAgentPath normalizes `file://` URIs, Windows `\\?\` extended prefixes, leading
// slashes before Windows drive letters (`/C:/Users/...` or `/C:Users/...`), and malformed Windows
// drive-root paths missing their post-colon slash (`C:Users/...`).
func SanitizeIncomingAgentPath(rawPath, defaultRoot string, workspaceRoots []string) string {
	p := strings.TrimSpace(rawPath)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(p), "file://") {
		if u, err := url.Parse(p); err == nil {
			up := u.Path
			if unesc, uErr := url.PathUnescape(up); uErr == nil {
				up = unesc
			}
			if runtime.GOOS == "windows" {
				if len(u.Host) == 2 && isASCIIAlpha(u.Host[0]) && u.Host[1] == ':' {
					p = u.Host + filepath.FromSlash(up)
				} else if u.Host != "" && !strings.EqualFold(u.Host, "localhost") {
					p = `\\` + u.Host + filepath.FromSlash(up)
				} else if len(up) >= 3 && up[0] == '/' && isASCIIAlpha(up[1]) && up[2] == ':' {
					p = filepath.FromSlash(up[1:])
				} else {
					p = filepath.FromSlash(up)
				}
			} else {
				p = up
			}
		}
	}
	p = strings.TrimPrefix(p, `\\?\`)
	for runtime.GOOS == "windows" && len(p) >= 3 && (p[0] == '/' || p[0] == '\\') && isASCIIAlpha(p[1]) && p[2] == ':' {
		p = p[1:]
	}
	if runtime.GOOS == "windows" && len(p) >= 3 && isASCIIAlpha(p[0]) && p[1] == ':' && p[2] != '/' && p[2] != '\\' {
		candidate := filepath.Clean(p[:2] + `\` + filepath.FromSlash(p[2:]))
		matched := false
		for _, r := range append([]string{defaultRoot}, workspaceRoots...) {
			tr := strings.TrimSpace(r)
			if tr != "" && isWithinRoot(candidate, filepath.Clean(tr)) {
				matched = true
				break
			}
		}
		if !matched {
			if st, err := os.Stat(filepath.Dir(candidate)); err == nil && st.IsDir() {
				matched = true
			}
		}
		if matched {
			p = candidate
		}
	}
	return p
}

// ResolveSafePath resolves `rawPath` (relative to `defaultRoot` if not absolute) and verifies it stays
// strictly inside at least one authorized workspace root. Fails closed when no workspace folder is bound.
func ResolveSafePath(rawPath, defaultRoot string, workspaceRoots []string) (string, error) {
	p := SanitizeIncomingAgentPath(rawPath, defaultRoot, workspaceRoots)
	if p == "" {
		return "", errors.New("path is required")
	}
	trimmedDefault := strings.TrimSpace(defaultRoot)
	roots := make([]string, 0, max(1, len(workspaceRoots)))
	for _, r := range workspaceRoots {
		if tr := strings.TrimSpace(r); tr != "" {
			roots = append(roots, tr)
		}
	}
	if len(roots) == 0 && trimmedDefault == "" {
		return "", errors.New("no workspace folder is bound to this conversation; bind a workspace folder before accessing files")
	}
	if len(roots) == 0 {
		roots = []string{trimmedDefault}
	}
	if !filepath.IsAbs(p) {
		if trimmedDefault == "" {
			return "", errors.New("path must be absolute when no default workspace root is bound")
		}
		p = filepath.Join(trimmedDefault, p)
	}
	cleanTarget := resolvePathViaExistingAncestor(filepath.Clean(p))

	for _, r := range roots {
		cleanRoot := filepath.Clean(r)
		if resolvedRoot, err := filepath.EvalSymlinks(cleanRoot); err == nil {
			cleanRoot = resolvedRoot
		}
		if isWithinRoot(cleanTarget, cleanRoot) {
			return cleanTarget, nil
		}
	}
	return "", fmt.Errorf("%w: %s", ErrPathOutsideRoot, cleanTarget)
}

// resolvePathViaExistingAncestor walks up from `cleanTarget` until it finds the deepest existing
// path on disk, evaluates all symlinks on that existing ancestor, and re-attaches any non-existent
// trailing path segments so multi-segment writes (`<root>/symlink_outside/a/b/c.txt`) cannot escape.
func resolvePathViaExistingAncestor(cleanTarget string) string {
	cur := cleanTarget
	var tail []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			out := resolved
			for i := len(tail) - 1; i >= 0; i-- {
				out = filepath.Join(out, tail[i])
			}
			return filepath.Clean(out)
		}
		// If `cur` itself is a broken symlink pointing outside, inspect its link target if possible.
		if info, lErr := os.Lstat(cur); lErr == nil && info.Mode()&os.ModeSymlink != 0 {
			if linkDest, rErr := os.Readlink(cur); rErr == nil {
				if !filepath.IsAbs(linkDest) {
					linkDest = filepath.Join(filepath.Dir(cur), linkDest)
				}
				resolvedDest := resolvePathViaExistingAncestor(filepath.Clean(linkDest))
				out := resolvedDest
				for i := len(tail) - 1; i >= 0; i-- {
					out = filepath.Join(out, tail[i])
				}
				return filepath.Clean(out)
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return cleanTarget
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func isWithinRoot(target, root string) bool {
	tCmp, rCmp := target, root
	if runtime.GOOS == "windows" {
		tCmp = strings.ToLower(tCmp)
		rCmp = strings.ToLower(rCmp)
	}
	if tCmp == rCmp {
		return true
	}
	sep := string(filepath.Separator)
	if !strings.HasSuffix(rCmp, sep) {
		rCmp += sep
	}
	return strings.HasPrefix(tCmp, rCmp)
}

// NormalizeLF converts `\r\n` and bare `\r` to `\n` in a single pass.
func NormalizeLF(raw []byte) string {
	return fsutil.NormalizeLFBytes(raw)
}

// SliceLines implements ACP v1 `fs/read_text_file` 1-based line slicing (`line >= 1`, `limit > 0`).
// Out-of-bounds `line` (including `glm-acp-agent`'s `0xffffffff` EOF probe) cleanly returns `""`.
func SliceLines(lfText string, line *int, limit *int) string {
	if line == nil && limit == nil {
		return lfText
	}
	startLine := 1
	if line != nil {
		if *line <= 0 {
			startLine = 1
		} else {
			startLine = *line
		}
	}
	if lfText == "" {
		return ""
	}
	lines := strings.Split(lfText, "\n")
	// If text ends with trailing '\n', avoid counting the phantom empty element past EOF as an extra line
	total := len(lines)
	hasTrailingNL := strings.HasSuffix(lfText, "\n")
	effectiveTotal := total
	if hasTrailingNL && effectiveTotal > 0 {
		effectiveTotal--
	}
	if startLine > effectiveTotal {
		return ""
	}
	startIdx := startLine - 1
	endIdx := effectiveTotal
	if limit != nil && *limit >= 0 {
		if *limit == 0 {
			return ""
		}
		if startIdx+*limit < endIdx {
			endIdx = startIdx + *limit
		}
	}
	sliced := strings.Join(lines[startIdx:endIdx], "\n")
	if hasTrailingNL && endIdx == effectiveTotal {
		sliced += "\n"
	}
	return sliced
}

// ReadFile reads `absPath`, records its `(size, sha256)` stamp for `conversationID`, and returns LF-normalized text.
func (g *EditGuard) ReadFile(conversationID, absPath string, line *int, limit *int) (string, error) {
	raw, err := os.ReadFile(absPath)
	if err != nil {
		return "", err
	}
	g.RecordStamp(conversationID, absPath, raw)
	lf := NormalizeLF(raw)
	return SliceLines(lf, line, limit), nil
}

const globalStampConversationID = "__global__"

func normalizeStampConversationID(conversationID string) string {
	id := strings.TrimSpace(conversationID)
	if id == "" {
		return globalStampConversationID
	}
	return id
}

// RecordStamp records a verified content hash for `(conversationID, absPath)`.
func (g *EditGuard) RecordStamp(conversationID, absPath string, raw []byte) {
	convKey := normalizeStampConversationID(conversationID)
	sum := sha256.Sum256(raw)
	key := stampKey(absPath)
	g.mu.Lock()
	bucket := g.stamps[convKey]
	if bucket == nil {
		bucket = make(map[string]fileReadStamp)
		g.stamps[convKey] = bucket
	}
	bucket[key] = fileReadStamp{
		size:   int64(len(raw)),
		sha256: sum,
	}
	g.mu.Unlock()
}

// InvalidateConversation clears all read stamps for `conversationID` (e.g. after `/compact` or session close).
func (g *EditGuard) InvalidateConversation(conversationID string) {
	convKey := normalizeStampConversationID(conversationID)
	g.mu.Lock()
	delete(g.stamps, convKey)
	g.mu.Unlock()
}

func (g *EditGuard) checkExistingStamp(conversationID, absPath string, curRaw []byte, requirePriorRead bool) error {
	convKey := normalizeStampConversationID(conversationID)
	key := stampKey(absPath)
	g.mu.RLock()
	stamp, hasRead := g.stamps[convKey][key]
	g.mu.RUnlock()

	if !hasRead {
		if requirePriorRead {
			return fmt.Errorf("%w: must read %s before modifying it", ErrUnreadExistingFile, absPath)
		}
		return nil
	}
	curSum := sha256.Sum256(curRaw)
	if int64(len(curRaw)) != stamp.size || curSum != stamp.sha256 {
		return fmt.Errorf("%w: %s changed on disk since last read; call read tool first", ErrStaleFileConflict, absPath)
	}
	return nil
}

// WriteFile writes `content` to `absPath` (creating parent directories if needed).
// If `absPath` already exists and `requirePriorRead` is true, enforces read-before-overwrite + stale-read check!
func (g *EditGuard) WriteFile(conversationID, absPath, content string, requirePriorRead bool) (ToolDiff, int, error) {
	var oldLF string
	usesCRLF := false
	if curRaw, err := os.ReadFile(absPath); err == nil {
		if err := g.checkExistingStamp(conversationID, absPath, curRaw, requirePriorRead); err != nil {
			return ToolDiff{}, 0, err
		}
		usesCRLF = bytes.Contains(curRaw, []byte("\r\n"))
		oldLF = NormalizeLF(curRaw)
	} else if !errors.Is(err, os.ErrNotExist) {
		return ToolDiff{}, 0, err
	} else {
		usesCRLF = strings.Contains(content, "\r\n")
	}

	if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
		return ToolDiff{}, 0, err
	}
	newLF := NormalizeLF([]byte(content))
	diskText := newLF
	if usesCRLF {
		diskText = strings.ReplaceAll(newLF, "\n", "\r\n")
	}
	outBytes := []byte(diskText)
	if err := atomicWriteFile(absPath, outBytes); err != nil {
		return ToolDiff{}, 0, err
	}
	g.RecordStamp(conversationID, absPath, outBytes)
	line := firstDiffLine(oldLF, newLF)
	return ToolDiff{
		Path:    absPath,
		OldText: oldLF,
		NewText: newLF,
	}, line, nil
}

// ApplyEdits performs 1..N progressive 5-tier string replacements atomically on `absPath`, enforcing
// read-before-edit and stale-read conflict detection, preserving CRLF if the original file predominantly
// used CRLF, and supporting `old_string == ""` new-file creation when `absPath` does not yet exist.
func (g *EditGuard) ApplyEdits(conversationID, absPath string, edits []EditOperation) (ToolDiff, int, error) {
	if len(edits) == 0 {
		return ToolDiff{}, 0, errors.New("at least one edit operation is required")
	}
	curRaw, err := os.ReadFile(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) && len(edits) == 1 && edits[0].OldString == "" {
			return g.WriteFile(conversationID, absPath, edits[0].NewString, false)
		}
		return ToolDiff{}, 0, err
	}
	if err := g.checkExistingStamp(conversationID, absPath, curRaw, true); err != nil {
		return ToolDiff{}, 0, err
	}

	usesCRLF := bytes.Contains(curRaw, []byte("\r\n"))
	origLF := NormalizeLF(curRaw)
	working := origLF

	for i, ed := range edits {
		nextWorking, seekErr := applySingleEditProgressive(working, absPath, i, ed)
		if seekErr != nil {
			return ToolDiff{}, 0, seekErr
		}
		working = nextWorking
	}

	diskText := working
	if usesCRLF {
		diskText = strings.ReplaceAll(working, "\n", "\r\n")
	}
	outBytes := []byte(diskText)
	if err := atomicWriteFile(absPath, outBytes); err != nil {
		return ToolDiff{}, 0, err
	}
	g.RecordStamp(conversationID, absPath, outBytes)
	line := firstDiffLine(origLF, working)
	return ToolDiff{
		Path:    absPath,
		OldText: origLF,
		NewText: working,
	}, line, nil
}

func firstDiffLine(a, b string) int {
	aLines := strings.Split(a, "\n")
	bLines := strings.Split(b, "\n")
	n := min(len(aLines), len(bLines))
	for i := 0; i < n; i++ {
		if aLines[i] != bLines[i] {
			return i + 1
		}
	}
	if len(aLines) != len(bLines) {
		return n + 1
	}
	return 1
}

func atomicWriteFile(absPath string, data []byte) error {
	return fsutil.AtomicWriteFile(absPath, data, true)
}
