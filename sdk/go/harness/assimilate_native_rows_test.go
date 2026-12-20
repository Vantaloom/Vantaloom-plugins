package harness

import (
	"encoding/json"
	"strings"
	"testing"

	"vantaloom.dev/sdk/go/acp"
)

// L81: native tools the agents' official tracks keep, assimilated onto the existing rows. The rules mirror what the
// adapters declare (plugins/acp-*/tool_assimilation.go).
var l81Profile = NewToolAssimilationProfile(
	[]string{"mcp__vantaloom__", "mcp_vantaloom_"},
	[]ToolAssimilationRule{
		{NativeNames: []string{"TaskCreate", "TaskUpdate"}, FlowKind: "plan", ActionLabel: "计划", ACPKind: "think", CanonicalTool: "vantaloom_plan"},
		{NativeNames: []string{"ProposeGoal", "SetGoal"}, FlowKind: "plan", ActionLabel: "目标", ACPKind: "think", CanonicalTool: acp.GoalToolName},
		{NativeNames: []string{"ScheduleWakeup", "CronCreate", "sleep", "schedule"}, FlowKind: "tool", ActionLabel: "定时", ACPKind: "other", CanonicalTool: "vantaloom_wait"},
		{NativeNames: []string{"CronDelete"}, FlowKind: "tool", ActionLabel: "取消定时", ACPKind: "other", CanonicalTool: "vantaloom_wait"},
		{NativeNames: []string{"Monitor"}, FlowKind: "tool", ActionLabel: "监视", ACPKind: "execute", CanonicalTool: "vantaloom_exec"},
		{NativeNames: []string{"EnterWorktree", "ExitWorktree"}, FlowKind: "tool", ActionLabel: "工作树", ACPKind: "other"},
		{NativeNames: []string{"write_stdin"}, FlowKind: "tool", ActionLabel: "发送输入", ACPKind: "execute", CanonicalTool: "vantaloom_process_input"},
		{NativeNames: []string{"manage_task"}, FlowKind: "tool", ActionLabel: "查看输出", ACPKind: "execute", CanonicalTool: "vantaloom_process_output", Trait: ToolTraitActionArg},
		{NativeNames: []string{"manage_subagents"}, FlowKind: "subagent", ActionLabel: "子代理", ACPKind: "think", Trait: ToolTraitActionArg},
		{NativeNames: []string{"swarm", "Workflow"}, FlowKind: "subagent", ActionLabel: subagentOrchestrateLabel, ACPKind: "think"},
	},
)

func assimilateL81(tool, title, kind, input, output string) AssimilatedToolEvent {
	u := acp.NormalizedUpdate{ToolCallID: "c1", Title: title, HasTitle: title != "", ToolKind: kind, Status: "completed", RawInput: json.RawMessage(input)}
	if tool != "" {
		u.Meta = map[string]any{"toolName": tool}
	}
	if output != "" {
		raw, _ := json.Marshal(output)
		u.RawOutput = raw
	}
	return AssimilateToolUpdateWithProfile(l81Profile, u, "", "", "", 0, 0, "", nil)
}

func TestAssimilateGoalSnapshotCodex(t *testing.T) {
	ev := assimilateL81(acp.GoalToolName, "", "think", `{"objective":"把测试修绿","status":"budgetLimited","tokenBudget":50000,"tokensUsed":50000,"timeUsedSeconds":300}`, "")
	if ev.FlowKind != "plan" || ev.ActionLabel != "目标" || ev.CanonicalTool != acp.GoalToolName {
		t.Fatalf("classification: %s/%s/%s", ev.FlowKind, ev.ActionLabel, ev.CanonicalTool)
	}
	if ev.Goal == nil || ev.Goal.Status != acp.GoalStatusBudgetLimited || ev.Goal.TokenBudget != 50000 || ev.Goal.TokensUsed != 50000 {
		t.Fatalf("goal: %+v", ev.Goal)
	}
	if len(ev.PlanSteps) != 0 || len(ev.PlanEntries) != 0 {
		t.Fatalf("a goal is not plan steps: %+v", ev.PlanSteps)
	}
	if ev.Title != "把测试修绿" {
		t.Fatalf("title: %q", ev.Title)
	}
	var payload map[string]any
	_ = json.Unmarshal([]byte(ev.BuildPayloadJSON("c1", "rt", "official", "")), &payload)
	if g, _ := payload["goal"].(map[string]any); g["status"] != "budget_limited" || g["objective"] != "把测试修绿" {
		t.Fatalf("payload goal: %v", payload["goal"])
	}
	if _, has := payload["planSteps"]; has {
		t.Fatalf("payload must not carry planSteps: %v", payload)
	}
}

func TestAssimilateGoalSnapshotClaudeActiveGoal(t *testing.T) {
	ev := assimilateL81(acp.GoalToolName, "", "think", `{"condition":"所有测试通过","iterations":3,"last_reason":"还有 2 个失败"}`, "")
	if ev.Goal == nil || ev.Goal.Status != acp.GoalStatusActive || ev.Goal.Iterations != 3 || ev.Goal.Objective != "所有测试通过" {
		t.Fatalf("goal: %+v", ev.Goal)
	}
	if ev.Detail != "还有 2 个失败" {
		t.Fatalf("detail = last reason, got %q", ev.Detail)
	}
}

func TestAssimilateProposeGoalAskUser(t *testing.T) {
	ev := assimilateL81("ProposeGoal", "ProposeGoal", "think", `{"condition":"发布 0.3","ask_user":true}`, "")
	if ev.FlowKind != "plan" || ev.Goal == nil || ev.Goal.Status != acp.GoalStatusProposed {
		t.Fatalf("propose: %s %+v", ev.FlowKind, ev.Goal)
	}
}

func TestGoalStatusNormalization(t *testing.T) {
	cases := map[string]string{
		"active": "active", "paused": "paused", "blocked": "blocked", "usageLimited": "usage_limited",
		"budgetLimited": "budget_limited", "complete": "complete", "limited": "usage_limited", "Completed": "complete",
		"cleared": "cleared", "proposed": "proposed", "weird": "weird",
	}
	for in, want := range cases {
		if got := acp.NormalizeGoalStatus(in); got != want {
			t.Fatalf("%s → %s, want %s", in, got, want)
		}
	}
}

func TestTaskCreateStillSingleStepButGoalKeysIgnored(t *testing.T) {
	ev := assimilateL81("TaskCreate", "TaskCreate", "think", `{"subject":"写测试","description":"x"}`, "")
	if len(ev.PlanSteps) != 1 || ev.PlanSteps[0].Text != "写测试" {
		t.Fatalf("TaskCreate step: %+v", ev.PlanSteps)
	}
	ev = assimilateL81("TaskUpdate", "TaskUpdate", "think", `{"goal":"不是步骤","objective":"也不是"}`, "")
	if len(ev.PlanSteps) != 0 {
		t.Fatalf("goal / objective keys are not plan steps: %+v", ev.PlanSteps)
	}
}

func TestAssimilateExpectWaitIsWaitRow(t *testing.T) {
	ev := assimilateL81("expect_wait", "expect_wait", "other", `{"reason":"等子代理汇报","minutes":5}`, "")
	if ev.FlowKind != "tool" || ev.ActionLabel != "等待" || ev.CanonicalTool != "vantaloom_wait" || ev.Title != "等子代理汇报" || ev.ShellMeta != nil {
		t.Fatalf("expect_wait: %+v", ev)
	}
}

func TestAssimilateSleepTitleIsDuration(t *testing.T) {
	ev := assimilateL81("sleep", "sleep", "other", `{"duration_ms":43200000}`, "Sleep completed.")
	if ev.ActionLabel != "定时" || ev.CanonicalTool != "vantaloom_wait" || ev.Title != "12h" || ev.ShellMeta != nil {
		t.Fatalf("sleep: %s %s %q", ev.ActionLabel, ev.CanonicalTool, ev.Title)
	}
	ev = assimilateL81("sleep", "sleep", "other", `{"duration_ms":90000}`, "")
	if ev.Title != "1m30s" {
		t.Fatalf("90s: %q", ev.Title)
	}
}

func TestAssimilateScheduleWakeupReasonAndStop(t *testing.T) {
	ev := assimilateL81("ScheduleWakeup", "ScheduleWakeup", "other", `{"delaySeconds":600,"reason":"等 CI 跑完","prompt":"看看 CI"}`, "")
	if ev.ActionLabel != "定时" || ev.Title != "等 CI 跑完" {
		t.Fatalf("schedule: %s %q", ev.ActionLabel, ev.Title)
	}
	ev = assimilateL81("ScheduleWakeup", "ScheduleWakeup", "other", `{"stop":true,"reason":"做完了"}`, "")
	if ev.ActionLabel != "结束循环" {
		t.Fatalf("stop: %s", ev.ActionLabel)
	}
	ev = assimilateL81("CronCreate", "CronCreate", "other", `{"cron":"*/5 * * * *","prompt":"检查部署\n第二行"}`, "")
	if ev.Title != "*/5 * * * * · 检查部署" {
		t.Fatalf("cron title: %q", ev.Title)
	}
	ev = assimilateL81("CronDelete", "CronDelete", "other", `{"id":"job-7"}`, "")
	if ev.ActionLabel != "取消定时" || ev.Title != "job-7" {
		t.Fatalf("cron delete: %s %q", ev.ActionLabel, ev.Title)
	}
}

func TestAssimilateAgyScheduleIsNotACommand(t *testing.T) {
	ev := assimilateL81("schedule", "Run schedule", "other", `{"toolSummary":"10 分钟后看看构建"}`, "")
	if ev.ShellMeta != nil || ev.ActionLabel != "定时" || ev.Title != "10 分钟后看看构建" {
		t.Fatalf("agy schedule: %+v", ev)
	}
}

func TestAssimilateTerminalOpenIsNotACommandCard(t *testing.T) {
	ev := assimilateL81("vantaloom_terminal_open", "vantaloom_terminal_open", "execute", `{"command":"npm run dev","name":"dev server"}`, `{"id":"t1"}`)
	if ev.ShellMeta == nil || ev.ShellMeta.ProcessAction != "open" || ev.ActionLabel != "打开终端" || ev.Title != "dev server" {
		t.Fatalf("terminal open: %+v %+v", ev, ev.ShellMeta)
	}
	if ev.ActionLabel == "运行" {
		t.Fatal("opening a terminal is not running a command")
	}
}

func TestAssimilateTerminalWriteIsProcessInput(t *testing.T) {
	ev := assimilateL81("mcp__vantaloom__vantaloom_terminal_write", "", "execute", `{"terminal_id":"t1","input":"ls","submit":true}`, "")
	if ev.ShellMeta == nil || ev.ShellMeta.ProcessAction != "input" || ev.ShellMeta.Input != "ls<Enter>" || ev.ActionLabel != "发送输入" || ev.Title != "ls" {
		t.Fatalf("terminal write: %+v %+v", ev, ev.ShellMeta)
	}
	for tool, want := range map[string]string{"vantaloom_terminal_read": "output", "vantaloom_terminal_close": "close"} {
		ev = assimilateL81(tool, tool, "execute", `{"terminal_id":"t1"}`, `{"terminal":{"id":"t1","name":"dev server","shell":"pwsh"}}`)
		if ev.ShellMeta == nil || ev.ShellMeta.ProcessAction != want || ev.Title != "dev server" {
			t.Fatalf("%s with terminal metadata: %+v %+v", tool, ev, ev.ShellMeta)
		}
	}
	ev = assimilateL81("vantaloom_terminal_list", "vantaloom_terminal_list", "read", `{}`, "[]")
	if ev.ShellMeta != nil || ev.ActionLabel != "列出终端" || ev.Title != "" {
		t.Fatalf("terminal list: %+v", ev)
	}
}

func TestAssimilateProjectToolsAreVerbRows(t *testing.T) {
	ev := assimilateL81("vantaloom_project_write", "", "edit", `{"path":"RULES.md","content":"x"}`, "committed")
	if ev.FlowKind != "tool" || ev.ActionLabel != "写入工程文件" || ev.Title != "RULES.md" || ev.ShellMeta != nil {
		t.Fatalf("project write: %+v", ev)
	}
	ev = assimilateL81("vantaloom_project_status", "", "read", `{}`, "on latest")
	if ev.FlowKind != "tool" || ev.ActionLabel != "工程状态" || ev.ShellMeta != nil {
		t.Fatalf("project status: %+v", ev)
	}
}

func TestAssimilateDeliverArtifactIsReadRow(t *testing.T) {
	ws := t.TempDir()
	ev := AssimilateToolUpdateWithProfile(l81Profile, acp.NormalizedUpdate{
		ToolCallID: "c", Status: "completed", Meta: map[string]any{"toolName": "vantaloom_deliver_artifact"},
		RawInput: json.RawMessage(`{"path":"report.html"}`),
	}, "", "", "", 0, 0, ws, []string{ws})
	if ev.FlowKind != "read" || ev.ActionLabel != "交付" || ev.Title != "report.html" || len(ev.Files) != 1 {
		t.Fatalf("deliver: %+v", ev)
	}
}

func TestAssimilateNamedToolWithRunTitleIsNotACommand(t *testing.T) {
	ev := assimilateL81("foo_tool", "Run foo_tool", "other", `{"toolSummary":"整理一下"}`, "")
	if ev.ShellMeta != nil || ev.FlowKind != "tool" || ev.ActionLabel != "工具" {
		t.Fatalf("named tool: %+v", ev)
	}
	if strings.Contains(ev.Title, "Run ") || ev.Title != "foo tool: 整理一下" {
		t.Fatalf("title: %q", ev.Title)
	}
	ev = assimilateL81("bar_tool", "Run bar_tool", "other", `{}`, "")
	if ev.ShellMeta != nil || strings.Contains(ev.Title, "Run ") {
		t.Fatalf("bare named tool: %+v", ev)
	}
}

func TestAssimilateVerbToolRowTitle(t *testing.T) {
	ev := assimilateL81("EnterWorktree", "EnterWorktree", "other", `{"name":"feature-x"}`, "")
	if ev.ActionLabel != "工作树" || ev.Title != "feature-x" || ev.ShellMeta != nil {
		t.Fatalf("worktree: %+v", ev)
	}
}

func TestAssimilateMonitorIsWatchCard(t *testing.T) {
	ev := assimilateL81("Monitor", "Monitor", "execute", `{"command":"tail -f app.log","description":"盯日志"}`, "")
	if ev.ShellMeta == nil || ev.ActionLabel != "监视" || ev.ShellMeta.Command != "tail -f app.log" || ev.Title != "盯日志" {
		t.Fatalf("monitor: %+v", ev)
	}
	ev = assimilateL81("Monitor", "Monitor", "execute", `{"ws":{"url":"ws://localhost:9000/events"},"description":"看事件"}`, "")
	if ev.ShellMeta == nil || ev.ShellMeta.Command != "ws://localhost:9000/events" {
		t.Fatalf("monitor ws: %+v", ev.ShellMeta)
	}
}

func TestCodexWriteStdinIsProcessInput(t *testing.T) {
	ev := assimilateL81("write_stdin", "write_stdin", "execute", `{"shell_id":"p-1","input":"y\n","command":"npm init"}`, "")
	if ev.ShellMeta == nil || ev.ShellMeta.ProcessAction != "input" || ev.ShellMeta.Input != "y\n" || ev.ShellMeta.Command != "npm init" || ev.Title != "npm init" {
		t.Fatalf("write_stdin: %+v %+v", ev, ev.ShellMeta)
	}
}

func TestActionArgKill(t *testing.T) {
	ev := assimilateL81("manage_task", "Run manage_task", "other", `{"action":"kill","task_id":"conv/task-3","toolSummary":"停掉开发服务器"}`, `Task "conv/task-3" cancelled.`)
	if ev.ShellMeta == nil || ev.ShellMeta.ProcessAction != "kill" || ev.ShellMeta.ShellID != "conv/task-3" || ev.ActionLabel != "杀掉进程" {
		t.Fatalf("kill: %+v %+v", ev, ev.ShellMeta)
	}
	if ev.ShellMeta.Command != "" || ev.Title != "停掉开发服务器" {
		t.Fatalf("kill is not a command card: %+v", ev.ShellMeta)
	}
}

func TestActionArgStatus(t *testing.T) {
	ev := assimilateL81("manage_task", "Run manage_task", "other", `{"Action":"status","TaskId":"conv-uuid/task-1"}`, "running")
	if ev.ShellMeta == nil || ev.ShellMeta.ProcessAction != "output" || ev.ActionLabel != "查看输出" || ev.ShellMeta.ShellID != "conv-uuid/task-1" || ev.Title != "task-1" {
		t.Fatalf("status: %+v %+v", ev, ev.ShellMeta)
	}
}

func TestActionArgList(t *testing.T) {
	ev := assimilateL81("manage_task", "Run manage_task", "other", `{"action":"list"}`, "[]")
	if ev.ShellMeta != nil || ev.ActionLabel != "列出进程" || ev.FlowKind != "tool" || ev.Title != "" {
		t.Fatalf("list: %+v", ev)
	}
	ev = assimilateL81("manage_subagents", "Run manage_subagents", "other", `{"Action":"kill"}`, "")
	if ev.FlowKind != "subagent" || len(ev.Subagents) != 1 || ev.Subagents[0].Action != "stop" {
		t.Fatalf("manage_subagents kill: %+v", ev.Subagents)
	}
	ev = assimilateL81("manage_subagents", "Run manage_subagents", "other", `{"Action":"list"}`, "")
	if ev.Subagents[0].Action != "list" {
		t.Fatalf("manage_subagents list: %+v", ev.Subagents)
	}
	ev = assimilateL81("swarm", "Run swarm", "other", `{"Prompt":"并行跑三个调研"}`, "")
	if ev.Subagents[0].Action != "orchestrate" {
		t.Fatalf("swarm: %+v", ev.Subagents)
	}
}
