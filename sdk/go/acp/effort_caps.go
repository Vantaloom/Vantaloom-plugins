package acp

import "strings"

const (
	// AgentMetaEffortConfigID names the session/set_config_option configId (e.g. "effort") accepted by an agent bridge
	// whose session/new configOptions only list "model" (L92).
	AgentMetaEffortConfigID = "vantaloom/effortConfigId"
	// AgentMetaMidTurnEffort declares that the agent can switch thinking effort mid-turn right when `_vantaloom/inbox/take`
	// hands over a user interjection (L92).
	AgentMetaMidTurnEffort = "vantaloom/midTurnEffort"
	// AgentMetaLiveEffortSubset lists the only normalized effort levels an agent session can apply in-process without
	// respawning the session (e.g. `--no-session-persistence` mode where `--resume` is unavailable on disk).
	AgentMetaLiveEffortSubset = "vantaloom/liveEffortSubset"
)

// WithLiveEffortSubset records the subset of effort levels that can be applied in-process without session respawn.
func WithLiveEffortSubset(meta map[string]any, levels []string) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	meta[AgentMetaLiveEffortSubset] = levels
	return meta
}

// AgentLiveEffortSubset returns (levels, true) when the agent declared that only a subset of effort levels can be
// switched in-process and any other level requires a between-turn session respawn.
func AgentLiveEffortSubset(c *AgentCapabilities) ([]string, bool) {
	if c == nil || c.Meta == nil {
		return nil, false
	}
	raw, ok := c.Meta[AgentMetaLiveEffortSubset]
	if !ok {
		return nil, false
	}
	switch v := raw.(type) {
	case []string:
		return v, true
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out, true
	default:
		return nil, false
	}
}

// WithEffortCapabilities attaches L92 effort-switch declarations onto an initialize `_meta` map.
func WithEffortCapabilities(meta map[string]any, configID string, midTurn bool) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	if id := strings.TrimSpace(configID); id != "" {
		meta[AgentMetaEffortConfigID] = id
	}
	if midTurn {
		meta[AgentMetaMidTurnEffort] = true
	}
	return meta
}

// AgentEffortConfigID returns the effort config option id advertised in AgentCapabilities.Meta, or "".
func AgentEffortConfigID(c *AgentCapabilities) string {
	if c == nil || c.Meta == nil {
		return ""
	}
	v, _ := c.Meta[AgentMetaEffortConfigID].(string)
	return strings.TrimSpace(v)
}

// AgentSupportsMidTurnEffort reports whether the agent advertised mid-turn effort switching on user interjection delivery.
func AgentSupportsMidTurnEffort(c *AgentCapabilities) bool {
	if c == nil || c.Meta == nil {
		return false
	}
	v, _ := c.Meta[AgentMetaMidTurnEffort].(bool)
	return v
}
