package acp

import "strings"

// L75 reject reasons (Vantaloom extension of session/request_permission).
//
// When the host's auto mode rejects a tool call it answers the agent's permission request with a reject option and
// puts the text the agent should read as that call's result in the answer's `_meta["vantaloom/rejectReason"]`
// (verbatim auto-approval wording: "[REJECTED] 危险反思后认为不应该执行：…", "[REFUSED] …").
//
// An agent (bridge) that hands that text to its model as the tool call's result declares it at initialize with
// `_meta["vantaloom.permissionRejectReason"] = true` (Claude Code: the can_use_tool deny message; pi: the extension's
// tool_call block reason). For an agent that does not, the host delivers the text another way (its inbox).
const (
	MetaPermissionRejectReason      = "vantaloom/rejectReason"
	AgentMetaPermissionRejectReason = "vantaloom.permissionRejectReason"
)

// RejectWithReason answers a permission request with the reject option optionID and the reason the agent should read.
func RejectWithReason(optionID, reason string) RequestPermissionResult {
	res := RequestPermissionResult{Outcome: PermissionOutcome{Outcome: "selected", OptionID: optionID}}
	if r := strings.TrimSpace(reason); r != "" {
		res.Meta = map[string]any{MetaPermissionRejectReason: r}
	}
	return res
}

// RejectReason is the reason the host attached to a rejecting answer ("" when none).
func (r RequestPermissionResult) RejectReason() string {
	if r.Meta == nil {
		return ""
	}
	s, _ := r.Meta[MetaPermissionRejectReason].(string)
	return strings.TrimSpace(s)
}

// AgentTakesRejectReason reports whether the agent declared it hands the reject reason to its model as the result.
func AgentTakesRejectReason(c *AgentCapabilities) bool {
	if c == nil || c.Meta == nil {
		return false
	}
	v, _ := c.Meta[AgentMetaPermissionRejectReason].(bool)
	return v
}
