package acp

// Turns the agent starts by itself (L81). Some agents work on without a prompt from the client: Codex continues an
// active goal, Claude Code wakes for /loop, a cron job, a Monitor event or a background sub-agent's follow-up. ACP has
// no way to say so; an agent (bridge) that can tells the client with two notifications around such a turn:
//
//	MethodVantaloomAgentTurnStarted {sessionId, turnId, trigger, title}
//	  ... session/update notifications of the turn ...
//	MethodVantaloomAgentTurnEnded   {sessionId, turnId, stopReason, error}
//
// and declares it at initialize with `_meta["vantaloom.agentInitiatedTurns"] = true`; a client ignores both from an
// agent that did not. The client treats the turn as running from the start notification on: it records the turn's
// updates, hands user interjections to it the usual way (the inbox), and its stop sends `session/cancel` as for any
// turn. Notifications are dispatched in wire order, so the start always comes before the turn's first update.
const (
	MethodVantaloomAgentTurnStarted = "_vantaloom/turn/agentStarted"
	MethodVantaloomAgentTurnEnded   = "_vantaloom/turn/agentEnded"

	AgentMetaAgentInitiatedTurns = "vantaloom.agentInitiatedTurns"
)

// What started an agent's own turn (AgentTurnStartedParams.Trigger). The host draws the turn's lead row from it.
const (
	AgentTurnTriggerGoal     = "goal"     // the agent works on toward a goal
	AgentTurnTriggerSchedule = "schedule" // a wake-up the agent scheduled (/loop, cron, a timer)
	AgentTurnTriggerMonitor  = "monitor"  // an event of something the agent watches
	AgentTurnTriggerAgent    = "agent"    // anything else (a background sub-agent's follow-up…)
)

// AgentTurnStartedParams: see MethodVantaloomAgentTurnStarted. Title is what the turn works on when the agent says
// (the goal's objective, the scheduled prompt); Detail is the event text that woke it, when there is one.
type AgentTurnStartedParams struct {
	SessionID string `json:"sessionId"`
	TurnID    string `json:"turnId"`
	Trigger   string `json:"trigger"`
	Title     string `json:"title,omitempty"`
	Detail    string `json:"detail,omitempty"`
}

// AgentTurnEndedParams: see MethodVantaloomAgentTurnEnded. StopReason is "end_turn" | "cancelled" | "error"; Error is
// the agent's message for a failed turn.
type AgentTurnEndedParams struct {
	SessionID  string `json:"sessionId"`
	TurnID     string `json:"turnId"`
	StopReason string `json:"stopReason"`
	Error      string `json:"error,omitempty"`
}

// AgentStartsTurns reports whether the agent declared it reports the turns it starts by itself.
func AgentStartsTurns(c *AgentCapabilities) bool {
	if c == nil || c.Meta == nil {
		return false
	}
	v, _ := c.Meta[AgentMetaAgentInitiatedTurns].(bool)
	return v
}

// WithAgentInitiatedTurns adds the declaration to an initialize `_meta` (creating it when nil).
func WithAgentInitiatedTurns(meta map[string]any) map[string]any {
	if meta == nil {
		meta = map[string]any{}
	}
	meta[AgentMetaAgentInitiatedTurns] = true
	return meta
}
