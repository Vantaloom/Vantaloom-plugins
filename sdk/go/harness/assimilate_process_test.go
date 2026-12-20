package harness

import (
	"encoding/json"
	"testing"

	"vantaloom.dev/sdk/go/acp"
)

func TestAssimilateProcessKillNamesTheProcess(t *testing.T) {
	snap := `{"shellId":"sh-7","command":"pnpm dev","purpose":"启动开发服务器","running":false,"exitCode":1,"killed":true,"output":"stopped\n"}`
	ev := AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "call-1",
		Status:     "completed",
		RawInput:   json.RawMessage(`{"shell_id":"sh-7"}`),
		ToolItems:  []acp.ToolCallContent{{Type: "content", Content: &acp.ContentBlock{Type: "text", Text: snap}}},
		Meta:       map[string]any{"toolName": "mcp__vantaloom__vantaloom_process_kill"},
	}, "", "", "", 0, 12, "", nil)

	if ev.FlowKind != "tool" || ev.ActionLabel != "杀掉进程" {
		t.Fatalf("want tool/杀掉进程, got %s/%s", ev.FlowKind, ev.ActionLabel)
	}
	if ev.Title != "启动开发服务器" {
		t.Fatalf("title should be the process purpose, got %q", ev.Title)
	}
	if ev.Detail != "stopped\n" {
		t.Fatalf("detail should be the process output, not the snapshot JSON: %q", ev.Detail)
	}
	m := ev.ShellMeta
	// Exit code 1 from a requested kill is the forced-termination code, not a failure of the program.
	if m == nil || m.Command != "pnpm dev" || m.ShellID != "sh-7" || m.ProcessAction != "kill" || m.Status != "completed" || m.StopReason != "killed" {
		t.Fatalf("unexpected shell meta: %+v", m)
	}
}

func TestAssimilateProcessOutputFallsBackToCommand(t *testing.T) {
	snap := `{"shellId":"sh-2","command":"go test ./...","running":true,"output":"ok"}`
	ev := AssimilateToolUpdate(acp.NormalizedUpdate{
		Status:    "completed",
		RawInput:  json.RawMessage(`{"shell_id":"sh-2"}`),
		RawOutput: json.RawMessage(snap),
		Meta:      map[string]any{"toolName": "vantaloom_process_output"},
	}, "", "", "", 0, 0, "", nil)
	if ev.ActionLabel != "查看输出" || ev.Title != summarizeCommandTitle("go test ./...") {
		t.Fatalf("got %s %q", ev.ActionLabel, ev.Title)
	}
	if ev.ShellMeta.Status != "running" {
		t.Fatalf("a still-running process should read as running, got %s", ev.ShellMeta.Status)
	}
}

func TestAssimilateExecUsesPurposeAndUnwrapsSnapshot(t *testing.T) {
	snap := `{"shellId":"sh-3","command":"pnpm i","purpose":"安装依赖","running":false,"exitCode":0,"output":"done"}`
	ev := AssimilateToolUpdate(acp.NormalizedUpdate{
		Status:    "completed",
		RawInput:  json.RawMessage(`{"command":"pnpm i","purpose":"安装依赖"}`),
		ToolItems: []acp.ToolCallContent{{Type: "content", Content: &acp.ContentBlock{Type: "text", Text: snap}}},
		Meta:      map[string]any{"toolName": "vantaloom_exec"},
	}, "", "", "", 0, 0, "", nil)
	if ev.Title != "安装依赖" || ev.ShellMeta.Purpose != "安装依赖" || ev.ShellMeta.ShellID != "sh-3" {
		t.Fatalf("unexpected exec row: title=%q meta=%+v", ev.Title, ev.ShellMeta)
	}
	if ev.Detail != "done" {
		t.Fatalf("detail should be unwrapped output, got %q", ev.Detail)
	}
}
