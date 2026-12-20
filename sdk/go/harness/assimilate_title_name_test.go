package harness

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"vantaloom.dev/sdk/go/acp"
)

// Antigravity's MCP calls carry no tool name, only the title "Run mcp_<server>_<tool>" and agy's own
// toolAction / toolSummary arguments (agy-fixes-should.md §1). They must render as the rows they are, never as a
// command card (E5 R1).

func assimilateAgy(tool, kindHint, rawInput string) AssimilatedToolEvent {
	return AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "agy-1",
		Status:     "in_progress",
		Title:      "Run " + tool,
		HasTitle:   true,
		ToolKind:   kindHint,
		RawInput:   json.RawMessage(rawInput),
	}, "", "", "", 0, 0, "", nil)
}

func TestToolNameFromTitle(t *testing.T) {
	for title, want := range map[string]string{
		"Run mcp_vantaloom_vantaloom_whoami": "mcp_vantaloom_vantaloom_whoami",
		"mcp_github_create_issue":            "mcp_github_create_issue",
		"  Run  mcp_x_y ":                    "mcp_x_y",
		"Run npm test":                       "",
		"Run mcp_tool --flag":                "",
		"Run mcp_":                           "",
		"Get session identity":               "",
		"":                                   "",
	} {
		if got := ToolNameFromTitle(title); got != want {
			t.Fatalf("ToolNameFromTitle(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestAntigravityOrchestrationCallsArePeerRows(t *testing.T) {
	for _, kind := range []string{"execute", "other", ""} {
		ev := assimilateAgy("mcp_vantaloom_vantaloom_whoami", kind, `{"toolAction":"Get session identity","toolSummary":"Get session identity"}`)
		if ev.FlowKind != "agent" || ev.ActionLabel != "同伴" || ev.Title != "查看自己的会话 id" || ev.ShellMeta != nil {
			t.Fatalf("kind %q: whoami got %s/%s/%q shell=%+v", kind, ev.FlowKind, ev.ActionLabel, ev.Title, ev.ShellMeta)
		}
		if ev.Orchestration == nil || ev.Orchestration.Action != "whoami" || ev.OriginTool != "mcp_vantaloom_vantaloom_whoami" {
			t.Fatalf("kind %q: orchestration %+v origin %q", kind, ev.Orchestration, ev.OriginTool)
		}
	}
	send := assimilateAgy("mcp_vantaloom_vantaloom_session_send", "execute", `{"session_id":"conv-9","message":"## 进度\n做完了","toolSummary":"Send progress"}`)
	if send.FlowKind != "agent" || send.Orchestration == nil || send.Orchestration.Action != "send" || send.Orchestration.PeerConversationID != "conv-9" || send.ShellMeta != nil {
		t.Fatalf("session_send: %s %+v shell=%+v", send.FlowKind, send.Orchestration, send.ShellMeta)
	}
	list := assimilateAgy("mcp_vantaloom_vantaloom_session_list", "execute", `{"toolSummary":"List sessions"}`)
	if list.FlowKind != "agent" || list.Orchestration == nil || list.Orchestration.Action != "list" {
		t.Fatalf("session_list: %s %+v", list.FlowKind, list.Orchestration)
	}
	events := assimilateAgy("mcp_vantaloom_vantaloom_session_events", "execute", `{"session_id":"conv-9","toolSummary":"Read history"}`)
	if events.FlowKind != "agent" || events.Orchestration == nil || events.Orchestration.Action != "events" {
		t.Fatalf("session_events: %s %+v", events.FlowKind, events.Orchestration)
	}
	wait := assimilateAgy("mcp_vantaloom_vantaloom_wait", "execute", `{"reason":"等子任务回音","timeout_seconds":60,"toolSummary":"Wait"}`)
	if wait.FlowKind != "tool" || wait.ActionLabel != "等待" || wait.Title != "等子任务回音" || wait.ShellMeta != nil {
		t.Fatalf("wait: %s/%s/%q shell=%+v", wait.FlowKind, wait.ActionLabel, wait.Title, wait.ShellMeta)
	}
}

func TestAntigravityVantaloomToolFamiliesAreNotCommands(t *testing.T) {
	for _, tc := range []struct {
		tool, input, flow, action, title string
	}{
		{"mcp_vantaloom_vantaloom_browser_open", `{"url":"https://example.com","toolSummary":"Open page"}`, "browser", "浏览", "open example.com"},
		{"mcp_vantaloom_vantaloom_update_memory", `{"scope":"system","action":"add","text":"用户偏好中文","toolSummary":"Remember"}`, "memory", "记忆", "用户偏好中文"},
		{"mcp_vantaloom_vantaloom_install_mcp_server", `{"name":"github","command":"npx","toolSummary":"Install"}`, "tool", "安装 MCP 服务", "github"},
		{"mcp_vantaloom_github__create_issue", `{"title":"Bug","toolSummary":"Open issue"}`, "tool", "调用", "github · create_issue"},
		{"mcp_vantaloom_vantaloom_grep", `{"pattern":"TODO","toolSummary":"Search"}`, "search", "搜索", "TODO"},
		{"mcp_vantaloom_vantaloom_glob", `{"pattern":"**/*.go","toolSummary":"Find"}`, "search", "搜索", "**/*.go"},
		// Antigravity's own MCP servers (official subscription: the user's mcp_config.json).
		{"mcp_github_create_issue", `{"title":"Bug","toolSummary":"Open issue"}`, "tool", "调用", "github · create_issue"},
		{"mcp_chrome-devtools_take_screenshot", `{"toolSummary":"Shot"}`, "tool", "调用", "chrome-devtools · take_screenshot"},
	} {
		ev := assimilateAgy(tc.tool, "execute", tc.input)
		if ev.FlowKind != tc.flow || ev.ActionLabel != tc.action || ev.Title != tc.title {
			t.Fatalf("%s: want %s/%s/%q, got %s/%s/%q", tc.tool, tc.flow, tc.action, tc.title, ev.FlowKind, ev.ActionLabel, ev.Title)
		}
		if ev.ShellMeta != nil {
			t.Fatalf("%s is not a command: %+v", tc.tool, ev.ShellMeta)
		}
	}
}

func TestAntigravityStripModeWorkToolsMatchVantaloom(t *testing.T) {
	ws := t.TempDir()
	skill, _ := json.Marshal(map[string]any{"path": filepath.Join(ws, "skills", "pdf-tools", "SKILL.md"), "toolSummary": "Read skill"})
	if ev := assimilateAgy("mcp_vantaloom_vantaloom_read_file", "read", string(skill)); ev.FlowKind != "skill" || ev.Title != "pdf-tools" {
		t.Fatalf("SKILL.md read: %s %q", ev.FlowKind, ev.Title)
	}
	exec := assimilateAgy("mcp_vantaloom_vantaloom_exec", "execute", `{"command":"go test ./...","purpose":"跑测试","toolSummary":"Run tests"}`)
	if exec.ActionLabel != "运行" || exec.ShellMeta == nil || exec.ShellMeta.Command != "go test ./..." || exec.Title != "跑测试" {
		t.Fatalf("exec: %s %q shell=%+v", exec.ActionLabel, exec.Title, exec.ShellMeta)
	}
	out := assimilateAgy("mcp_vantaloom_vantaloom_process_output", "execute", `{"shell_id":"sh-1","toolSummary":"Peek"}`)
	if out.ActionLabel != "查看输出" || out.ShellMeta == nil || out.ShellMeta.ProcessAction != "output" {
		t.Fatalf("process_output: %s shell=%+v", out.ActionLabel, out.ShellMeta)
	}
}

func TestAntigravityUpdateWithoutTitleKeepsTheName(t *testing.T) {
	first := assimilateAgy("mcp_vantaloom_vantaloom_whoami", "execute", `{"toolSummary":"Get session identity"}`)
	// The completion carries only status and output; the host passes what it tracked from the first update.
	done := AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "agy-1",
		Status:     "completed",
		ToolItems:  []acp.ToolCallContent{{Type: "content", Content: &acp.ContentBlock{Type: "text", Text: "conversation_id: conv-1"}}},
	}, first.OriginTool, first.ACPKind, `{"toolSummary":"Get session identity"}`, 0, 0, "", nil)
	if done.FlowKind != "agent" || done.Title != "查看自己的会话 id" || done.ShellMeta != nil || done.Detail != "conversation_id: conv-1" {
		t.Fatalf("update: %s %q shell=%+v detail=%q", done.FlowKind, done.Title, done.ShellMeta, done.Detail)
	}
}

func TestTitledCommandStaysACommand(t *testing.T) {
	ev := AssimilateToolUpdate(acp.NormalizedUpdate{ToolCallID: "c", Title: "Run npm test", ToolKind: "execute"}, "", "", "", 0, 0, "", nil)
	if ev.ShellMeta == nil || ev.ShellMeta.Command != "npm test" {
		t.Fatalf("a titled command line is still a command: %+v", ev.ShellMeta)
	}
}
