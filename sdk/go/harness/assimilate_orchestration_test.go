package harness

import (
	"encoding/json"
	"testing"

	"vantaloom.dev/sdk/go/acp"
)

// Every agent's call of the orchestration tools (Claude Code's mcp__vantaloom__…, Antigravity's mcp_vantaloom_…, the
// bare name from Vantaloom / Codex) becomes the same peer-orchestration row.
func TestOrchestrationToolsBecomeThePeerRow(t *testing.T) {
	for _, name := range []string{"mcp__vantaloom__vantaloom_session_send", "mcp_vantaloom_vantaloom_session_send", "vantaloom_session_send"} {
		ev := AssimilateToolUpdate(acp.NormalizedUpdate{
			ToolCallID: "c1",
			Status:     "completed",
			Meta:       map[string]any{"toolName": name},
			RawInput:   json.RawMessage(`{"session_id":"conv-a","message":"## 结论\n- 一","notify_on_response":true}`),
			ToolItems:  []acp.ToolCallContent{{Type: "content", Content: &acp.ContentBlock{Type: "text", Text: "delivery: woke\nto: conv-a \"甲\" (Claude Code)"}}},
		}, "", "", "", 0, 0, "", nil)
		if ev.FlowKind != "agent" || ev.Orchestration == nil {
			t.Fatalf("%s → kind %q, orchestration %+v", name, ev.FlowKind, ev.Orchestration)
		}
		o := ev.Orchestration
		if o.Action != "send" || o.PeerConversationID != "conv-a" || o.Message != "## 结论\n- 一" || !o.Notify || o.Delivery != "woke" {
			t.Fatalf("%s → %+v", name, o)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(ev.BuildPayloadJSON("c1", "claude-code", "direct", "")), &payload); err != nil {
			t.Fatal(err)
		}
		if payload["peerConversationId"] != "conv-a" || payload["orchestration"] == nil {
			t.Fatalf("payload %v", payload)
		}
	}

	sub := AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "c2", Meta: map[string]any{"toolName": "vantaloom_session_send"},
		RawInput: json.RawMessage(`{"session_id":"conv-b","notify_on_response":true}`),
	}, "", "", "", 0, 0, "", nil)
	if sub.Orchestration.Action != "subscribe" {
		t.Fatalf("pure subscription → %+v", sub.Orchestration)
	}
	who := AssimilateToolUpdate(acp.NormalizedUpdate{ToolCallID: "c3", Meta: map[string]any{"toolName": "vantaloom_whoami"}}, "", "", "", 0, 0, "", nil)
	if who.FlowKind != "agent" || who.Orchestration.Action != "whoami" {
		t.Fatalf("whoami → %q %+v", who.FlowKind, who.Orchestration)
	}
	// L55: the tools that change sessions are peer rows too; their title also names the approval card.
	cases := []struct {
		name, input, output string
		action, peer, title string
	}{
		{"mcp__vantaloom__vantaloom_session_fork", `{}`, "", "fork", "", "Fork 这个会话"},
		{"vantaloom_session_fork", `{"session_id":"conv-a","title":"试试 B"}`, "", "fork", "conv-a", "Fork 会话 conv-a"},
		{"vantaloom_session_create", `{"title":"新\n任务","message":"开始","notify_on_response":true}`, "created: conv-new \"新 任务\" (Codex)\nlink: x\ndelivery: woke\n", "create", "conv-new", "新建会话「新 任务」"},
		{"vantaloom_session_rename", `{"title":"新名字"}`, "", "rename", "", "给这个会话改名为「新名字」"},
		{"vantaloom_session_rename", `{"session_id":"conv-b","title":"新名字"}`, "", "rename", "conv-b", "给会话 conv-b 改名为「新名字」"},
		{"vantaloom_session_archive", `{"session_id":"conv-c","archived":true}`, "", "archive", "conv-c", "归档会话 conv-c"},
		{"vantaloom_session_archive", `{"session_id":"conv-c","archived":false}`, "", "unarchive", "conv-c", "取消归档会话 conv-c"},
	}
	for _, c := range cases {
		ev := AssimilateToolUpdate(acp.NormalizedUpdate{
			ToolCallID: "c9", Status: "completed", Meta: map[string]any{"toolName": c.name}, RawInput: json.RawMessage(c.input),
			ToolItems: []acp.ToolCallContent{{Type: "content", Content: &acp.ContentBlock{Type: "text", Text: c.output}}},
		}, "", "", "", 0, 0, "", nil)
		if ev.FlowKind != "agent" || ev.ActionLabel != "同伴" || ev.Orchestration == nil {
			t.Fatalf("%s %s → kind %q label %q %+v", c.name, c.input, ev.FlowKind, ev.ActionLabel, ev.Orchestration)
		}
		if o := ev.Orchestration; o.Action != c.action || o.PeerConversationID != c.peer || ev.Title != c.title {
			t.Fatalf("%s %s → %+v title %q", c.name, c.input, o, ev.Title)
		}
	}
	created := AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "c10", Status: "completed", Meta: map[string]any{"toolName": "vantaloom_session_create"},
		RawInput:  json.RawMessage(`{"message":"开始","notify_on_response":true}`),
		ToolItems: []acp.ToolCallContent{{Type: "content", Content: &acp.ContentBlock{Type: "text", Text: "created: conv-new \"新对话\" (Codex)\ndelivery: woke"}}},
	}, "", "", "", 0, 0, "", nil)
	if o := created.Orchestration; o.Message != "开始" || !o.Notify || o.Delivery != "woke" {
		t.Fatalf("create with a message → %+v", o)
	}

	wait := AssimilateToolUpdate(acp.NormalizedUpdate{
		ToolCallID: "c4", Meta: map[string]any{"toolName": "vantaloom_wait"}, RawInput: json.RawMessage(`{"seconds":20,"reason":"等页面加载"}`),
	}, "", "", "", 0, 0, "", nil)
	if wait.FlowKind != "tool" || wait.ActionLabel != "等待" || wait.Title != "等页面加载" || wait.ShellMeta != nil {
		t.Fatalf("wait → %q %q %q %+v", wait.FlowKind, wait.ActionLabel, wait.Title, wait.ShellMeta)
	}
}
