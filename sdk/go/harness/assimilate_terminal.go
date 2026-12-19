package harness

import (
	"bytes"
	"encoding/json"
	"strings"

	"vantaloom.dev/sdk/go/acp"
)

// Conversation terminals (vantaloom_terminal_*, plugins/terminal, L62–L64) are process actions on a terminal tab: open
// a terminal, type into it, read it, close it, list them. Opening one with a command is not a finished command — the
// terminal keeps running in its tab — so it is never the command card's 「运行」 (L81).

const (
	processActionOpen  = "open"
	processActionClose = "close"
)

func isTerminalTool(canonicalTool string) bool {
	return strings.HasPrefix(canonicalTool, "vantaloom_terminal_")
}

type terminalResultPayload struct {
	Terminal struct {
		Name    string `json:"name"`
		Command string `json:"command"`
		Shell   string `json:"shell"`
	} `json:"terminal"`
	Name    string `json:"name"`
	Command string `json:"command"`
	Shell   string `json:"shell"`
}

func terminalLabelFromUpdate(u acp.NormalizedUpdate) string {
	parse := func(raw []byte) string {
		trimmed := bytes.TrimSpace(raw)
		if len(trimmed) == 0 {
			return ""
		}
		var s string
		if trimmed[0] == '"' && json.Unmarshal(trimmed, &s) == nil {
			trimmed = bytes.TrimSpace([]byte(s))
		}
		if len(trimmed) == 0 || trimmed[0] != '{' {
			return ""
		}
		var p terminalResultPayload
		if json.Unmarshal(trimmed, &p) != nil {
			return ""
		}
		return firstNonEmptyStr(
			strings.TrimSpace(p.Terminal.Name),
			summarizeCommandTitle(p.Terminal.Command),
			strings.TrimSpace(p.Terminal.Shell),
			strings.TrimSpace(p.Name),
			summarizeCommandTitle(p.Command),
			strings.TrimSpace(p.Shell),
		)
	}
	if lbl := parse(u.RawOutput); lbl != "" {
		return lbl
	}
	for _, item := range u.ToolItems {
		if item.Type == "content" && item.Content != nil {
			if lbl := parse([]byte(item.Content.Text)); lbl != "" {
				return lbl
			}
		}
	}
	return ""
}

// assimilateTerminalTool fills the row of a terminal tool call.
func assimilateTerminalTool(ev *AssimilatedToolEvent, canonicalTool string, u acp.NormalizedUpdate, in map[string]any, rawInput []byte, startedAtUnixMs int64, durationMs uint64) {
	terminalID := firstMapString(in, "terminal_id", "terminalId")
	resLabel := terminalLabelFromUpdate(u)
	ev.CanonicalArgsJSON = rawOrEmptyObject(rawInput)
	meta := &AssimilatedShellMeta{
		ShellID:     terminalID,
		Status:      toolCallStatus(u.Status),
		DurationMs:  durationMs,
		StartedAtMs: startedAtUnixMs,
	}
	switch canonicalTool {
	case "vantaloom_terminal_list":
		ev.Title = ""
		return
	case "vantaloom_terminal_open":
		meta.ProcessAction = processActionOpen
		meta.Command = strings.TrimSpace(firstMapString(in, "command"))
		meta.Cwd = firstMapString(in, "cwd")
		ev.Title = firstNonEmptyStr(firstMapString(in, "name"), summarizeCommandTitle(meta.Command), firstMapString(in, "shell"), resLabel)
	case "vantaloom_terminal_write":
		meta.ProcessAction = processActionInput
		input := firstMapString(in, "input")
		if keys := firstMapSlice(in, "keys"); len(keys) > 0 {
			var names []string
			for _, k := range keys {
				if s, ok := k.(string); ok && strings.TrimSpace(s) != "" {
					names = append(names, "<"+strings.TrimSpace(s)+">")
				}
			}
			input += strings.Join(names, "")
		}
		if firstMapBool(in, "submit") {
			input += "<Enter>"
		}
		meta.Input = input
		ev.Title = firstNonEmptyStr(summarizeCommandTitle(firstMapString(in, "input")), resLabel, shortProcessID(terminalID))
	case "vantaloom_terminal_read":
		meta.ProcessAction = processActionOutput
		ev.Title = firstNonEmptyStr(resLabel, firstMapString(in, "name"), shortProcessID(terminalID))
	case "vantaloom_terminal_close":
		meta.ProcessAction = processActionClose
		ev.Title = firstNonEmptyStr(resLabel, firstMapString(in, "name"), shortProcessID(terminalID))
	}
	ev.ShellMeta = meta
}
