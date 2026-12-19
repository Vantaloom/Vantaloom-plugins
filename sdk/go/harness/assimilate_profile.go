package harness

import (
	"slices"
	"strings"
)

// ToolTrait identifies a shared, vendor-neutral SDK parser or projection rule referenced by an adapter's
// declarative tool assimilation table (B2).
type ToolTrait uint8

const (
	ToolTraitNone ToolTrait = iota
	// ToolTraitMCPResource formats a read row title as `<server> · <uri>` for MCP resource tools.
	ToolTraitMCPResource
	// ToolTraitCatalogSearch suppresses workspace file-hit scraping and turns `select:a,b` into `加载工具`.
	ToolTraitCatalogSearch
	// ToolTraitWebSearch suppresses workspace file-hit scraping on web search result snippets.
	ToolTraitWebSearch
	// ToolTraitFreeformPatch invokes the shared `*** Begin Patch` multi-file patch parser.
	ToolTraitFreeformPatch
	// ToolTraitActionArg: one tool name, several actions picked by its `action` / `Action` argument (L81): a process
	// tool becomes read output / kill / list, a sub-agent tool stop / list (assimilate_action_arg.go).
	ToolTraitActionArg
)

// SubagentDispatchMode describes whether and how an external agent's native tool spawns an in-process sub-agent
// whose stream should be mirrored into a read-only child conversation (B2).
type SubagentDispatchMode uint8

const (
	SubagentDispatchNone SubagentDispatchMode = iota
	// SubagentDispatchCallBound ends the mirror when the tool call returns (or at parent turn end if backgrounded).
	SubagentDispatchCallBound
	// SubagentDispatchDetached returns immediately while the sub-agent continues asynchronously; also uses the prompt's
	// first line as row title when no explicit description field is present.
	SubagentDispatchDetached
)

// ToolAssimilationRule is the SDK representation of one declarative native-tool mapping rule from an ACP adapter.
type ToolAssimilationRule struct {
	NativeNames      []string
	FlowKind         string
	ActionLabel      string
	ACPKind          string
	CanonicalTool    string
	Trait            ToolTrait
	SubagentDispatch SubagentDispatchMode
}

// ToolAssimilationProfile is an immutable, O(1) compiled lookup table constructed from an ACP adapter's
// `AgentRuntimeDescriptor` (`mcp_mount_prefixes` + `tool_assimilation_rules`). A nil profile is valid and
// recognizes Vantaloom's canonical tools plus generic ACP protocol heuristics.
type ToolAssimilationProfile struct {
	mcpMountPrefixes []string
	byLowerName      map[string]ToolAssimilationRule
}

// NewToolAssimilationProfile compiles an adapter's MCP mount prefixes and native tool rules into an O(1) profile.
func NewToolAssimilationProfile(mcpMountPrefixes []string, rules []ToolAssimilationRule) *ToolAssimilationProfile {
	var prefixes []string
	seenPfx := make(map[string]struct{}, len(mcpMountPrefixes))
	for _, raw := range mcpMountPrefixes {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		if _, dup := seenPfx[p]; dup {
			continue
		}
		seenPfx[p] = struct{}{}
		prefixes = append(prefixes, p)
	}
	// Longest prefixes first so specific mounts (e.g. `mcp__vantaloom-harness__`) strip before shorter ones.
	slices.SortFunc(prefixes, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})

	byName := make(map[string]ToolAssimilationRule)
	for _, r := range rules {
		for _, rawName := range r.NativeNames {
			lower := strings.ToLower(strings.TrimSpace(rawName))
			if lower == "" {
				continue
			}
			byName[lower] = r
		}
	}

	return &ToolAssimilationProfile{
		mcpMountPrefixes: prefixes,
		byLowerName:      byName,
	}
}

// Lookup finds the adapter-declared assimilation rule for an unwrapped tool name (case-insensitive).
func (p *ToolAssimilationProfile) Lookup(unwrappedToolName string) (ToolAssimilationRule, bool) {
	if p == nil || len(p.byLowerName) == 0 {
		return ToolAssimilationRule{}, false
	}
	r, ok := p.byLowerName[strings.ToLower(strings.TrimSpace(unwrappedToolName))]
	return r, ok
}

// SubagentDispatchModeOf returns the sub-agent mirror lifecycle declared for `rawToolName`.
func (p *ToolAssimilationProfile) SubagentDispatchModeOf(rawToolName string) SubagentDispatchMode {
	if p == nil {
		return SubagentDispatchNone
	}
	clean := UnwrapToolNameWithProfile(p, rawToolName)
	if r, ok := p.Lookup(clean); ok {
		return r.SubagentDispatch
	}
	return SubagentDispatchNone
}

// IsSubagentDispatch reports whether `rawToolName` dispatches an external sub-agent that should be mirrored.
func (p *ToolAssimilationProfile) IsSubagentDispatch(rawToolName string) bool {
	return p.SubagentDispatchModeOf(rawToolName) != SubagentDispatchNone
}

// IsDetachedSubagentDispatch reports whether `rawToolName` dispatches an asynchronous/detached external sub-agent.
func (p *ToolAssimilationProfile) IsDetachedSubagentDispatch(rawToolName string) bool {
	return p.SubagentDispatchModeOf(rawToolName) == SubagentDispatchDetached
}

// IsHostMountedTool reports whether rawToolName is one of Vantaloom's own tools reached through the agent's MCP mount
// (an adapter-declared prefix such as `mcp__vantaloom__` / `mcp_vantaloom_`): harness runs it, and gates it with the
// turn's permission mode, so the agent's own permission request for it needs no second review (L75).
func (p *ToolAssimilationProfile) IsHostMountedTool(rawToolName string) bool {
	if p == nil {
		return false
	}
	s := strings.TrimSpace(rawToolName)
	for _, pfx := range p.mcpMountPrefixes {
		// Only the Vantaloom mounts: some adapters also list generic call envelopes (Codex: "functions.") as prefixes.
		if !strings.Contains(pfx, "vantaloom") {
			continue
		}
		if strings.HasPrefix(s, pfx) && len(s) > len(pfx) {
			return true
		}
	}
	return false
}
