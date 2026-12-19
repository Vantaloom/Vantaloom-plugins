package llmwire

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

const (
	maxToolCallIDLen          = 64
	PrefillContinuationPrompt = "<system-reminder>Continue seamlessly from the partial assistant draft above without repeating its prefix.</system-reminder>"
)

// SanitizeOptions configures `SanitizeCanonicalTranscript` for a specific target protocol/model family.
type SanitizeOptions struct {
	// ToolIDPrefix (`"toolu_"` for Anthropic, `"call_"` for OpenAI Chat/Responses, `"fc_"` for Codex item IDs)
	ToolIDPrefix string
	// MergeConsecutiveUser merges adjacent USER turns (recommended across OpenAI-compat, Anthropic, Bedrock, DeepSeek)
	MergeConsecutiveUser bool
	// DisallowAssistantPrefill rewrites a trailing ASSISTANT message into ASSISTANT + USER continuation reminder
	// (required by Claude >= 4.6 / 4.7 / 5.x, which return HTTP 400 on trailing assistant prefill!)
	DisallowAssistantPrefill bool
	// ActiveRouteID scopes encrypted reasoning (`REDACTED_THINKING`): foreign route IDs are stripped to prevent
	// OpenAI `invalid_encrypted_content` 400 errors on cross-account failover.
	ActiveRouteID string
	// MergeAdjacentAssistantTurns joins consecutive assistant messages into one turn before anything else. A Responses
	// client sends every output item on its own (reasoning, message, each parallel function_call); a chat / Anthropic
	// upstream needs them as one assistant turn, or the second call "interrupts" the first and its real result is
	// dropped (L76 §4 #4 / #5). A Responses upstream keeps the items as they came (leave it off).
	MergeAdjacentAssistantTurns bool
}

// mergeAdjacentAssistantTurns joins runs of assistant messages (no prefill stub among them) into one message, blocks in
// order. Non-mutating.
func mergeAdjacentAssistantTurns(in []*mgv1.CanonicalMessage) []*mgv1.CanonicalMessage {
	out := make([]*mgv1.CanonicalMessage, 0, len(in))
	merged := make(map[*mgv1.CanonicalMessage]bool)
	for _, m := range in {
		if m == nil {
			continue
		}
		if len(out) > 0 {
			prev := out[len(out)-1]
			if prev.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT && m.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT &&
				!prev.GetPrefill() && !m.GetPrefill() &&
				// Two messages of different phases (commentary / final_answer) stay apart: a Responses upstream replays the phase.
				(prev.GetPhase() == "" || m.GetPhase() == "" || prev.GetPhase() == m.GetPhase()) {
				if !merged[prev] {
					prev = &mgv1.CanonicalMessage{
						Role:             prev.GetRole(),
						Blocks:           append([]*mgv1.CanonicalContentBlock(nil), prev.GetBlocks()...),
						Phase:            prev.GetPhase(),
						ExtraContentJson: prev.GetExtraContentJson(),
						Name:             prev.GetName(),
					}
					merged[prev] = true
					out[len(out)-1] = prev
				}
				prev.Blocks = append(prev.Blocks, m.GetBlocks()...)
				if m.GetPhase() != "" {
					prev.Phase = m.GetPhase()
				}
				if prev.ExtraContentJson == "" {
					prev.ExtraContentJson = m.GetExtraContentJson()
				}
				continue
			}
		}
		out = append(out, m)
	}
	return out
}

// NormalizeToolCallID guarantees `^[a-zA-Z0-9_-]{1,64}$` using deterministic SHA-256 compaction when needed.
func NormalizeToolCallID(rawID, fallbackPrefix string) string {
	if fallbackPrefix == "" {
		fallbackPrefix = "call_"
	}
	trimmed := strings.TrimSpace(rawID)
	if trimmed == "" {
		return fallbackPrefix + "0"
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			b.WriteByte(c)
		} else {
			b.WriteByte('_')
		}
	}
	cleaned := b.String()
	if len(cleaned) <= maxToolCallIDLen {
		return cleaned
	}
	sum := sha256.Sum256([]byte("vantaloom:tool-id:v1:" + trimmed))
	digest := hex.EncodeToString(sum[:])
	budget := maxToolCallIDLen - len(fallbackPrefix)
	if budget < 16 {
		budget = 16
	}
	return fallbackPrefix + digest[:budget]
}

func cloneBlock(b *mgv1.CanonicalContentBlock) *mgv1.CanonicalContentBlock {
	if b == nil {
		return nil
	}
	return proto.Clone(b).(*mgv1.CanonicalContentBlock)
}

func messageHasToolUse(m *mgv1.CanonicalMessage) bool {
	if m == nil {
		return false
	}
	for _, b := range m.GetBlocks() {
		if b != nil && b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE {
			return true
		}
	}
	return false
}

// enforceToolResultContiguity floats any interleaved non-tool USER/SYSTEM/DEVELOPER messages that landed
// in the middle of a parallel tool-result batch (`ASSISTANT[tu1, tu2] -> TOOL[tr1] -> USER[nudge] -> TOOL[tr2]`)
// strictly AFTER all `TOOL_RESULT`s before the next `ASSISTANT` turn, so real tool results are never prematurely
// orphaned by synthetic error injection!
func enforceToolResultContiguity(in []*mgv1.CanonicalMessage) []*mgv1.CanonicalMessage {
	if len(in) <= 2 {
		return in
	}
	out := make([]*mgv1.CanonicalMessage, 0, len(in))
	i := 0
	for i < len(in) {
		msg := in[i]
		if msg == nil {
			i++
			continue
		}
		if msg.GetRole() != mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT || !messageHasToolUse(msg) {
			out = append(out, msg)
			i++
			continue
		}

		// Collect expected tool uses count in this assistant batch
		expectedTools := 0
		for _, b := range msg.GetBlocks() {
			if b != nil && b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE {
				expectedTools++
			}
		}
		out = append(out, msg)
		i++

		// Scan up to the next ASSISTANT message, grouping all TOOL_RESULT blocks ahead of interleaved USER content.
		var resultMsgs []*mgv1.CanonicalMessage
		var deferredNonToolMsgs []*mgv1.CanonicalMessage
		seenResults := 0

		for i < len(in) {
			next := in[i]
			if next == nil {
				i++
				continue
			}
			if next.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT {
				break
			}
			var rBlocks, oBlocks []*mgv1.CanonicalContentBlock
			for _, b := range next.GetBlocks() {
				if b == nil {
					continue
				}
				if b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_RESULT {
					rBlocks = append(rBlocks, b)
					seenResults++
				} else {
					oBlocks = append(oBlocks, b)
				}
			}
			if len(rBlocks) > 0 {
				resultMsgs = append(resultMsgs, &mgv1.CanonicalMessage{
					Role:   mgv1.CanonicalRole_CANONICAL_ROLE_TOOL,
					Blocks: rBlocks,
				})
			}
			if len(oBlocks) > 0 {
				outRole := next.GetRole()
				if outRole == mgv1.CanonicalRole_CANONICAL_ROLE_TOOL {
					outRole = mgv1.CanonicalRole_CANONICAL_ROLE_USER
				}
				deferredNonToolMsgs = append(deferredNonToolMsgs, &mgv1.CanonicalMessage{
					Role:             outRole,
					Blocks:           oBlocks,
					Phase:            next.GetPhase(),
					ExtraContentJson: next.GetExtraContentJson(),
					Name:             next.GetName(),
				})
			}
			i++
			if seenResults >= expectedTools && len(deferredNonToolMsgs) == 0 {
				break
			}
		}
		out = append(out, resultMsgs...)
		out = append(out, deferredNonToolMsgs...)
	}
	return out
}

// SanitizeCanonicalTranscript performs a non-mutating copy-on-write normalization of `messages` so that:
//  1. Every `TOOL_USE` ID is valid (`^[a-zA-Z0-9_-]{1,64}$`), unique across turns, and remapped FIFO onto `TOOL_RESULT`
//     (including multiple parallel empty-ID `""` tool calls!).
//  2. Interleaved user messages inside a parallel tool batch float cleanly after all matching `TOOL_RESULT`s.
//  3. Every `TOOL_USE` has valid JSON object `arguments_json` (unless `is_custom_freeform` is set) and lone UTF-16 surrogates are healed.
//  4. Orphan `TOOL_RESULT` blocks with no preceding `TOOL_USE` are dropped; dangling `TOOL_USE` blocks with no `TOOL_RESULT`
//     receive an automatic synthetic `is_error: true` `TOOL_RESULT` so upstreams never 400.
//  5. Historical bodyless thinking-only `ASSISTANT` messages (e.g. interrupted mid-CoT with 0 text & 0 tool calls) are stripped,
//     and consecutive tool-free `ASSISTANT` messages are merged.
//  6. Foreign-route `REDACTED_THINKING` (`encrypted_content`) is stripped when `ActiveRouteID` mismatches `SourceRouteId`.
//  7. Consecutive `USER` messages are merged when `MergeConsecutiveUser` is enabled, and trailing `ASSISTANT` prefill is healed
//     when `DisallowAssistantPrefill` is enabled.
func SanitizeCanonicalTranscript(in []*mgv1.CanonicalMessage, opts SanitizeOptions) []*mgv1.CanonicalMessage {
	if len(in) == 0 {
		return nil
	}
	if opts.MergeAdjacentAssistantTurns {
		in = mergeAdjacentAssistantTurns(in)
	}
	ordered := enforceToolResultContiguity(in)

	prefix := opts.ToolIDPrefix
	if prefix == "" {
		prefix = "call_"
	}

	usedToolIDs := make(map[string]int)
	idRemapQueue := make(map[string][]string)

	assignUniqueID := func(orig string) string {
		key := strings.TrimSpace(orig)
		base := NormalizeToolCallID(key, prefix)
		cnt := usedToolIDs[base]
		usedToolIDs[base] = cnt + 1
		finalID := base
		if cnt > 0 {
			suffix := fmt.Sprintf("_d%d", cnt)
			if len(base)+len(suffix) > maxToolCallIDLen {
				finalID = base[:maxToolCallIDLen-len(suffix)] + suffix
			} else {
				finalID = base + suffix
			}
		}
		// Queue EVEN WHEN `key == ""` so multiple parallel empty-ID tool calls remap FIFO!
		idRemapQueue[key] = append(idRemapQueue[key], finalID)
		return finalID
	}

	resolveResultID := func(orig string) string {
		key := strings.TrimSpace(orig)
		if q := idRemapQueue[key]; len(q) > 0 {
			id := q[0]
			idRemapQueue[key] = q[1:]
			return id
		}
		return NormalizeToolCallID(key, prefix)
	}

	var staged []*mgv1.CanonicalMessage
	var pendingToolOrder []string
	pendingToolNames := make(map[string]string)

	flushMissingToolResults := func() {
		if len(pendingToolOrder) == 0 {
			return
		}
		synthBlocks := make([]*mgv1.CanonicalContentBlock, 0, len(pendingToolOrder))
		for _, tid := range pendingToolOrder {
			synthBlocks = append(synthBlocks, &mgv1.CanonicalContentBlock{
				Kind:       mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_RESULT,
				ToolCallId: tid,
				ToolName:   pendingToolNames[tid],
				Text:       "Tool execution interrupted before returning a result.",
				IsError:    true,
			})
		}
		staged = append(staged, &mgv1.CanonicalMessage{
			Role:   mgv1.CanonicalRole_CANONICAL_ROLE_TOOL,
			Blocks: synthBlocks,
		})
		pendingToolOrder = nil
		clear(pendingToolNames)
	}

	removePendingTool := func(tid string) bool {
		for idx, existing := range pendingToolOrder {
			if existing == tid {
				pendingToolOrder = append(pendingToolOrder[:idx], pendingToolOrder[idx+1:]...)
				delete(pendingToolNames, tid)
				return true
			}
		}
		return false
	}

	for msgIdx, msg := range ordered {
		if msg == nil {
			continue
		}
		isLastMsg := msgIdx == len(ordered)-1
		role := msg.GetRole()

		if role == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT {
			// An assistant turn cannot begin while previous tool calls are still unanswered!
			flushMissingToolResults()

			var cleanBlocks []*mgv1.CanonicalContentBlock
			var turnTools []string
			hasBody := false

			for _, rawB := range msg.GetBlocks() {
				if rawB == nil {
					continue
				}
				b := cloneBlock(rawB)
				switch b.GetKind() {
				case mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_REDACTED_THINKING:
					if opts.ActiveRouteID != "" && b.GetSourceRouteId() != "" && b.GetSourceRouteId() != opts.ActiveRouteID {
						if len(b.GetSummaryTexts()) > 0 {
							b.Kind = mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_THINKING
							b.Thinking = strings.Join(b.GetSummaryTexts(), "\n")
							b.RedactedData = ""
							b.Signature = ""
							cleanBlocks = append(cleanBlocks, b)
						}
						continue
					}
					if b.GetRedactedData() == "" && len(b.GetSummaryTexts()) == 0 {
						continue
					}
					cleanBlocks = append(cleanBlocks, b)

				case mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_THINKING:
					b.Thinking = ReplaceLoneUTF16Surrogates(b.GetThinking())
					if b.GetThinking() == "" && b.GetSignature() == "" && b.GetReasoningDetailsJson() == "" {
						continue
					}
					cleanBlocks = append(cleanBlocks, b)

				case mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT:
					b.Text = ReplaceLoneUTF16Surrogates(b.GetText())
					if b.GetText() == "" && b.GetCitationsJson() == "" && !msg.GetPrefill() {
						continue
					}
					hasBody = true
					cleanBlocks = append(cleanBlocks, b)

				case mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE:
					newID := assignUniqueID(b.GetToolCallId())
					b.ToolCallId = newID
					if b.GetIsCustomFreeform() {
						b.ArgumentsJson = ReplaceLoneUTF16Surrogates(b.GetArgumentsJson())
					} else {
						b.ArgumentsJson = WireSafeToolArguments(b.GetArgumentsJson())
					}
					turnTools = append(turnTools, newID)
					pendingToolNames[newID] = b.GetToolName()
					hasBody = true
					cleanBlocks = append(cleanBlocks, b)

				default:
					hasBody = true
					cleanBlocks = append(cleanBlocks, b)
				}
			}

			// Strip bodyless thinking-only historical assistant turns (e.g. interrupted mid-thought with 0 text & 0 tools)
			if !hasBody && !msg.GetPrefill() && !isLastMsg {
				continue
			}
			if len(cleanBlocks) == 0 && msg.GetExtraContentJson() == "" {
				continue
			}
			pendingToolOrder = append(pendingToolOrder, turnTools...)
			staged = append(staged, &mgv1.CanonicalMessage{
				Role:             role,
				Blocks:           cleanBlocks,
				Phase:            msg.GetPhase(),
				Prefill:          msg.GetPrefill(),
				ExtraContentJson: msg.GetExtraContentJson(),
				Name:             msg.GetName(),
			})
			continue
		}

		// TOOL / USER / SYSTEM / DEVELOPER message
		var resultBlocks []*mgv1.CanonicalContentBlock
		var otherBlocks []*mgv1.CanonicalContentBlock

		for _, rawB := range msg.GetBlocks() {
			if rawB == nil {
				continue
			}
			b := cloneBlock(rawB)
			if b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_RESULT {
				mappedID := resolveResultID(b.GetToolCallId())
				if !removePendingTool(mappedID) {
					// Drop orphan TOOL_RESULT that matches no active TOOL_USE
					continue
				}
				b.ToolCallId = mappedID
				b.Text = ReplaceLoneUTF16Surrogates(b.GetText())
				resultBlocks = append(resultBlocks, b)
			} else {
				if b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT {
					b.Text = ReplaceLoneUTF16Surrogates(b.GetText())
				}
				otherBlocks = append(otherBlocks, b)
			}
		}

		if len(resultBlocks) > 0 {
			staged = append(staged, &mgv1.CanonicalMessage{
				Role:   mgv1.CanonicalRole_CANONICAL_ROLE_TOOL,
				Blocks: resultBlocks,
			})
		}

		if len(otherBlocks) > 0 {
			if len(pendingToolOrder) > 0 {
				flushMissingToolResults()
			}
			outRole := role
			if outRole == mgv1.CanonicalRole_CANONICAL_ROLE_TOOL {
				outRole = mgv1.CanonicalRole_CANONICAL_ROLE_USER
			}
			staged = append(staged, &mgv1.CanonicalMessage{
				Role:             outRole,
				Blocks:           otherBlocks,
				Phase:            msg.GetPhase(),
				ExtraContentJson: msg.GetExtraContentJson(),
				Name:             msg.GetName(),
			})
		}
	}

	flushMissingToolResults()

	// Pass 2: Merge consecutive USER turns (when requested) and consecutive tool-free ASSISTANT turns.
	if len(staged) > 1 {
		merged := make([]*mgv1.CanonicalMessage, 0, len(staged))
		for _, m := range staged {
			if len(merged) > 0 {
				prev := merged[len(merged)-1]
				if opts.MergeConsecutiveUser &&
					prev.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_USER &&
					m.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_USER {
					prev.Blocks = append(prev.Blocks, m.GetBlocks()...)
					continue
				}
				if prev.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT &&
					m.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT &&
					!messageHasToolUse(prev) && !messageHasToolUse(m) {
					prev.Blocks = append(prev.Blocks, m.GetBlocks()...)
					continue
				}
			}
			merged = append(merged, m)
		}
		staged = merged
	}

	// Pass 3: Claude 4.6+ / 4.7+ / 5.x trailing assistant prefill self-healing.
	if opts.DisallowAssistantPrefill && len(staged) > 0 {
		last := staged[len(staged)-1]
		if last.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT {
			hasSubstantive := false
			for _, b := range last.GetBlocks() {
				if b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT && strings.TrimSpace(b.GetText()) != "" {
					hasSubstantive = true
					break
				}
				if b.GetKind() != mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT &&
					b.GetKind() != mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_THINKING &&
					b.GetKind() != mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_REDACTED_THINKING {
					hasSubstantive = true
					break
				}
			}
			if !hasSubstantive {
				staged = staged[:len(staged)-1]
			} else {
				staged = append(staged, &mgv1.CanonicalMessage{
					Role: mgv1.CanonicalRole_CANONICAL_ROLE_USER,
					Blocks: []*mgv1.CanonicalContentBlock{
						{
							Kind:     mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT,
							Text:     PrefillContinuationPrompt,
							Volatile: true,
						},
					},
				})
			}
		}
	}

	return staged
}

// EstimateTokensLocally provides a fast, deterministic local token count fallback (`~4 ASCII bytes/tok` +
// `~1.5 tok/non-ASCII rune` + fixed multimodal/tool schema overhead) when a third-party upstream does not
// expose `/v1/messages/count_tokens` or `/v1/responses/input_tokens`.
func EstimateTokensLocally(req *mgv1.CanonicalGenerateRequest) uint64 {
	if req == nil {
		return 0
	}
	var total uint64 = 8

	countText := func(s string) uint64 {
		if s == "" {
			return 0
		}
		var asciiBytes, nonASCIIRunes uint64
		for _, r := range s {
			if r < utf8.RuneSelf {
				asciiBytes++
			} else {
				nonASCIIRunes++
			}
		}
		return (asciiBytes+3)/4 + (nonASCIIRunes*3+1)/2
	}

	var countBlock func(b *mgv1.CanonicalContentBlock) uint64
	countBlock = func(b *mgv1.CanonicalContentBlock) uint64 {
		if b == nil {
			return 0
		}
		var n uint64 = 4
		n += countText(b.GetText())
		n += countText(b.GetThinking())
		n += countText(b.GetArgumentsJson())
		n += countText(b.GetRawJson())
		for _, st := range b.GetSummaryTexts() {
			n += countText(st)
		}
		switch b.GetKind() {
		case mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_IMAGE:
			n += 765
		case mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_DOCUMENT:
			if len(b.GetMediaBytes()) > 0 {
				n += uint64(len(b.GetMediaBytes())) / 6
			} else {
				n += 1024
			}
		case mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_AUDIO:
			n += 512
		}
		for _, nb := range b.GetNestedBlocks() {
			n += countBlock(nb)
		}
		return n
	}

	for _, sb := range req.GetSystem() {
		total += countBlock(sb)
	}
	for _, m := range req.GetMessages() {
		total += 4
		for _, b := range m.GetBlocks() {
			total += countBlock(b)
		}
	}
	for _, t := range req.GetTools() {
		total += 12 + countText(t.GetName()) + countText(t.GetDescription()) + countText(t.GetInputSchemaJson())
	}
	return total
}
