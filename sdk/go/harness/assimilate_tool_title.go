package harness

import "strings"

// subagentOrchestrateLabel: the verb an adapter rule gives a sub-agent tool that runs a saved workflow or several
// agents at once (Claude Code Workflow, Antigravity swarm / run_workflow) — not one dispatch, and not guessed as one.
const subagentOrchestrateLabel = "编排"

// genericToolTitle names a tool row that is not a command (L81). A tool the adapter gave its own verb (工作树, 通知,
// 审查结果…) is titled by what its input names; any other by its focus or summary after the tool's name, else the
// agent's title — never Antigravity's bare "Run <tool>", which says nothing the tool name does not.
func genericToolTitle(profile *ToolAssimilationProfile, actionLabel, canonicalTool, rawTool, title string, in map[string]any) string {
	if actionLabel != "" && actionLabel != "工具" && actionLabel != "运行" {
		if strings.HasPrefix(actionLabel, "列出") {
			s := firstMapString(in, "toolSummary", "description", "reason", "message", "name", "path", "server")
			return truncateRunes(strings.TrimSpace(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0]), 80)
		}
		s := firstMapString(in, "description", "reason", "message", "name", "path", "toolSummary", "action", "server", "prompt")
		return truncateRunes(strings.TrimSpace(strings.SplitN(strings.TrimSpace(s), "\n", 2)[0]), 80)
	}
	toolTitle := cleanToolTitleWithProfile(profile, canonicalTool)
	if focus := firstMapString(in, "focus", "title", "summary", "prompt", "toolSummary", "description"); strings.TrimSpace(focus) != "" {
		return toolTitle + ": " + truncateRunes(strings.TrimSpace(focus), 80)
	}
	t := strings.TrimSpace(title)
	if rest, ok := strings.CutPrefix(t, "Run "); ok && strings.EqualFold(strings.TrimSpace(rest), UnwrapToolNameWithProfile(profile, rawTool)) {
		t = ""
	}
	return cleanDisplayTitleWithProfile(profile, t, toolTitle, "调用工具")
}
