package acp

// MetaReloadTools on a `session/prompt`'s `_meta` (value true) tells an agent that can do it in place to re-list the
// tools of its MCP servers before running the turn: the host's Vantaloom MCP mount carries the MCP servers the user
// installed, and that set changed since the agent loaded it. The host sends it only at the start of a user turn, and
// only to agents whose launch plan says `reload_tools_in_place` (others are restarted instead).
const MetaReloadTools = "vantaloom/reloadTools"

// PromptReloadsTools reports whether a `session/prompt` asks for MetaReloadTools.
func PromptReloadsTools(meta map[string]any) bool {
	if meta == nil {
		return false
	}
	v, _ := meta[MetaReloadTools].(bool)
	return v
}
