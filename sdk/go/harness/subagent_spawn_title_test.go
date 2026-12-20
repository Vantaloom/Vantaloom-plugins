package harness

import "testing"

// Codex's spawn_agent has no description: its row reads as the task's first line, not "spawnAgent"; a dispatch with
// a description (Claude Code's Agent) keeps it.
func TestSpawnDispatchRowReadsAsItsTask(t *testing.T) {
	got := extractAssimilatedSubagentsWithProfile(testVendorProfile, "c1", "spawnAgent", "spawnAgent", map[string]any{"tool": "spawnAgent", "prompt": "Count to 3\nthen reply done"}, "", true, false, 0)
	if len(got) == 0 || got[0].Title != "Count to 3" {
		t.Fatalf("codex spawn row: %+v", got)
	}
	got = extractAssimilatedSubagentsWithProfile(testVendorProfile, "c2", "Agent", "Agent", map[string]any{"description": "Explore the repo", "prompt": "List modules"}, "", true, false, 0)
	if len(got) == 0 || got[0].Title != "Explore the repo" {
		t.Fatalf("agent row: %+v", got)
	}
	// Codex wait names the sub-agents it waits for (the bridge's title); a title that is only the tool name is not used.
	got = extractAssimilatedSubagentsWithProfile(testVendorProfile, "c3", "wait_agent", "Count to 3", map[string]any{"tool": "wait", "receiverThreadIds": []any{"t1"}}, "", true, false, 0)
	if len(got) == 0 || got[0].Title != "Count to 3" {
		t.Fatalf("wait row: %+v", got)
	}
	got = extractAssimilatedSubagentsWithProfile(testVendorProfile, "c4", "wait_agent", "wait_agent", map[string]any{"tool": "wait"}, "", true, false, 0)
	if len(got) == 0 || got[0].Title == "" {
		t.Fatalf("wait row without names: %+v", got)
	}
	// Antigravity send_message names its recipient only by conversation id: the row reads as the message.
	got = extractAssimilatedSubagentsWithProfile(testVendorProfile, "c5", "send_message", "send_message", map[string]any{"Recipient": "4bac63bb-3520-4337-a22c-9a3a377223f4", "Message": "sub-hello\nmore"}, "", false, false, 0)
	if len(got) == 0 || got[0].Title != "sub-hello" || got[0].ID != "4bac63bb-3520-4337-a22c-9a3a377223f4" {
		t.Fatalf("send_message row: %+v", got)
	}
	// Antigravity's "Run <tool>" title says no more than the tool name.
	got = extractAssimilatedSubagentsWithProfile(testVendorProfile, "c7", "manage_subagents", "Run manage_subagents", map[string]any{"Action": "list"}, "", false, false, 0)
	if len(got) == 0 || got[0].Title == "Run manage_subagents" || got[0].Title == "" {
		t.Fatalf("manage_subagents row: %+v", got)
	}
	// A recipient with a readable name keeps it.
	got = extractAssimilatedSubagentsWithProfile(testVendorProfile, "c6", "send_message", "send_message", map[string]any{"Recipient": "reviewer", "Message": "check this"}, "", false, false, 0)
	if len(got) == 0 || got[0].Title != "reviewer" {
		t.Fatalf("named recipient: %+v", got)
	}
}
