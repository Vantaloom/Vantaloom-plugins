package llmwire

import (
	"google.golang.org/protobuf/proto"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

// AdaptRequestToModelTraits reshapes a request for what the model catalog says the upstream model does not accept
// (DialectUpstreamTarget.model_traits), on a clone, before a dialect builds its payload — so the first request is
// already one the model takes, instead of a 400:
//   - no system messages: the system prompt opens the first user message, and mid-conversation system / developer
//     messages become user messages (nothing is dropped);
//   - no assistant prefill: a trailing assistant message (the prefill stub) is left out;
//   - no forced tool use: tool_choice required / a named tool becomes auto;
//   - no tool_choice at all: none is sent.
//
// Returns the request itself when nothing applies.
func AdaptRequestToModelTraits(in *mgv1.CanonicalGenerateRequest, t *mgv1.UpstreamModelTraits) *mgv1.CanonicalGenerateRequest {
	if in == nil || t == nil {
		return in
	}
	mode := in.GetToolChoiceMode()
	forced := mode == mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_REQUIRED || mode == mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_NAMED
	needSystem := t.GetRejectsSystemMessages() && (len(in.GetSystem()) > 0 || hasSystemRoleMessage(in))
	needPrefill := t.GetRejectsAssistantPrefill() && endsWithAssistantPrefill(in)
	needForced := t.GetRejectsForcedToolUse() && forced
	needChoice := t.GetRejectsToolChoice() && (mode != mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_UNSPECIFIED || in.GetToolChoiceName() != "")
	if !needSystem && !needPrefill && !needForced && !needChoice {
		return in
	}
	cp := proto.Clone(in).(*mgv1.CanonicalGenerateRequest)
	if needSystem {
		for _, m := range cp.Messages {
			if r := m.GetRole(); r == mgv1.CanonicalRole_CANONICAL_ROLE_SYSTEM || r == mgv1.CanonicalRole_CANONICAL_ROLE_DEVELOPER {
				m.Role = mgv1.CanonicalRole_CANONICAL_ROLE_USER
			}
		}
		if len(cp.System) > 0 {
			sys := cp.System
			cp.System = nil
			placed := false
			for _, m := range cp.Messages {
				if m.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_USER {
					m.Blocks = append(append([]*mgv1.CanonicalContentBlock(nil), sys...), m.Blocks...)
					placed = true
					break
				}
			}
			if !placed {
				cp.Messages = append([]*mgv1.CanonicalMessage{{Role: mgv1.CanonicalRole_CANONICAL_ROLE_USER, Blocks: sys}}, cp.Messages...)
			}
		}
	}
	if needPrefill {
		cp.Messages = cp.Messages[:len(cp.Messages)-1]
	}
	if needForced {
		cp.ToolChoiceMode = mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_AUTO
		cp.ToolChoiceName = ""
	}
	if needChoice {
		cp.ToolChoiceMode = mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_UNSPECIFIED
		cp.ToolChoiceName = ""
		cp.AllowedToolNames = nil
	}
	return cp
}

func hasSystemRoleMessage(in *mgv1.CanonicalGenerateRequest) bool {
	for _, m := range in.GetMessages() {
		if r := m.GetRole(); r == mgv1.CanonicalRole_CANONICAL_ROLE_SYSTEM || r == mgv1.CanonicalRole_CANONICAL_ROLE_DEVELOPER {
			return true
		}
	}
	return false
}

// endsWithAssistantPrefill: the conversation ends on an assistant message that is a prefill stub (marked, or plain
// text with no tool call — a finished assistant turn never ends a request).
func endsWithAssistantPrefill(in *mgv1.CanonicalGenerateRequest) bool {
	msgs := in.GetMessages()
	if len(msgs) == 0 {
		return false
	}
	last := msgs[len(msgs)-1]
	if last.GetRole() != mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT {
		return false
	}
	if last.GetPrefill() {
		return true
	}
	for _, b := range last.GetBlocks() {
		if b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE {
			return false
		}
	}
	return true
}
