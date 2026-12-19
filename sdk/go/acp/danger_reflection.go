package acp

// L75 danger reflection (Client -> Agent, Vantaloom extension).
//
// A tool call the agent issued was stopped by Vantaloom's auto mode and waits, not yet executed. The host asks the
// agent to re-think it on its OWN context: the same prefix (system prompt, tools, history up to the pending step),
// the same model and effort, plus one appended volatile user message (Question). The agent generates once, runs
// no tool, writes neither the question nor the answer into its history, and returns what the model said. Parsing
// (`<DangerDecision>` or a `danger_decision` tool call), retries and the verdict are the host's business.
//
// Offered by an agent that sets `_meta["vantaloom.dangerReflection"] = true` in its initialize capabilities.
//
// An agent that answers through a fork whose tool list it cannot change (Claude Code, Codex, Antigravity) also sets
// `_meta["vantaloom.dangerReflectionVerdictTool"] = true`: the host then sends the question with the 「裁决」 tool
// (danger_decision) described at its end — the model may call it or write the `<DangerDecision>` tag, both count.
const (
	MethodVantaloomDangerReflection      = "_vantaloom/danger_reflection/ask"
	AgentMetaDangerReflection            = "vantaloom.dangerReflection"
	AgentMetaDangerReflectionVerdictTool = "vantaloom.dangerReflectionVerdictTool"
)

// DangerReflectionParams is the request of MethodVantaloomDangerReflection.
type DangerReflectionParams struct {
	SessionID  string `json:"sessionId"`
	ToolCallID string `json:"toolCallId"`
	Question   string `json:"question"`
	// MaxOutputBytes caps the visible reply (0 = 16 KiB); the generation stops once it is reached.
	MaxOutputBytes int `json:"maxOutputBytes,omitempty"`
	// TimeoutMs bounds the generation (0 = until the turn ends).
	TimeoutMs int `json:"timeoutMs,omitempty"`
}

// DangerReflectionToolCall is a tool call the model emitted during the reflection (never executed).
type DangerReflectionToolCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments,omitempty"`
}

// DangerReflectionResult is the agent's answer to MethodVantaloomDangerReflection.
type DangerReflectionResult struct {
	Text      string                     `json:"text"`
	ToolCalls []DangerReflectionToolCall `json:"toolCalls,omitempty"`
	Usage     *TokenUsage                `json:"usage,omitempty"`
	// Error: the generation failed after (or before) some text arrived; Text is still parsed first.
	Error string `json:"error,omitempty"`
	// Unsupported: this session has no pending step to reflect on (the call is not waiting any more).
	Unsupported string `json:"unsupported,omitempty"`
}

// AgentSupportsDangerReflection reports whether the agent advertised MethodVantaloomDangerReflection.
func AgentSupportsDangerReflection(c *AgentCapabilities) bool {
	if c == nil || c.Meta == nil {
		return false
	}
	v, _ := c.Meta[AgentMetaDangerReflection].(bool)
	return v
}

// AgentWantsVerdictToolQuestion reports whether the agent asked for the question with the 「裁决」 tool at its end.
func AgentWantsVerdictToolQuestion(c *AgentCapabilities) bool {
	if c == nil || c.Meta == nil {
		return false
	}
	v, _ := c.Meta[AgentMetaDangerReflectionVerdictTool].(bool)
	return v
}

// DangerReflectionCaps is the initialize `_meta` an adapter advertises: reflection, and (fork-based adapters) the
// 「裁决」 tool written into the question.
func DangerReflectionCaps(meta map[string]any, verdictTool bool) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	meta[AgentMetaDangerReflection] = true
	if verdictTool {
		meta[AgentMetaDangerReflectionVerdictTool] = true
	}
	return meta
}
