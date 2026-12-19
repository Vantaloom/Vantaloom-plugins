package harness

import (
	"bytes"
	"encoding/json"
	"strings"

	"vantaloom.dev/sdk/go/acp"
)

// Process tools act on a command that `vantaloom_exec` started earlier. They render like the command they
// act on ("杀掉进程 启动开发服务器"), never as "运行 vantaloom_process_kill" with a JSON body.
const (
	processActionOutput = "output"
	processActionInput  = "input"
	processActionKill   = "kill"
)

// processActionOf maps a canonical process tool name to its action, or "" for anything else.
func processActionOf(canonicalTool string) string {
	switch canonicalTool {
	case "vantaloom_process_output":
		return processActionOutput
	case "vantaloom_process_input":
		return processActionInput
	case "vantaloom_process_kill":
		return processActionKill
	}
	return ""
}

// processActionLabel is the row verb for a process action (the frontend translates these labels).
func processActionLabel(action string) string {
	switch action {
	case processActionOutput:
		return "查看输出"
	case processActionInput:
		return "发送输入"
	case processActionKill:
		return "杀掉进程"
	}
	return "运行"
}

// execSnapshotView is the subset of ExecSnapshot the transcript needs; tool results carry it as JSON.
type execSnapshotView struct {
	ShellID     string `json:"shellId"`
	Command     string `json:"command"`
	Purpose     string `json:"purpose"`
	Cwd         string `json:"cwd"`
	Background  bool   `json:"background"`
	StartedAtMs int64  `json:"startedAtMs"`
	Running     bool   `json:"running"`
	ExitCode    *int   `json:"exitCode"`
	Killed      bool   `json:"killed"`
	Output      string `json:"output"`
}

// parseExecSnapshot recognises a supervised-process snapshot (the JSON body every `vantaloom_exec` /
// `vantaloom_process_*` result carries), whether it arrives as raw output or as the result's text content.
func parseExecSnapshot(raw []byte) (execSnapshotView, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return execSnapshotView{}, false
	}
	var probe map[string]json.RawMessage
	if json.Unmarshal(trimmed, &probe) != nil {
		return execSnapshotView{}, false
	}
	if _, ok := probe["shellId"]; !ok {
		return execSnapshotView{}, false
	}
	if _, ok := probe["running"]; !ok {
		return execSnapshotView{}, false
	}
	var snap execSnapshotView
	if json.Unmarshal(trimmed, &snap) != nil {
		return execSnapshotView{}, false
	}
	return snap, true
}

// execSnapshotFromUpdate finds the process snapshot in a tool update: structured raw output first, then a text
// content item whose body is the snapshot JSON.
func execSnapshotFromUpdate(u acp.NormalizedUpdate) (execSnapshotView, bool) {
	if snap, ok := parseExecSnapshot(u.RawOutput); ok {
		return snap, true
	}
	var s string
	if len(u.RawOutput) > 0 && json.Unmarshal(u.RawOutput, &s) == nil {
		if snap, ok := parseExecSnapshot([]byte(s)); ok {
			return snap, true
		}
	}
	for _, item := range u.ToolItems {
		if item.Type == "content" && item.Content != nil {
			if snap, ok := parseExecSnapshot([]byte(item.Content.Text)); ok {
				return snap, true
			}
		}
	}
	return execSnapshotView{}, false
}

// snapshotStatus derives the row status of the process from its snapshot.
func snapshotStatus(snap execSnapshotView) string {
	switch {
	case snap.Running:
		return "running"
	case snap.Killed:
		// Stopped on request: the exit code is the forced-termination code, not the program failing.
		return "completed"
	case snap.ExitCode != nil && *snap.ExitCode != 0:
		return "failed"
	default:
		return "completed"
	}
}

// toolCallStatus maps the ACP tool-call status to the shell row status.
func toolCallStatus(status string) string {
	switch status {
	case "", "in_progress", "pending":
		return "running"
	case "failed", "cancelled":
		return "failed"
	default:
		return "completed"
	}
}

// assimilateProcessTool fills `ev` for a `vantaloom_process_*` call: the row names the process by the
// purpose (or command) it was started with, the shell card shows that command and the process output.
func assimilateProcessTool(ev *AssimilatedToolEvent, action string, u acp.NormalizedUpdate, inputObj map[string]any, startedAtUnixMs int64, durationMs uint64) {
	// Claude Code names it task_id (TaskOutput / TaskStop) or bash_id / shell_id (BashOutput / KillShell); Antigravity's
	// manage_task its task id.
	shellID := firstMapString(inputObj, "shell_id", "shellId", "task_id", "taskId", "bash_id", "task", "id")
	meta := &AssimilatedShellMeta{
		ShellID:       shellID,
		ProcessAction: action,
		Status:        toolCallStatus(u.Status),
		DurationMs:    durationMs,
		StartedAtMs:   startedAtUnixMs,
	}
	if action == processActionInput {
		meta.Input = firstMapString(inputObj, "input")
	}
	// A bridge that knows which command the process runs passes it along (Codex write_stdin); a snapshot below wins.
	meta.Command = strings.TrimSpace(firstMapString(inputObj, "command"))
	meta.Purpose = ClampCommandPurpose(firstMapString(inputObj, "purpose", "description", "toolSummary"))
	if snap, ok := execSnapshotFromUpdate(u); ok {
		meta.ShellID = firstNonEmptyStr(snap.ShellID, shellID)
		meta.Command = snap.Command
		meta.Purpose = snap.Purpose
		meta.Cwd = snap.Cwd
		meta.Background = snap.Background
		meta.ExitCode = snap.ExitCode
		if snap.Killed {
			meta.StopReason = "killed"
		}
		if u.Status != "failed" {
			// The call itself succeeded: the card reports the state of the process it acted on.
			meta.Status = snapshotStatus(snap)
		}
		ev.Detail = snap.Output
	}
	ev.ShellMeta = meta
	ev.Title = firstNonEmptyStr(meta.Purpose, summarizeCommandTitle(meta.Command), shortProcessID(meta.ShellID), cleanDisplayTitle(u.Title, ev.CanonicalTool, ev.ActionLabel))
	cArgs := map[string]any{"shell_id": meta.ShellID}
	if meta.Input != "" {
		cArgs["input"] = meta.Input
	}
	ev.CanonicalArgsJSON = marshalCanonicalArgs(cArgs)
}

// enrichExecFromSnapshot adds what only the process snapshot knows (shell id, background, the stored purpose)
// to a `vantaloom_exec` row, and replaces a raw snapshot JSON body with the process output.
func enrichExecFromSnapshot(ev *AssimilatedToolEvent, u acp.NormalizedUpdate) {
	snap, ok := execSnapshotFromUpdate(u)
	if !ok || ev.ShellMeta == nil {
		return
	}
	ev.ShellMeta.ShellID = snap.ShellID
	ev.ShellMeta.Background = snap.Background
	if ev.ShellMeta.Purpose == "" {
		ev.ShellMeta.Purpose = snap.Purpose
	}
	if ev.ShellMeta.ExitCode == nil {
		ev.ShellMeta.ExitCode = snap.ExitCode
	}
	// A background command keeps running after its call returns; this row does not follow it (the composer
	// dock does), so it only records that the command moved to the background.
	if strings.HasPrefix(strings.TrimSpace(ev.Detail), "{") {
		ev.Detail = snap.Output
	}
}

// shortProcessID strips internal `<conversationId>/` scoping prefixes from task IDs (e.g. `e71352c5-.../task-2` -> `task-2`)
// so process action rows without a command summary never expose raw conversation UUID prefixes in their title.
func shortProcessID(id string) string {
	s := strings.TrimSpace(id)
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 && idx+1 < len(s) {
		return s[idx+1:]
	}
	return s
}
