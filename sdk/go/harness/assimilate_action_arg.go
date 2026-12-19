package harness

import "strings"

// Tools with one name and several actions (ToolTraitActionArg, L81): Antigravity's manage_task (list / status / kill
// the background commands run_command started) and manage_subagents (list / kill / kill_all). An adapter's rule says
// which row family the tool belongs to (process actions or sub-agents); the `action` argument picks the action.

const (
	actionArgKill   = "kill"
	actionArgOutput = "output"
	actionArgList   = "list"
)

// actionArgOf is the action a multi-action call asks for ("" = an action this layer does not know).
func actionArgOf(in map[string]any) string {
	switch strings.ToLower(strings.TrimSpace(firstMapString(in, "action", "operation"))) {
	case "kill", "kill_all", "killall", "stop", "cancel", "terminate", "abort":
		return actionArgKill
	case "status", "output", "read", "get", "logs", "log", "check", "view":
		return actionArgOutput
	case "list", "ls":
		return actionArgList
	}
	return ""
}

// applyActionArg turns a multi-action process tool into the process action its argument asks for: read output and
// kill are the process tools' own rows; list is a verb row; an action this layer does not know is a plain tool row
// under the agent's own name (never guessed).
func applyActionArg(flowKind, actionLabel, canonicalTool, rawTool string, in map[string]any) (string, string, string) {
	if flowKind != "tool" {
		return flowKind, actionLabel, canonicalTool
	}
	switch actionArgOf(in) {
	case actionArgKill:
		return "tool", processActionLabel(processActionKill), "vantaloom_process_kill"
	case actionArgOutput:
		return "tool", processActionLabel(processActionOutput), "vantaloom_process_output"
	case actionArgList:
		return "tool", "列出进程", rawTool
	}
	return "tool", "工具", rawTool
}

// subagentActionArg is what a multi-action sub-agent call does ("stop" | "list" | "manage").
func subagentActionArg(in map[string]any) string {
	switch actionArgOf(in) {
	case actionArgKill:
		return "stop"
	case actionArgList:
		return "list"
	}
	return "manage"
}
