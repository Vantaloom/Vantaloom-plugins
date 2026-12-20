package harness

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"vantaloom.dev/sdk/go/acp"
)

// E5: the same job renders as the same row whichever agent called it (E5-tool-audit-should.md §2).

func assimilateNamed(toolName, kindHint, rawInput string) AssimilatedToolEvent {
	return AssimilateToolUpdateWithProfile(testVendorProfile, acp.NormalizedUpdate{
		ToolCallID: "call-1",
		Status:     "completed",
		Title:      toolName,
		ToolKind:   kindHint,
		RawInput:   json.RawMessage(rawInput),
		Meta:       map[string]any{"toolName": toolName},
	}, "", "", "", 0, 0, "", nil)
}

func TestVantaloomWebSearchAndWebReadAreCanonicalRows(t *testing.T) {
	ws := AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "call-ws",
		Status:     "completed",
		Title:      "vantaloom_web_search",
		ToolKind:   "execute",
		RawInput:   json.RawMessage(`{"query":"Go 1.24 release notes"}`),
		RawOutput:  json.RawMessage(`"src/fake.go:10: should not be scraped as workspace file"`),
		Meta:       map[string]any{"toolName": "mcp__vantaloom__vantaloom_web_search"},
	}, "", "", "", 0, 0, "", nil)
	if ws.FlowKind != "search" || ws.ActionLabel != "搜索" || ws.Title != "Go 1.24 release notes" || len(ws.Files) != 0 {
		t.Fatalf("vantaloom_web_search: got %+v", ws)
	}
	wr := AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "call-wr",
		Status:     "completed",
		Title:      "vantaloom_web_read",
		ToolKind:   "execute",
		RawInput:   json.RawMessage(`{"url":"https://go.dev/doc/go1.24"}`),
		Meta:       map[string]any{"toolName": "mcp_vantaloom_vantaloom_web_read"},
	}, "", "", "", 0, 0, "", nil)
	if wr.FlowKind != "read" || wr.ActionLabel != "读取" || wr.Title != "https://go.dev/doc/go1.24" || len(wr.Files) != 0 {
		t.Fatalf("vantaloom_web_read: got %+v", wr)
	}
}

func TestNilProfileDoesNotHardcodeVendorTools(t *testing.T) {
	// Without an adapter profile, vendor-exclusive tool names fall back to generic tool rows rather than hidden SDK tables.
	ev := AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "call-v",
		Status:     "completed",
		Title:      "TodoWrite",
		RawInput:   json.RawMessage(`{"note":"opaque"}`),
		Meta:       map[string]any{"toolName": "TodoWrite"},
	}, "", "", "", 0, 0, "", nil)
	if ev.FlowKind != "tool" || ev.ActionLabel != "工具" {
		t.Fatalf("expected vendor tool without profile to remain generic tool row, got %s/%s", ev.FlowKind, ev.ActionLabel)
	}
}

func TestInstalledMCPToolRendersAlikeForEveryAgent(t *testing.T) {
	// Claude (mount prefix, bridge kind execute), Antigravity (single-underscore prefix), Codex (dynamic tool, its
	// kind guessed from "create" = edit), Vantaloom (bare name).
	for _, tc := range []struct{ name, kind string }{
		{"mcp__vantaloom__github__create_issue", "execute"},
		{"mcp_vantaloom_github__create_issue", ""},
		{"github__create_issue", "edit"},
		{"github__create_issue", "other"},
	} {
		ev := assimilateNamed(tc.name, tc.kind, `{"title":"Bug","body":"x"}`)
		if ev.FlowKind != "tool" || ev.ActionLabel != "调用" || ev.Title != "github · create_issue" {
			t.Fatalf("%s/%s: want tool/调用/github · create_issue, got %s/%s/%q", tc.name, tc.kind, ev.FlowKind, ev.ActionLabel, ev.Title)
		}
		if ev.ShellMeta != nil || len(ev.Files) != 0 {
			t.Fatalf("%s: an MCP tool is neither a command nor a file change: %+v", tc.name, ev)
		}
		if ev.CanonicalTool != "github__create_issue" {
			t.Fatalf("%s: canonical tool %q", tc.name, ev.CanonicalTool)
		}
	}
}

func TestVendorOwnMCPToolRendersAsMCP(t *testing.T) {
	// Claude Code's own servers and Codex's native MCP calls (its bridge names them mcp__<server>__<tool>).
	ev := assimilateNamed("mcp__context7__resolve-library-id", "execute", `{"libraryName":"react"}`)
	if ev.FlowKind != "tool" || ev.ActionLabel != "调用" || ev.Title != "context7 · resolve-library-id" || ev.ShellMeta != nil {
		t.Fatalf("got %s/%s/%q shell=%v", ev.FlowKind, ev.ActionLabel, ev.Title, ev.ShellMeta)
	}
}

func TestMCPToolPartsRejectsNonMCPNames(t *testing.T) {
	for _, n := range []string{"vantaloom_read_file", "Bash", "Some__Tool", "__x", "a__", "mcp__x"} {
		if _, _, ok := MCPToolParts(n); ok {
			t.Fatalf("%q is not an MCP tool name", n)
		}
	}
}

func TestUpdateMemoryIsAMemoryRow(t *testing.T) {
	ev := assimilateNamed("mcp__vantaloom__vantaloom_update_memory", "execute", `{"scope":"system","action":"add","text":"用户偏好中文回复"}`)
	if ev.FlowKind != "memory" || ev.ActionLabel != "记忆" || ev.Title != "用户偏好中文回复" || ev.ShellMeta != nil {
		t.Fatalf("got %s/%s/%q shell=%v", ev.FlowKind, ev.ActionLabel, ev.Title, ev.ShellMeta)
	}
	rm := assimilateNamed("vantaloom_update_memory", "other", `{"scope":"session","action":"remove","old_text":"旧的一条"}`)
	if rm.FlowKind != "memory" || rm.Title != "旧的一条" {
		t.Fatalf("remove: got %s/%q", rm.FlowKind, rm.Title)
	}
}

func TestInstallMCPServerIsNotACommand(t *testing.T) {
	ev := assimilateNamed("mcp__vantaloom__vantaloom_install_mcp_server", "execute", `{"name":"github","scope":"system","command":"npx","args":["-y","@modelcontextprotocol/server-github"]}`)
	if ev.FlowKind != "tool" || ev.ActionLabel != "安装 MCP 服务" || ev.Title != "github" || ev.ShellMeta != nil {
		t.Fatalf("got %s/%s/%q shell=%v", ev.FlowKind, ev.ActionLabel, ev.Title, ev.ShellMeta)
	}
}

func TestUnknownNamedToolIsNotAFakeCommand(t *testing.T) {
	// Claude's bridge marks every tool it does not know as execute.
	ev := assimilateNamed("PushNotification", "execute", `{"message":"done"}`)
	if ev.FlowKind != "tool" || ev.ActionLabel != "工具" || ev.ShellMeta != nil || ev.CanonicalTool != "PushNotification" {
		t.Fatalf("got %s/%s canonical=%s shell=%v", ev.FlowKind, ev.ActionLabel, ev.CanonicalTool, ev.ShellMeta)
	}
	// One that carries a command line is a command.
	mon := assimilateNamed("Monitor", "execute", `{"command":"tail -f build.log","description":"盯构建日志"}`)
	if mon.ActionLabel != "运行" || mon.ShellMeta == nil || mon.ShellMeta.Command != "tail -f build.log" || mon.Title != "盯构建日志" {
		t.Fatalf("got %s %q shell=%+v", mon.ActionLabel, mon.Title, mon.ShellMeta)
	}
}

func TestClaudeBackgroundTaskToolsAreProcessRows(t *testing.T) {
	out := assimilateNamed("TaskOutput", "execute", `{"task_id":"b7x2k","block":false}`)
	if out.ActionLabel != "查看输出" || out.ShellMeta == nil || out.ShellMeta.ProcessAction != "output" || out.ShellMeta.ShellID != "b7x2k" || out.Title != "b7x2k" {
		t.Fatalf("TaskOutput: got %s %q meta=%+v", out.ActionLabel, out.Title, out.ShellMeta)
	}
	stop := assimilateNamed("KillShell", "execute", `{"shell_id":"b7x2k"}`)
	if stop.ActionLabel != "杀掉进程" || stop.ShellMeta == nil || stop.ShellMeta.ProcessAction != "kill" {
		t.Fatalf("KillShell: got %s meta=%+v", stop.ActionLabel, stop.ShellMeta)
	}
}

func TestAskUserIsAQuestionLikeTheOthers(t *testing.T) {
	in := `{"questions":[{"question":"用哪个库？","options":[{"label":"A"},{"label":"B"}]}]}`
	for _, n := range []string{"ask_user", "AskUserQuestion", "request_user_input", "ask_question"} {
		if ev := assimilateNamed(n, "think", in); ev.FlowKind != "plan-question" {
			t.Fatalf("%s: got %s", n, ev.FlowKind)
		}
	}
}

func TestMCPResourceToolsAreReads(t *testing.T) {
	ev := assimilateNamed("ReadMcpResourceTool", "execute", `{"server":"github","uri":"repo://issues"}`)
	if ev.FlowKind != "read" || ev.Title != "github · repo://issues" || ev.ShellMeta != nil {
		t.Fatalf("got %s %q", ev.FlowKind, ev.Title)
	}
	ls := assimilateNamed("list_resources", "", `{"server":"github"}`)
	if ls.FlowKind != "read" || ls.Title != "github" {
		t.Fatalf("got %s %q", ls.FlowKind, ls.Title)
	}
}

func TestSkillManifestReadIsASkillRow(t *testing.T) {
	ws := t.TempDir()
	p := filepath.Join(ws, "capabilities", "skills", "pdf-tools", "SKILL.md")
	raw, _ := json.Marshal(map[string]any{"file_path": p})
	for _, n := range []string{"vantaloom_read_file", "Read", "read_file"} {
		ev := assimilateNamed(n, "read", string(raw))
		if ev.FlowKind != "skill" || ev.ActionLabel != "技能" || ev.Title != "pdf-tools" || len(ev.Files) != 1 {
			t.Fatalf("%s: got %s/%s/%q files=%v", n, ev.FlowKind, ev.ActionLabel, ev.Title, ev.Files)
		}
	}
	other, _ := json.Marshal(map[string]any{"file_path": filepath.Join(ws, "README.md")})
	if ev := assimilateNamed("Read", "read", string(other)); ev.FlowKind != "read" {
		t.Fatalf("a plain read stays a read: %s", ev.FlowKind)
	}
}
