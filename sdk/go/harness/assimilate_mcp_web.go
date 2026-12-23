package harness

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"vantaloom.dev/sdk/go/acp"
)

// UnwrapVendorToolName strips Vantaloom MCP server mount prefixes and generic function-call envelopes to expose the core tool identifier.
func UnwrapVendorToolName(raw string) string {
	return UnwrapToolNameWithProfile(nil, raw)
}

// UnwrapToolNameWithProfile strips adapter-declared MCP mount prefixes first, followed by Vantaloom's standard MCP
// mount envelopes (`mcp__vantaloom__`, `mcp_vantaloom_`, `functions.`, etc.).
func UnwrapToolNameWithProfile(profile *ToolAssimilationProfile, raw string) string {
	s := strings.TrimSpace(raw)
	if profile != nil {
		for _, pfx := range profile.mcpMountPrefixes {
			if strings.HasPrefix(s, pfx) {
				s = strings.TrimPrefix(s, pfx)
			}
		}
	}
	for _, pfx := range []string{
		"mcp__vantaloom-harness__",
		"mcp__vantaloom_harness__",
		"mcp__vantaloom__",
		"mcp_vantaloom-harness_",
		"mcp_vantaloom_harness_",
		"mcp_vantaloom_",
		"multi_tool_use.",
		"functions.",
		"call:",
	} {
		if strings.HasPrefix(s, pfx) {
			s = strings.TrimPrefix(s, pfx)
		}
	}
	if strings.HasPrefix(s, "mcp__") {
		if rest := s[5:]; strings.Contains(rest, "__") {
			parts := strings.SplitN(rest, "__", 2)
			if strings.HasPrefix(parts[1], "vantaloom_") || parts[1] == "update_plan" {
				return parts[1]
			}
		}
	}
	if strings.HasPrefix(s, "mcp_") {
		if idx := strings.Index(s, "vantaloom_"); idx > 4 {
			return s[idx:]
		}
		if strings.HasSuffix(s, "_update_plan") {
			return "update_plan"
		}
	}
	return s
}

// Cross-agent Vantaloom tools (of the agent-capabilities, conversations and web-search repositories) that get dedicated
// rows.
const (
	updateMemoryToolName     = "vantaloom_update_memory"
	installMCPServerToolName = "vantaloom_install_mcp_server"
	addFolderToolName        = "vantaloom_add_folder"
	findPluginsToolName      = "vantaloom_find_plugins"
	installPluginToolName    = "vantaloom_install_plugin"
	debugPluginToolName      = "vantaloom_debug_plugin"
	webSearchToolName        = "vantaloom_web_search"
	webReadToolName          = "vantaloom_web_read"
	deliverArtifactToolName  = "vantaloom_deliver_artifact"
)

// MCPToolParts splits an MCP tool name into server and tool: `mcp__<server>__<tool>`, `mcp_<server>_<tool>`,
// or `<server>__<tool>` (servers installed through Vantaloom, once UnwrapToolNameWithProfile has stripped the mount prefix).
func MCPToolParts(clean string) (server, tool string, ok bool) {
	s := strings.TrimSpace(clean)
	if rest, found := strings.CutPrefix(s, "mcp__"); found {
		server, tool, ok = strings.Cut(rest, "__")
		return server, tool, ok && server != "" && tool != ""
	}
	if rest, found := strings.CutPrefix(s, "mcp_"); found {
		server, tool, ok = strings.Cut(rest, "_")
		return server, tool, ok && server != "" && tool != ""
	}
	server, tool, ok = strings.Cut(s, "__")
	if !ok || tool == "" || !isMCPServerName(server) {
		return "", "", false
	}
	return server, tool, true
}

// isMCPServerName: the names builtin.agent-mcp accepts (lowercase letters, digits and -, 1–32 characters).
func isMCPServerName(s string) bool {
	if s == "" || len(s) > 32 {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '-' {
			return false
		}
	}
	return true
}

// ClassifyVendorTool maps Vantaloom's canonical tools and generic ACP kind / title hints into `(flowKind, actionLabel, acpKind, canonicalTool)`.
// External agent native tools are declared by their own adapter plugins and resolved via `ClassifyToolWithProfile` (B2).
func ClassifyVendorTool(rawToolName, acpKindHint, titleHint string) (flowKind, actionLabel, acpKind, canonicalTool string) {
	fk, al, ak, ct, _ := ClassifyToolWithProfile(nil, rawToolName, acpKindHint, titleHint)
	return fk, al, ak, ct
}

// ClassifyToolWithProfile consults the session adapter's declarative `ToolAssimilationProfile` first, then falls back
// to Vantaloom's canonical tool names, MCP `<server>__<tool>` calls, and generic ACP protocol `ToolKind` / title heuristics.
func ClassifyToolWithProfile(
	profile *ToolAssimilationProfile,
	rawToolName, acpKindHint, titleHint string,
) (flowKind, actionLabel, acpKind, canonicalTool string, trait ToolTrait) {
	clean := UnwrapToolNameWithProfile(profile, rawToolName)
	lower := strings.ToLower(clean)
	titleLower := strings.ToLower(strings.TrimSpace(titleHint))

	// 1. Adapter-declared native tool assimilation table (B2).
	if rule, ok := profile.Lookup(lower); ok {
		ct := strings.TrimSpace(rule.CanonicalTool)
		if ct == "" {
			ct = clean
		}
		al := rule.ActionLabel
		if rule.FlowKind == "tool" {
			if action := processActionOf(strings.ToLower(ct)); action != "" && al == "" {
				al = processActionLabel(action)
			}
		}
		return rule.FlowKind, al, rule.ACPKind, ct, rule.Trait
	}

	// 2. Vantaloom browser plugin tools (`vantaloom_browser_*`).
	if isBrowserToolName(lower) {
		return "browser", "浏览", "fetch", lower, ToolTraitNone
	}

	// 3. Vantaloom canonical tools and standard ACP capability verbs.
	switch lower {
	case "vantaloom_plan", "update_plan":
		return "plan", "计划", "think", "vantaloom_plan", ToolTraitNone
	case acp.GoalToolName:
		return "plan", "目标", "think", acp.GoalToolName, ToolTraitNone

	case "ask_user":
		return "plan-question", "提问", "think", clean, ToolTraitNone

	case updateMemoryToolName:
		return "memory", "记忆", "edit", updateMemoryToolName, ToolTraitNone
	case installMCPServerToolName:
		return "tool", "安装 MCP 服务", "other", installMCPServerToolName, ToolTraitNone
	case addFolderToolName:
		return "tool", "添加文件夹", "other", lower, ToolTraitNone
	case findPluginsToolName:
		return "tool", "查找插件", "other", lower, ToolTraitNone
	case installPluginToolName:
		return "tool", "安装插件", "other", lower, ToolTraitNone
	case debugPluginToolName:
		return "tool", "调试插件", "other", lower, ToolTraitNone

	case "spawn_subagent", "send_message", "finish_subagent", "stop_subagent":
		return "subagent", "子代理", "think", clean, ToolTraitNone

	case "vantaloom_whoami", "vantaloom_session_list", "vantaloom_session_send", "vantaloom_session_events",
		"vantaloom_session_fork", "vantaloom_session_create", "vantaloom_session_rename", "vantaloom_session_archive":
		return "agent", "同伴", "other", lower, ToolTraitNone
	case "vantaloom_wait":
		return "tool", "等待", "other", lower, ToolTraitNone

	case "vantaloom_skill":
		return "skill", "技能", "read", "vantaloom_skill", ToolTraitNone
	case "vantaloom_memory":
		return "memory", "记忆", "read", "vantaloom_memory", ToolTraitNone

	case "vantaloom_browser":
		return "browser", "浏览", "fetch", "vantaloom_browser", ToolTraitNone

	case webSearchToolName:
		return "search", "搜索", "search", webSearchToolName, ToolTraitWebSearch
	case webReadToolName:
		return "read", "读取", "read", webReadToolName, ToolTraitNone

	case "vantaloom_explore":
		return "read", "探索", "read", "vantaloom_glob", ToolTraitNone

	case "vantaloom_read_file", "fs_read", "read_text_file":
		return "read", "读取", "read", "vantaloom_read_file", ToolTraitNone

	case "vantaloom_glob":
		return "search", "搜索", "search", "vantaloom_glob", ToolTraitNone
	case "vantaloom_grep":
		return "search", "搜索", "search", "vantaloom_grep", ToolTraitNone

	case "vantaloom_write_file", "fs_write", "write_text_file":
		return "change", "编辑", "edit", "vantaloom_write_file", ToolTraitNone
	case "vantaloom_edit_file":
		return "change", "编辑", "edit", "vantaloom_edit_file", ToolTraitNone

	case "vantaloom_exec", "vantaloom_process_output", "vantaloom_process_input", "vantaloom_process_kill":
		if action := processActionOf(lower); action != "" {
			return "tool", processActionLabel(action), "execute", lower, ToolTraitNone
		}
		return "tool", "运行", "execute", "vantaloom_exec", ToolTraitNone

	case "expect_wait":
		// A sub-agent announcing it will wait (session tool): the same row as vantaloom_wait.
		return "tool", "等待", "other", "vantaloom_wait", ToolTraitNone

	// Conversation terminals (plugin-terminal, L62–L64): process actions on a terminal tab, never a command card.
	case "vantaloom_terminal_open":
		return "tool", "打开终端", "execute", lower, ToolTraitNone
	case "vantaloom_terminal_list":
		return "tool", "列出终端", "read", lower, ToolTraitNone
	case "vantaloom_terminal_read":
		return "tool", processActionLabel(processActionOutput), "read", lower, ToolTraitNone
	case "vantaloom_terminal_write":
		return "tool", processActionLabel(processActionInput), "execute", lower, ToolTraitNone
	case "vantaloom_terminal_close":
		return "tool", "关闭终端", "execute", lower, ToolTraitNone

	// The project's shared folder (builtin.projects, L58): paths are relative to that folder, which this layer does not
	// know, so they are verb rows (title = the path), not file rows that would open a wrong path.
	case "vantaloom_project_status":
		return "tool", "工程状态", "read", lower, ToolTraitNone
	case "vantaloom_project_pull":
		return "tool", "拉取工程", "execute", lower, ToolTraitNone
	case "vantaloom_project_write":
		return "tool", "写入工程文件", "edit", lower, ToolTraitNone
	case "vantaloom_project_edit":
		return "tool", "编辑工程文件", "edit", lower, ToolTraitNone
	case "vantaloom_project_delete":
		return "tool", "删除工程文件", "delete", lower, ToolTraitNone

	// A delivered artifact (builtin.artifacts, L68): the file it snapshots; the artifact card row is the flow's own.
	case deliverArtifactToolName:
		return "read", "交付", "read", lower, ToolTraitNone

	// Task mode (builtin.task-mode, L82): lightweight two-part plan and should verification table.
	case "vantaloom_task_mode":
		return "tool", "任务模式", "think", lower, ToolTraitNone
	case "vantaloom_task_plan":
		return "tool", "记录计划", "think", lower, ToolTraitNone
	case "vantaloom_task_should":
		return "tool", "验证目标", "think", lower, ToolTraitNone
	}

	// 4. MCP tools (`<server>__<tool>` / `mcp__<server>__<tool>` / `mcp_<server>_<tool>`).
	if _, _, ok := MCPToolParts(clean); ok {
		return "tool", "调用", "other", clean, ToolTraitNone
	}

	// 5. Generic ACP `ToolKind` hint + title prefix heuristics when an external agent omitted a known toolName.
	switch strings.ToLower(strings.TrimSpace(acpKindHint)) {
	case "read":
		if strings.HasPrefix(titleLower, "ls ") || strings.HasPrefix(titleLower, "list ") || strings.HasPrefix(titleLower, "explore ") {
			return "read", "探索", "read", "vantaloom_glob", ToolTraitNone
		}
		return "read", "读取", "read", "vantaloom_read_file", ToolTraitNone
	case "search":
		if strings.HasPrefix(titleLower, "glob ") {
			return "search", "搜索", "search", "vantaloom_glob", ToolTraitNone
		}
		return "search", "搜索", "search", "vantaloom_grep", ToolTraitNone
	case "edit", "delete", "move":
		if strings.HasPrefix(titleLower, "write ") || strings.HasPrefix(titleLower, "create ") {
			return "change", "编辑", "edit", "vantaloom_write_file", ToolTraitNone
		}
		return "change", "编辑", "edit", "vantaloom_edit_file", ToolTraitNone
	case "think":
		if clean == "" {
			return "thought", "思考", "think", "think", ToolTraitNone
		}
	case "execute":
		if clean != "" {
			return "tool", "工具", "other", clean, ToolTraitNone
		}
		return "tool", "运行", "execute", "vantaloom_exec", ToolTraitNone
	}

	// 6. Title-based fallback for opaque ACP updates.
	switch {
	case strings.HasPrefix(titleLower, "read ") || strings.HasPrefix(titleLower, "reading "):
		return "read", "读取", "read", "vantaloom_read_file", ToolTraitNone
	case strings.HasPrefix(titleLower, "edit ") || strings.HasPrefix(titleLower, "write ") || strings.HasPrefix(titleLower, "patch "):
		return "change", "编辑", "edit", "vantaloom_edit_file", ToolTraitNone
	case strings.HasPrefix(titleLower, "grep ") || strings.HasPrefix(titleLower, "glob ") || strings.HasPrefix(titleLower, "search "):
		return "search", "搜索", "search", "vantaloom_grep", ToolTraitNone
	case clean == "" && (strings.HasPrefix(titleLower, "bash") || strings.HasPrefix(titleLower, "run ") || strings.HasPrefix(titleLower, "command")):
		// Only a call with no tool name at all is guessed a command from its title: Antigravity titles every tool
		// "Run <tool>" (manage_task, schedule…), and those are not command lines (L81).
		return "tool", "运行", "execute", "vantaloom_exec", ToolTraitNone
	}

	if clean != "" {
		return "tool", "工具", "other", clean, ToolTraitNone
	}
	return "tool", "运行", "execute", "vantaloom_exec", ToolTraitNone
}

// RenderSafeHandoffPreamble compiles prior `HandoffRound[]` history into a clean, deterministic,
// vendor-compliant `<conversation_handoff>` context block when switching modes (`Official <-> Custom`)
// or relaying into strict official-subscription CLIs where forging internal signed session files is prohibited.
func RenderSafeHandoffPreamble(rounds []HandoffRound, maxBytes int) string {
	if len(rounds) == 0 {
		return ""
	}
	if maxBytes <= 0 {
		maxBytes = 24 * 1024
	}

	// Render newest rounds first into a budget, then reverse so recent turns are never truncated!
	var renderedRounds []string
	used := 0
	for idx := len(rounds) - 1; idx >= 0; idx-- {
		r := rounds[idx]
		var rb strings.Builder
		header := fmt.Sprintf("### Turn %d", idx+1)
		if r.SourceRuntime != "" {
			if r.SourceTrack != "" {
				header += fmt.Sprintf(" (executed via %s · %s)", r.SourceRuntime, r.SourceTrack)
			} else {
				header += fmt.Sprintf(" (executed via %s)", r.SourceRuntime)
			}
		}
		rb.WriteString(header + "\n")
		for _, it := range r.Items {
			switch it.Kind {
			case "user":
				if strings.TrimSpace(it.Text) != "" {
					rb.WriteString("- User: " + truncateRunes(strings.TrimSpace(it.Text), 1200) + "\n")
				}
			case "tool":
				status := "ok"
				if it.IsError {
					status = "error"
				}
				argsSummary := truncateRunes(strings.TrimSpace(it.ArgsJSON), 260)
				outSummary := truncateRunes(strings.TrimSpace(it.OutputText), 420)
				if outSummary != "" {
					fmt.Fprintf(&rb, "- Action `%s` (%s) args=%s -> %s\n",
						UnwrapVendorToolName(it.ToolName), status, argsSummary, strings.ReplaceAll(outSummary, "\n", " ⏎ "))
				} else {
					fmt.Fprintf(&rb, "- Action `%s` (%s) args=%s\n",
						UnwrapVendorToolName(it.ToolName), status, argsSummary)
				}
			case "assistant":
				if strings.TrimSpace(it.Text) != "" {
					rb.WriteString("- Assistant: " + truncateRunes(strings.TrimSpace(it.Text), 1600) + "\n")
				}
			}
		}
		chunk := rb.String()
		if used+len(chunk) > maxBytes && len(renderedRounds) > 0 {
			break
		}
		renderedRounds = append(renderedRounds, chunk)
		used += len(chunk)
	}

	var out strings.Builder
	out.WriteString("<conversation_handoff>\n")
	out.WriteString("Prior turns in this Vantaloom conversation (already executed on the current workspace — continue seamlessly without repeating completed work):\n\n")
	if len(renderedRounds) < len(rounds) {
		fmt.Fprintf(&out, "[... %d earlier turn(s) omitted for brevity ...]\n\n", len(rounds)-len(renderedRounds))
	}
	for i := len(renderedRounds) - 1; i >= 0; i-- {
		out.WriteString(renderedRounds[i])
		out.WriteByte('\n')
	}
	out.WriteString("</conversation_handoff>")
	return out.String()
}

func stripLeadingVerb(s string, verbs ...string) string {
	trimmed := strings.TrimSpace(s)
	lower := strings.ToLower(trimmed)
	for _, v := range verbs {
		for _, sep := range []string{": ", " "} {
			pfx := strings.ToLower(v) + sep
			if strings.HasPrefix(lower, pfx) {
				return strings.TrimSpace(trimmed[len(pfx):])
			}
		}
	}
	return trimmed
}

func cleanToolTitle(toolName string) string {
	return cleanToolTitleWithProfile(nil, toolName)
}

func cleanToolTitleWithProfile(profile *ToolAssimilationProfile, toolName string) string {
	clean := strings.TrimPrefix(UnwrapToolNameWithProfile(profile, toolName), "vantaloom_")
	return strings.ReplaceAll(clean, "_", " ")
}

func cleanDisplayTitle(rawTitle, fallbackTool, defaultLabel string) string {
	return cleanDisplayTitleWithProfile(nil, rawTitle, fallbackTool, defaultLabel)
}

func cleanDisplayTitleWithProfile(profile *ToolAssimilationProfile, rawTitle, fallbackTool, defaultLabel string) string {
	t := strings.TrimSpace(rawTitle)
	if t != "" && !strings.HasPrefix(t, "{") && !strings.HasPrefix(t, "toolu_") && !strings.HasPrefix(t, "call_") && !strings.HasPrefix(t, "tc_") {
		return UnwrapToolNameWithProfile(profile, t)
	}
	if strings.TrimSpace(fallbackTool) != "" {
		return cleanToolTitleWithProfile(profile, fallbackTool)
	}
	return defaultLabel
}

func marshalCanonicalArgs(m map[string]any) string {
	if len(m) == 0 {
		return "{}"
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func rawOrEmptyObject(raw []byte) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "{}"
	}
	return string(trimmed)
}

func truncateRunes(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes]) + "…"
}

func anyToInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), true
		}
	}
	return 0, false
}

func nonEmptyStrings(vals ...string) []string {
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
