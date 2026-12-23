package harness

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"vantaloom.dev/sdk/go/acp"
)

type grantEntry struct {
	conversationID string
	kind           string // "write" | "exec" | "any"
	target         string // canonical lower/exact path or normalized command; "*" for wildcard
	always         bool
	expiresAt      time.Time
}

// GrantLedger prevents Double-Gating (`3.3` in research):
// When a user approves an ACP `session/request_permission` card (`allow_once` or `allow_always`),
// `GrantLedger` records a scoped ephemeral ticket so the immediately following `fs/write_text_file` or
// `terminal/create` of the same path or command passes cleanly without popping a second dialog!
type GrantLedger struct {
	mu     sync.Mutex
	grants []*grantEntry
}

func NewGrantLedger() *GrantLedger {
	return &GrantLedger{}
}

func evalSymlinksBestEffort(clean string) string {
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved
	}
	if parentResolved, err := filepath.EvalSymlinks(filepath.Dir(clean)); err == nil {
		return filepath.Join(parentResolved, filepath.Base(clean))
	}
	return clean
}

func normGrantTarget(kind, target string) string {
	t := strings.TrimSpace(target)
	if t == "" || t == "*" {
		return "*"
	}
	if kind == "write" {
		clean := evalSymlinksBestEffort(filepath.Clean(t))
		if runtime.GOOS == "windows" {
			return strings.ToLower(clean)
		}
		return clean
	}
	return strings.Join(strings.Fields(t), " ")
}

// RecordGrant registers an approved permission scope for `conversationID`. A one-time grant must name what was
// approved: one for any kind or any target would let the next, unrelated call through, so it is not recorded. Only
// `allow_always` may be that wide.
func (gl *GrantLedger) RecordGrant(conversationID, kind, target string, allowAlways bool, ttl time.Duration) {
	if conversationID == "" {
		return
	}
	if !allowAlways && (kind == "any" || normGrantTarget(kind, target) == "*") {
		return
	}
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	exp := time.Now().Add(ttl)
	if allowAlways {
		exp = time.Now().Add(24 * time.Hour)
	}
	gl.mu.Lock()
	gl.grants = append(gl.grants, &grantEntry{
		conversationID: conversationID,
		kind:           kind,
		target:         normGrantTarget(kind, target),
		always:         allowAlways,
		expiresAt:      exp,
	})
	gl.mu.Unlock()
}

// ConsumeIfGranted returns true if `(conversationID, kind, target)` matches an active grant,
// atomically consuming `allow_once` grants while retaining `allow_always` grants.
func (gl *GrantLedger) ConsumeIfGranted(conversationID, kind, target string) bool {
	if conversationID == "" {
		return false
	}
	now := time.Now()
	normT := normGrantTarget(kind, target)

	gl.mu.Lock()
	defer gl.mu.Unlock()

	kept := gl.grants[:0]
	matched := false
	for _, g := range gl.grants {
		if now.After(g.expiresAt) {
			continue
		}
		if !matched && g.conversationID == conversationID && (g.kind == kind || g.kind == "any") && (g.target == "*" || g.target == normT) {
			matched = true
			if g.always {
				kept = append(kept, g)
			}
			continue
		}
		kept = append(kept, g)
	}
	gl.grants = kept
	return matched
}

// ClearConversation removes all grants for `conversationID`.
func (gl *GrantLedger) ClearConversation(conversationID string) {
	gl.mu.Lock()
	kept := gl.grants[:0]
	for _, g := range gl.grants {
		if g.conversationID != conversationID {
			kept = append(kept, g)
		}
	}
	gl.grants = kept
	gl.mu.Unlock()
}

// ReconstructedArtifact holds normalized Diff and Locations reconstructed from Tier L1/L2/L3 ACP tool calls.
type ReconstructedArtifact struct {
	Diffs            []ToolDiff
	Locations        []acp.ToolCallLocation
	OutsideWorkspace bool
}

var hunkHeaderRe = regexp.MustCompile(`@@\s*-\d+(?:,\d+)?\s+\+(\d+)(?:,\d+)?\s*@@`)

// ReconstructDiffAndLocations implements the 4-Tier Diff & Location Reconstruction Pipeline (`3.5` in research)
// for external ACP agents that bypass `fs/write_text_file` (such as `claude-agent-acp`, `codex-acp`, `auggie`, `amp-acp`, `minimax-code`).
func ReconstructDiffAndLocations(u acp.NormalizedUpdate, defaultRoot string, workspaceRoots []string) ReconstructedArtifact {
	var out ReconstructedArtifact
	seenLoc := make(map[string]struct{})
	addLoc := func(rawP string, line int) {
		rawP = strings.TrimSpace(rawP)
		if rawP == "" || isHTTPURLStr(rawP) {
			return
		}
		safeP, err := ResolveSafePath(rawP, defaultRoot, workspaceRoots)
		if err != nil {
			out.OutsideWorkspace = true
			safeP = filepath.Clean(rawP)
		}
		if line <= 0 {
			line = 1
		}
		key := strings.ToLower(filepath.ToSlash(safeP)) + ":" + strconv.Itoa(line)
		if _, dup := seenLoc[key]; dup {
			return
		}
		seenLoc[key] = struct{}{}
		out.Locations = append(out.Locations, acp.ToolCallLocation{Path: safeP, Line: line})
	}

	// Tier 1: Native ACP structured `Locations` & `ToolCallContent(diff)` (v1 & v2)
	for _, loc := range u.Locations {
		addLoc(loc.Path, loc.Line)
	}
	for _, item := range u.ToolItems {
		if item.Type != "diff" {
			continue
		}
		if item.Path != "" {
			oldTxt := ""
			if item.OldText != nil {
				oldTxt = *item.OldText
			}
			line := firstDiffLine(oldTxt, item.NewText)
			addLoc(item.Path, line)
			out.Diffs = append(out.Diffs, ToolDiff{
				Path:    item.Path,
				OldText: oldTxt,
				NewText: item.NewText,
			})
		}
		for _, ch := range item.Changes {
			line := 1
			patchTxt := ""
			if item.Patch != nil {
				patchTxt = item.Patch.Text
				if m := hunkHeaderRe.FindStringSubmatch(patchTxt); len(m) == 2 {
					if parsed, err := strconv.Atoi(m[1]); err == nil && parsed > 0 {
						line = parsed
					}
				}
			}
			addLoc(ch.Path, line)
			if patchTxt != "" {
				out.Diffs = append(out.Diffs, ToolDiff{
					Path:    ch.Path,
					NewText: patchTxt,
				})
			}
		}
	}

	// Tier 2: Heuristic `rawInput` / `raw_input` unpacking (`file_path`/`path`, `old_string`/`new_string`, freeform multi-file patch)
	if len(u.RawInput) > 0 {
		var obj map[string]any
		if json.Unmarshal(u.RawInput, &obj) == nil {
			pathStr := firstMapString(obj, "file_path", "path", "target_file", "filePath", "absolutePath", "notebook_path", "notebookPath", "filename")
			lineNum := firstMapInt(obj, "line", "start_line", "startLine")
			if pathStr != "" && !isHTTPURLStr(pathStr) {
				addLoc(pathStr, lineNum)
			}
			oldS, hasOld := firstMapStringOk(obj, "old_string", "old_str", "oldText", "target")
			newS, hasNew := firstMapStringOk(obj, "new_string", "new_str", "newText", "replacement", "content", "new_source")
			if pathStr != "" && !isHTTPURLStr(pathStr) && len(out.Diffs) == 0 && (hasOld || hasNew) {
				out.Diffs = append(out.Diffs, ToolDiff{
					Path:    pathStr,
					OldText: oldS,
					NewText: newS,
				})
			}
			if patchStr, ok := firstMapStringOk(obj, "patch", "input"); ok && strings.Contains(patchStr, "*** ") {
				extractFreeformPatch(patchStr, addLoc, &out)
			}
		} else {
			var rawPatch string
			if json.Unmarshal(u.RawInput, &rawPatch) == nil && strings.Contains(rawPatch, "*** ") {
				extractFreeformPatch(rawPatch, addLoc, &out)
			}
		}
	}
	return out
}

func extractFreeformPatch(patch string, addLoc func(string, int), out *ReconstructedArtifact) {
	prefixes := []string{"*** Update File:", "*** Add File:", "*** Delete File:"}
	for _, line := range strings.Split(patch, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, pfx := range prefixes {
			if strings.HasPrefix(trimmed, pfx) {
				file := strings.TrimSpace(strings.TrimPrefix(trimmed, pfx))
				if file != "" {
					addLoc(file, 1)
					if len(out.Diffs) == 0 {
						out.Diffs = append(out.Diffs, ToolDiff{Path: file, NewText: patch})
					}
				}
			}
		}
	}
}

func firstMapString(m map[string]any, keys ...string) string {
	s, _ := firstMapStringOk(m, keys...)
	return s
}

func firstMapStringOk(m map[string]any, keys ...string) (string, bool) {
	if len(m) == 0 {
		return "", false
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, isStr := v.(string); isStr {
				return s, true
			}
		}
	}
	for _, k := range keys {
		for mk, v := range m {
			if strings.EqualFold(mk, k) {
				if s, isStr := v.(string); isStr {
					return s, true
				}
			}
		}
	}
	return "", false
}

func firstMapHasKey(m map[string]any, keys ...string) bool {
	if len(m) == 0 {
		return false
	}
	for _, k := range keys {
		if _, ok := m[k]; ok {
			return true
		}
		for mk := range m {
			if strings.EqualFold(mk, k) {
				return true
			}
		}
	}
	return false
}

func firstMapSlice(m map[string]any, keys ...string) []any {
	if len(m) == 0 {
		return nil
	}
	for _, k := range keys {
		if arr, ok := m[k].([]any); ok {
			return arr
		}
	}
	for _, k := range keys {
		for mk, v := range m {
			if strings.EqualFold(mk, k) {
				if arr, ok := v.([]any); ok {
					return arr
				}
			}
		}
	}
	return nil
}

func firstMapInt(m map[string]any, keys ...string) int {
	if len(m) == 0 {
		return 0
	}
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if n, ok2 := anyToInt(v); ok2 {
				return n
			}
		}
	}
	for _, k := range keys {
		for mk, v := range m {
			if strings.EqualFold(mk, k) {
				if n, ok2 := anyToInt(v); ok2 {
					return n
				}
			}
		}
	}
	return 0
}

// firstMapBool is the first of keys holding a boolean (false when none does).
func firstMapBool(m map[string]any, keys ...string) bool {
	for _, k := range keys {
		if b, ok := m[k].(bool); ok {
			return b
		}
	}
	return false
}
