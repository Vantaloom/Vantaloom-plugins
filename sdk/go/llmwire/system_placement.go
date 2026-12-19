package llmwire

import (
	"strings"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

// SystemReminderOpen / SystemReminderClose wrap an instruction that arrived mid-conversation and is sent as user text.
const (
	SystemReminderOpen  = "<system-reminder>\n"
	SystemReminderClose = "\n</system-reminder>"
)

func isSystemLikeRole(r mgv1.CanonicalRole) bool {
	return r == mgv1.CanonicalRole_CANONICAL_ROLE_SYSTEM || r == mgv1.CanonicalRole_CANONICAL_ROLE_DEVELOPER
}

// PlaceSystemTurns lays out developer / system messages for an upstream that knows neither the developer role nor
// system messages in the middle of a conversation (every chat upstream but OpenAI's own, and Anthropic): the ones
// before the first assistant turn join the request's system blocks, in order; the ones after it stay where they are as
// user text wrapped in <system-reminder>, so the conversation's opening — and its prompt cache — does not change when
// an instruction is added later (magpie #502; Qwen rejects a system message that is not first). The input is not
// modified.
func PlaceSystemTurns(system []*mgv1.CanonicalContentBlock, msgs []*mgv1.CanonicalMessage) ([]*mgv1.CanonicalContentBlock, []*mgv1.CanonicalMessage) {
	hasSystemTurn := false
	for _, m := range msgs {
		if m != nil && isSystemLikeRole(m.GetRole()) {
			hasSystemTurn = true
			break
		}
	}
	if !hasSystemTurn {
		return system, msgs
	}
	leading := append([]*mgv1.CanonicalContentBlock(nil), system...)
	out := make([]*mgv1.CanonicalMessage, 0, len(msgs))
	sawAssistant := false
	for _, m := range msgs {
		if m == nil {
			continue
		}
		if m.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT {
			sawAssistant = true
		}
		if !isSystemLikeRole(m.GetRole()) {
			out = append(out, m)
			continue
		}
		if !sawAssistant {
			for _, b := range m.GetBlocks() {
				if b != nil && b.GetText() != "" {
					leading = append(leading, b)
				}
			}
			continue
		}
		var txt strings.Builder
		for _, b := range m.GetBlocks() {
			if b != nil && b.GetText() != "" {
				if txt.Len() > 0 {
					txt.WriteString("\n\n")
				}
				txt.WriteString(b.GetText())
			}
		}
		if txt.Len() == 0 {
			continue
		}
		out = append(out, &mgv1.CanonicalMessage{
			Role: mgv1.CanonicalRole_CANONICAL_ROLE_USER,
			Blocks: []*mgv1.CanonicalContentBlock{{
				Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT,
				Text: SystemReminderOpen + txt.String() + SystemReminderClose,
			}},
		})
	}
	return leading, out
}
