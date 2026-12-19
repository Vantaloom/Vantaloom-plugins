package acp

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

// UpdateNativeDirs is the `session/update` kind an adapter bridge emits when a session's own native
// scratchpad / artifact directories become known after launch (e.g. Claude Code's per-session scratchpad).
const UpdateNativeDirs = "vantaloom_native_dirs"

// NativeDirACPSessionIDPlaceholder is replaced in launch-plan `native_dirs` once `session/new` (or `resume`)
// returns the agent's ACP `sessionId` (e.g. Antigravity's `<appDataDir>/brain/{acp_session_id}`).
const NativeDirACPSessionIDPlaceholder = "{acp_session_id}"

// NativeDirReport describes one per-session native directory owned or written by an ACP agent.
type NativeDirReport struct {
	Path     string `json:"path"`
	Label    string `json:"label"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// NativeDirsUpdate builds the `session/update` notification payload carrying native directories.
func NativeDirsUpdate(dirs []NativeDirReport) map[string]any {
	if dirs == nil {
		dirs = []NativeDirReport{}
	}
	return map[string]any{
		"sessionUpdate": UpdateNativeDirs,
		"_meta": map[string]any{
			"dirs": dirs,
		},
	}
}

// ExtractNativeDirsUpdate extracts native directories from a `NormalizedUpdate` when `UpdateKind == UpdateNativeDirs`.
func ExtractNativeDirsUpdate(u NormalizedUpdate) ([]NativeDirReport, bool) {
	if u.UpdateKind != UpdateNativeDirs {
		return nil, false
	}
	if u.Meta == nil {
		return nil, true
	}
	raw, err := json.Marshal(u.Meta["dirs"])
	if err != nil {
		return nil, true
	}
	var dirs []NativeDirReport
	if json.Unmarshal(raw, &dirs) != nil {
		return nil, true
	}
	out := make([]NativeDirReport, 0, len(dirs))
	for _, d := range dirs {
		p := strings.TrimSpace(d.Path)
		if p == "" {
			continue
		}
		out = append(out, NativeDirReport{
			Path:     filepath.Clean(p),
			Label:    strings.TrimSpace(d.Label),
			ReadOnly: d.ReadOnly,
		})
	}
	return out, true
}

// ResolveNativeDirPath substitutes `{acp_session_id}` when present; returns "" if the placeholder is required
// but `acpSessionID` is empty or contains path separators / traversal segments.
func ResolveNativeDirPath(template, acpSessionID string) string {
	trimmed := strings.TrimSpace(template)
	if trimmed == "" {
		return ""
	}
	if strings.Contains(trimmed, NativeDirACPSessionIDPlaceholder) {
		sid := strings.TrimSpace(acpSessionID)
		if sid == "" || sid == "." || sid == ".." || strings.ContainsAny(sid, `/\`) {
			return ""
		}
		trimmed = strings.ReplaceAll(trimmed, NativeDirACPSessionIDPlaceholder, sid)
	}
	return filepath.Clean(trimmed)
}
