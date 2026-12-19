package harness

import "strings"

// Antigravity (agy 1.5.x) sends its ACP tool calls without a tool name (no `_meta.toolName`): an MCP tool call is
// titled "Run mcp_<server>_<tool>" (its permission request carries the same title) and its arguments carry agy's own
// `toolAction` / `toolSummary`. Without the name such a call was taken for a command — 「运行 <toolSummary>」 with the
// tool name as its command line. The name in the title is the call's identity, like `_meta.toolName` elsewhere
// (agy-fixes-should.md §1).

// ToolNameFromTitle returns the MCP tool a call's title names ("Run mcp_vantaloom_vantaloom_whoami", or the bare
// "mcp_…"), or "" when the title names none (a real command line such as "Run npm test" included).
func ToolNameFromTitle(title string) string {
	t := strings.TrimSpace(title)
	if rest, ok := strings.CutPrefix(t, "Run "); ok {
		t = strings.TrimSpace(rest)
	}
	if len(t) <= len("mcp_") || !strings.HasPrefix(t, "mcp_") || strings.ContainsAny(t, " \t\r\n\"'") {
		return ""
	}
	return t
}
