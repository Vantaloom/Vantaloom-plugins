package acp

// Sub-agent lifecycle and agent mail (Vantaloom extension, Agent -> Client). Modelled on Claude Code's agent
// mechanics: a sub-agent ends itself with a final report, the caller and the sub-agent message each other, a
// message to an ended sub-agent resumes it, and an agent that only waits for background work ends its turn and is
// woken instead of polling.

// ClientMetaSubagentOf is the `_meta` key a client sets to true when the session it opens is a sub-agent: the agent
// then offers finish_subagent and messaging its caller.
const ClientMetaSubagentOf = "vantaloom/subagentOf"

// ClientIsSubagentHost reports whether this session is a sub-agent the client runs (ClientMetaSubagentOf set).
func ClientIsSubagentHost(c *ClientCapabilities) bool {
	if c == nil || c.Meta == nil {
		return false
	}
	v, _ := c.Meta[ClientMetaSubagentOf].(bool)
	return v
}

// AgentMessageParams (MethodVantaloomAgentMessage): To is "parent" from a sub-agent, or one of the caller's
// sub-agents by name. Delivered through the recipient's inbox: at its next step while it works, waking it when
// idle — for an ended sub-agent that is a resume.
type AgentMessageParams struct {
	SessionID string `json:"sessionId"`
	To        string `json:"to"`
	Message   string `json:"message"`
}

type AgentMessageResult struct {
	// Delivery: "next_step" (it is working), "woke" (it was idle and now works on it), "held" (the user stopped it;
	// it gets the message with the user's next one).
	Delivery string `json:"delivery"`
}

// SubagentFinishParams (MethodVantaloomSubagentFinish): the sub-agent ends itself; Result is the final message its
// caller receives. The current turn should end right after.
type SubagentFinishParams struct {
	SessionID string `json:"sessionId"`
	Result    string `json:"result"`
}

// SubagentStopParams (MethodVantaloomSubagentStop): the caller stops one of its sub-agents by name.
type SubagentStopParams struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
}

// WaitExpectParams (MethodVantaloomWaitExpect): the agent declares that waiting is expected (for a background
// command, a sub-agent, a timer) and for about how long; the host's watchdog does not nudge it before then.
type WaitExpectParams struct {
	SessionID string `json:"sessionId"`
	Reason    string `json:"reason"`
	Minutes   int    `json:"minutes"`
}
