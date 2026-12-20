package harness

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"vantaloom.dev/sdk/go/acp"
)

// testVendorProfile supplies sample adapter rules in unit tests (production adapters declare these in plugins/acp-*).
var testVendorProfile = NewToolAssimilationProfile(
	[]string{"mcp__vantaloom__", "mcp_vantaloom_"},
	[]ToolAssimilationRule{
		{NativeNames: []string{"TodoWrite", "update_steps", "create_goal"}, FlowKind: "plan", ActionLabel: "计划", ACPKind: "think", CanonicalTool: "vantaloom_plan"},
		{NativeNames: []string{"AskUserQuestion", "ask_question", "request_user_input"}, FlowKind: "plan-question", ActionLabel: "提问", ACPKind: "think"},
		{NativeNames: []string{"TaskOutput"}, FlowKind: "tool", ActionLabel: "查看输出", ACPKind: "execute", CanonicalTool: "vantaloom_process_output"},
		{NativeNames: []string{"KillShell", "TaskStop"}, FlowKind: "tool", ActionLabel: "杀掉进程", ACPKind: "execute", CanonicalTool: "vantaloom_process_kill"},
		{NativeNames: []string{"Agent"}, FlowKind: "subagent", ActionLabel: "子代理", ACPKind: "think", SubagentDispatch: SubagentDispatchCallBound},
		{NativeNames: []string{"invoke_subagent", "spawn_agent", "spawnAgent"}, FlowKind: "subagent", ActionLabel: "子代理", ACPKind: "think", SubagentDispatch: SubagentDispatchDetached},
		{NativeNames: []string{"manage_subagents", "wait_agent"}, FlowKind: "subagent", ActionLabel: "子代理", ACPKind: "think"},
		{NativeNames: []string{"Skill"}, FlowKind: "skill", ActionLabel: "技能", ACPKind: "read", CanonicalTool: "vantaloom_skill"},
		{NativeNames: []string{"Read", "read_file", "WebFetch", "read_url_content"}, FlowKind: "read", ActionLabel: "读取", ACPKind: "read", CanonicalTool: "vantaloom_read_file"},
		{NativeNames: []string{"ReadMcpResourceTool", "list_resources"}, FlowKind: "read", ActionLabel: "读取", ACPKind: "read", Trait: ToolTraitMCPResource},
		{NativeNames: []string{"Grep"}, FlowKind: "search", ActionLabel: "搜索", ACPKind: "search", CanonicalTool: "vantaloom_grep"},
		{NativeNames: []string{"ToolSearch", "search_marketplace"}, FlowKind: "search", ActionLabel: "搜索", ACPKind: "search", CanonicalTool: "vantaloom_grep", Trait: ToolTraitCatalogSearch},
		{NativeNames: []string{"Edit", "apply_patch"}, FlowKind: "change", ActionLabel: "编辑", ACPKind: "edit", CanonicalTool: "vantaloom_edit_file", Trait: ToolTraitFreeformPatch},
		{NativeNames: []string{"Write"}, FlowKind: "change", ActionLabel: "编辑", ACPKind: "edit", CanonicalTool: "vantaloom_write_file"},
		{NativeNames: []string{"Bash", "exec_command", "run_command"}, FlowKind: "tool", ActionLabel: "运行", ACPKind: "execute", CanonicalTool: "vantaloom_exec"},
	},
)

func TestAssimilateToolUpdate_ClaudeEditRealLCSDiff(t *testing.T) {
	ws := t.TempDir()
	oldSnippet := "line1\nline2\nconst count = 1;\nline4\nline5"
	newSnippet := "line1\nline2\nconst count = 2;\nline4\nline5"
	rawIn, _ := json.Marshal(map[string]any{
		"file_path":  filepath.Join(ws, "src", "counter.ts"),
		"old_string": oldSnippet,
		"new_string": newSnippet,
	})

	ev := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "toolu_01",
			Status:     "completed",
			RawInput:   rawIn,
			Meta:       map[string]any{"toolName": "Edit"},
		},
		"",
		"",
		"",
		1700000000000,
		15,
		ws,
		[]string{ws},
	)

	if ev.FlowKind != "change" || ev.ActionLabel != "编辑" || ev.CanonicalTool != "vantaloom_edit_file" {
		t.Fatalf("unexpected classification: %+v", ev)
	}
	if len(ev.Files) != 1 || ev.Files[0].Name != "counter.ts" || ev.Files[0].Kind != "diff" {
		t.Fatalf("expected 1 diff file counter.ts, got %+v", ev.Files)
	}
	if ev.TotalAdditions == nil || *ev.TotalAdditions != 1 || ev.TotalDeletions == nil || *ev.TotalDeletions != 1 {
		t.Fatalf("expected exact LCS +1/-1 line count (not +5/-5), got +%v/-%v", ev.TotalAdditions, ev.TotalDeletions)
	}
	if !strings.Contains(ev.PrimaryDiff, "--- a/src/counter.ts") || !strings.Contains(ev.PrimaryDiff, "-const count = 1;") || !strings.Contains(ev.PrimaryDiff, "+const count = 2;") {
		t.Fatalf("unexpected unified diff:\n%s", ev.PrimaryDiff)
	}
}

func TestAssimilateToolUpdate_CodexApplyPatchMultiFile(t *testing.T) {
	ws := t.TempDir()
	patchText := strings.Join([]string{
		"*** Begin Patch",
		"*** Update File: pkg/a.go",
		"@@",
		" package pkg",
		"-var X = 1",
		"+var X = 2",
		"+var Y = 3",
		"*** Add File: pkg/b.go",
		"+package pkg",
		"+func Hello() {}",
		"*** End Patch",
	}, "\n")
	rawIn, _ := json.Marshal(map[string]any{"patch": patchText})

	ev := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_patch_1",
			Status:     "completed",
			RawInput:   rawIn,
		},
		"",
		"",
		"",
		1700000000000,
		22,
		ws,
		[]string{ws},
	)

	if ev.FlowKind != "change" || ev.ActionLabel != "编辑" {
		t.Fatalf("expected change/编辑, got %s/%s", ev.FlowKind, ev.ActionLabel)
	}
	if len(ev.Files) != 2 {
		t.Fatalf("expected 2 assimilated files from multi-file apply_patch, got %d: %+v", len(ev.Files), ev.Files)
	}
	if ev.TotalAdditions == nil || *ev.TotalAdditions != 4 || ev.TotalDeletions == nil || *ev.TotalDeletions != 1 {
		t.Fatalf("expected +4/-1 across 2 files, got +%v/-%v", ev.TotalAdditions, ev.TotalDeletions)
	}
}

func TestAssimilateToolUpdate_GrepPreservesQueryAndExtractsHitFiles(t *testing.T) {
	ws := t.TempDir()
	rawIn, _ := json.Marshal(map[string]any{"pattern": "StartTurnRequest"})
	rawOut, _ := json.Marshal("plugins/acp-host/service/handler.go:875:func (h *Handler) StartTurn\napps/workbench/plugins/conversation-data/real-service.ts:1485:StartTurnRequestSchema\n")

	// Simulate `tool_call_update` omitting `RawInput` and relying on `prevRawInput` + `prevToolName`!
	ev := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "toolu_grep",
			Status:     "completed",
			RawOutput:  rawOut,
		},
		"Grep",
		"search",
		string(rawIn),
		1700000000000,
		18,
		ws,
		[]string{ws},
	)

	if ev.FlowKind != "search" || ev.ActionLabel != "搜索" || ev.Title != "StartTurnRequest" {
		t.Fatalf("expected search/搜索/StartTurnRequest, got %+v", ev)
	}
	if len(ev.Files) != 2 || ev.Files[0].Name != "handler.go" || ev.Files[1].Name != "real-service.ts" {
		t.Fatalf("expected 2 clickable hit files, got %+v", ev.Files)
	}
}

func TestAssimilateToolUpdate_ShellUnwrappingAndPlanNormalization(t *testing.T) {
	ws := t.TempDir()
	bashIn, _ := json.Marshal(map[string]any{"command": "/bin/bash -lc 'go test ./...'"})
	bashOut, _ := json.Marshal(map[string]any{"stdout": "ok", "exitCode": 0})
	shellEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_bash",
			Status:     "completed",
			RawInput:   bashIn,
			RawOutput:  bashOut,
			Meta:       map[string]any{"toolName": "exec_command"},
		},
		"",
		"",
		"",
		1700000000000,
		120,
		ws,
		[]string{ws},
	)
	if shellEv.FlowKind != "tool" || shellEv.ShellMeta == nil || shellEv.ShellMeta.Command != "go test ./..." {
		t.Fatalf("expected unwrapped shell command 'go test ./...', got %+v (shellMeta=%+v)", shellEv, shellEv.ShellMeta)
	}
	if shellEv.ShellMeta.ExitCode == nil || *shellEv.ShellMeta.ExitCode != 0 {
		t.Fatalf("expected exitCode 0, got %+v", shellEv.ShellMeta.ExitCode)
	}

	todoIn, _ := json.Marshal(map[string]any{
		"todos": []map[string]any{
			{"content": "Inspect Dual-Track contract", "status": "completed"},
			{"content": "Verify agent-pulled models", "status": "in_progress"},
		},
	})
	planEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "toolu_todo",
			Status:     "completed",
			RawInput:   todoIn,
			Meta:       map[string]any{"toolName": "TodoWrite"},
		},
		"",
		"",
		"",
		1700000000000,
		5,
		ws,
		[]string{ws},
	)
	if planEv.FlowKind != "plan" || planEv.ActionLabel != "计划" || len(planEv.PlanEntries) != 2 || len(planEv.PlanSteps) != 2 {
		t.Fatalf("expected assimilated plan event with 2 entries and 2 planSteps, got %+v", planEv)
	}
	payloadJSON := planEv.BuildPayloadJSON("toolu_todo", "claude-code", "direct_endpoint", string(todoIn))
	if !strings.Contains(payloadJSON, `"planSteps"`) {
		t.Fatalf("expected payloadJSON to include planSteps for frontend PlanEventLine, got %s", payloadJSON)
	}
}

func TestAssimilateToolUpdate_AntigravityMcpUrlSubagentQuestionAndSkill(t *testing.T) {
	ws := t.TempDir()

	// 1. Antigravity single-underscore `mcp_vantaloom_vantaloom_read_file` + deduplication of relative vs absolute location
	readIn, _ := json.Marshal(map[string]any{"path": "hello.txt"})
	readEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_agy_read",
			Status:     "completed",
			RawInput:   readIn,
			Locations:  []acp.ToolCallLocation{{Path: filepath.Join(ws, "hello.txt"), Line: 1}},
			Meta:       map[string]any{"toolName": "mcp_vantaloom_vantaloom_read_file"},
		},
		"", "", "", 1700000000000, 10, ws, []string{ws},
	)
	if readEv.FlowKind != "read" || readEv.CanonicalTool != "vantaloom_read_file" || len(readEv.Files) != 1 {
		t.Fatalf("expected 1 deduplicated read file for mcp_vantaloom_vantaloom_read_file, got kind=%s tool=%s files=%+v",
			readEv.FlowKind, readEv.CanonicalTool, readEv.Files)
	}

	// 2. WebFetch HTTP URL must never be corrupted into a local Windows disk path
	urlIn, _ := json.Marshal(map[string]any{"url": "https://example.com/docs/api"})
	urlEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_webfetch",
			Status:     "completed",
			RawInput:   urlIn,
			Meta:       map[string]any{"toolName": "WebFetch"},
		},
		"", "", "", 1700000000000, 35, ws, []string{ws},
	)
	if urlEv.FlowKind != "read" || len(urlEv.Files) != 0 || urlEv.Title != "https://example.com/docs/api" {
		t.Fatalf("expected clean URL read row with 0 local files, got title=%q files=%+v", urlEv.Title, urlEv.Files)
	}

	// 3. Antigravity `update_steps` -> `plan` with `planSteps`
	stepsIn, _ := json.Marshal(map[string]any{
		"steps": []map[string]any{
			{"title": "Audit adapters", "status": "done"},
			{"title": "Verify rendering", "status": "in_progress"},
		},
	})
	stepsEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_steps",
			Status:     "completed",
			RawInput:   stepsIn,
			Meta:       map[string]any{"toolName": "update_steps"},
		},
		"", "", "", 1700000000000, 5, ws, []string{ws},
	)
	if stepsEv.FlowKind != "plan" || len(stepsEv.PlanSteps) != 2 || stepsEv.PlanSteps[0].Status != "completed" || stepsEv.Title != "Verify rendering" {
		t.Fatalf("unexpected update_steps assimilation: %+v", stepsEv)
	}

	// 4. `AskUserQuestion` -> `plan-question` with `questions`
	qIn, _ := json.Marshal(map[string]any{
		"questions": []map[string]any{
			{
				"header":   "track",
				"question": "Which track mode should we test?",
				"options":  []map[string]any{{"label": "Direct", "description": "Dedicated direct"}, {"label": "Gateway"}},
			},
		},
	})
	qEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_ask",
			Status:     "in_progress",
			RawInput:   qIn,
			Meta:       map[string]any{"toolName": "AskUserQuestion"},
		},
		"", "", "", 1700000000000, 0, ws, []string{ws},
	)
	if qEv.FlowKind != "plan-question" || len(qEv.Questions) != 1 || len(qEv.Questions[0].Options) != 2 {
		t.Fatalf("unexpected AskUserQuestion assimilation: %+v", qEv)
	}

	// 5. `invoke_subagent` -> `subagent` with inline `subagents` card
	subIn, _ := json.Marshal(map[string]any{
		"TypeName": "research",
		"Role":     "Protocol Auditor",
		"Model":    "flash",
		"Prompt":   "Inspect wire tools",
	})
	subEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_sub",
			Status:     "completed",
			RawInput:   subIn,
			RawOutput:  json.RawMessage(`"All 15 tools verified."`),
			Meta:       map[string]any{"toolName": "invoke_subagent"},
		},
		"", "", "", 1700000000000, 420, ws, []string{ws},
	)
	if subEv.FlowKind != "subagent" || len(subEv.Subagents) != 1 || !subEv.Subagents[0].Inline || subEv.Subagents[0].Result != "All 15 tools verified." {
		t.Fatalf("unexpected invoke_subagent assimilation: %+v", subEv)
	}

	// 5b. Vantaloom `spawn_subagent` -> `subagent`: the description names the row, the prompt is its detail.
	spawnIn, _ := json.Marshal(map[string]any{"description": "Explore the repo", "prompt": "List the Go modules."})
	spawnEv := AssimilateToolUpdate(
		acp.NormalizedUpdate{
			ToolCallID: "call_spawn",
			Status:     "in_progress",
			RawInput:   spawnIn,
			Meta:       map[string]any{"toolName": "spawn_subagent"},
		},
		"", "", "", 1700000000000, 0, ws, []string{ws},
	)
	if spawnEv.FlowKind != "subagent" || spawnEv.Title != "Explore the repo" || len(spawnEv.Subagents) != 1 ||
		spawnEv.Subagents[0].Detail != "List the Go modules." || !spawnEv.Subagents[0].IsRunning {
		t.Fatalf("unexpected spawn_subagent assimilation: %+v", spawnEv)
	}

	// 6. `ToolSearch` -> `search` without fake `ShellMeta`
	tsIn, _ := json.Marshal(map[string]any{"query": "select:mcp__vantaloom__vantaloom_read_file"})
	tsEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_ts",
			Status:     "completed",
			RawInput:   tsIn,
			Meta:       map[string]any{"toolName": "ToolSearch"},
		},
		"", "", "", 1700000000000, 12, ws, []string{ws},
	)
	if tsEv.FlowKind != "search" || tsEv.ShellMeta != nil {
		t.Fatalf("expected ToolSearch to classify as search without ShellMeta, got %+v", tsEv)
	}

	// 7. `Skill` -> `skill`
	skIn, _ := json.Marshal(map[string]any{"skill": "antigravity-guide"})
	skEv := AssimilateToolUpdateWithProfile(
		testVendorProfile,
		acp.NormalizedUpdate{
			ToolCallID: "call_sk",
			Status:     "completed",
			RawInput:   skIn,
			Meta:       map[string]any{"toolName": "Skill"},
		},
		"", "", "", 1700000000000, 8, ws, []string{ws},
	)
	if skEv.FlowKind != "skill" || skEv.ActionLabel != "技能" || skEv.Title != "antigravity-guide" {
		t.Fatalf("unexpected Skill assimilation: %+v", skEv)
	}

	// 8. `file://` URI and `agy acp` Windows drive-letter-without-slash (`C:Users/...`) deduplicate to `files=1`
	fullHello := filepath.Join(ws, "hello.txt")
	fileURI := "file:///" + filepath.ToSlash(fullHello)
	uriReadIn, _ := json.Marshal(map[string]any{"Path": fullHello})
	malformedLoc := filepath.ToSlash(fullHello)
	if len(malformedLoc) >= 3 && malformedLoc[1] == ':' && malformedLoc[2] == '/' {
		malformedLoc = malformedLoc[:2] + malformedLoc[3:]
	}
	uriReadEv := AssimilateToolUpdate(
		acp.NormalizedUpdate{
			ToolCallID: "call_agy_uri_dedup",
			Status:     "completed",
			RawInput:   uriReadIn,
			Locations: []acp.ToolCallLocation{
				{Path: fileURI, Line: 1},
				{Path: malformedLoc, Line: 1},
				{Path: "/" + filepath.ToSlash(fullHello), Line: 1},
				{Path: "/" + malformedLoc, Line: 1},
			},
		},
		"", "", "", 1700000000000, 3, ws, []string{ws},
	)
	if len(uriReadEv.Files) != 1 {
		t.Fatalf("expected file:// and malformed drive path to deduplicate to 1 file, got %d: %+v", len(uriReadEv.Files), uriReadEv.Files)
	}
}

func TestRenderSafeHandoffPreamble_PreservesNewestRounds(t *testing.T) {
	preamble := RenderSafeHandoffPreamble([]HandoffRound{
		{
			SourceRuntime: "vantaloom",
			SourceTrack:   "custom_gateway",
			Items: []HandoffItem{
				{Kind: "user", Text: "Read config.toml"},
				{Kind: "tool", ToolName: "vantaloom_read_file", ArgsJSON: `{"path":"config.toml"}`, OutputText: "port = 8790"},
				{Kind: "assistant", Text: "The configured port is 8790."},
			},
		},
	}, 4096)

	for _, needle := range []string{"<conversation_handoff>", "vantaloom · custom_gateway", "port = 8790", "</conversation_handoff>"} {
		if !strings.Contains(preamble, needle) {
			t.Fatalf("handoff preamble missing %q:\n%s", needle, preamble)
		}
	}
}

// L75: a permission request for one of Vantaloom's own tools through the agent's mount is left to harness; a generic
// call envelope an adapter also lists as a prefix (Codex "functions.") is not a mount.
func TestIsHostMountedTool(t *testing.T) {
	p := NewToolAssimilationProfile([]string{"mcp__vantaloom__", "functions."}, nil)
	for name, want := range map[string]bool{
		"mcp__vantaloom__vantaloom_exec": true,
		"mcp__vantaloom__":               false,
		"functions.exec_command":         false,
		"Bash":                           false,
		"mcp__github__create_issue":      false,
	} {
		if got := p.IsHostMountedTool(name); got != want {
			t.Fatalf("IsHostMountedTool(%q) = %v", name, got)
		}
	}
	var nilProfile *ToolAssimilationProfile
	if nilProfile.IsHostMountedTool("mcp__vantaloom__vantaloom_exec") {
		t.Fatal("nil profile")
	}
}
