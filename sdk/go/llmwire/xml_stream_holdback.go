package llmwire

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

var streamHoldOpenMarkers = []string{
	"<tool_call>",
	"<function=",
	"<function_calls>",
	"<antml:function_calls>",
	"<｜tool▁calls▁begin｜>",
	"<|tool_calls_begin|>",
	"```tool_call",
	"```function_call",
	"```tool_use",
}

// StreamingToolTagFilter suppresses inline `<tool_call>...</tool_call>` (and sibling XML tool-call tags)
// from flashing into live user-visible streaming deltas, while still capturing the full raw text in `FullText()`
// so `RecoverTextToolCalls(filter.FullText(), tools)` can extract structured tool calls at stream completion!
type StreamingToolTagFilter struct {
	full       strings.Builder
	pending    strings.Builder
	suppressTo string // non-empty while inside a recognized tool-call block
}

func closeMarkerFor(openLower string) string {
	switch {
	case strings.HasPrefix(openLower, "<tool_call>"):
		return "</tool_call>"
	case strings.HasPrefix(openLower, "<function="):
		return "</function>"
	case strings.HasPrefix(openLower, "<function_calls>"):
		return "</function_calls>"
	case strings.HasPrefix(openLower, "<antml:function_calls>"):
		return "</antml:function_calls>"
	case strings.HasPrefix(openLower, "<｜tool▁calls▁begin｜>"):
		return "<｜tool▁calls▁end｜>"
	case strings.HasPrefix(openLower, "<|tool_calls_begin|>"):
		return "<|tool_calls_end|>"
	default:
		return "```"
	}
}

// Feed records `delta` into `FullText()` and returns the safe user-visible delta (holding back partial or active tool tags).
func (f *StreamingToolTagFilter) Feed(delta string) string {
	if delta == "" {
		return ""
	}
	f.full.WriteString(delta)
	f.pending.WriteString(delta)

	var visible strings.Builder
	for f.pending.Len() > 0 {
		cur := f.pending.String()
		lower := strings.ToLower(cur)

		if f.suppressTo != "" {
			searchIn := lower
			offset := 0
			if f.suppressTo == "```" && strings.HasPrefix(lower, "```") {
				// Skip opening ```tool_call line
				nl := strings.IndexByte(lower, '\n')
				if nl < 0 {
					return visible.String()
				}
				offset = nl + 1
				searchIn = lower[offset:]
			}
			idx := strings.Index(searchIn, f.suppressTo)
			if idx >= 0 {
				rest := cur[offset+idx+len(f.suppressTo):]
				f.suppressTo = ""
				f.pending.Reset()
				f.pending.WriteString(rest)
				continue
			}
			return visible.String()
		}

		// Find earliest full opening marker
		earliestIdx := -1
		earliestMarker := ""
		for _, m := range streamHoldOpenMarkers {
			mLower := strings.ToLower(m)
			if idx := strings.Index(lower, mLower); idx >= 0 {
				if earliestIdx < 0 || idx < earliestIdx {
					earliestIdx = idx
					earliestMarker = mLower
				}
			}
		}
		if earliestIdx >= 0 {
			if earliestIdx > 0 {
				visible.WriteString(cur[:earliestIdx])
			}
			f.suppressTo = closeMarkerFor(earliestMarker)
			rest := cur[earliestIdx:]
			f.pending.Reset()
			f.pending.WriteString(rest)
			continue
		}

		// Hold back any suffix that could be the start of a tool tag
		maxHold := 0
		for _, m := range streamHoldOpenMarkers {
			if h := partialSuffixMatchLen(lower, strings.ToLower(m)); h > maxHold {
				maxHold = h
			}
		}
		emitLen := len(cur) - maxHold
		if emitLen > 0 {
			visible.WriteString(cur[:emitLen])
			f.pending.Reset()
			f.pending.WriteString(cur[emitLen:])
		}
		return visible.String()
	}
	return visible.String()
}

// FlushVisible drains any held partial tag suffix that turned out NOT to be a tool call at stream end.
func (f *StreamingToolTagFilter) FlushVisible() string {
	if f.suppressTo != "" {
		f.pending.Reset()
		return ""
	}
	rem := f.pending.String()
	f.pending.Reset()
	return rem
}

// FullText returns the complete unfiltered assistant text accumulated across the turn.
func (f *StreamingToolTagFilter) FullText() string {
	return f.full.String()
}

// RenderXMLToolSystemPrompt renders a deterministic, byte-stable (sorted by tool name!) XML tool-calling
// specification for LLM endpoints or models that do not support native `tools` / function calling.
func RenderXMLToolSystemPrompt(tools []*mgv1.CanonicalToolDefinition) string {
	if len(tools) == 0 {
		return ""
	}
	sorted := slices.Clone(tools)
	slices.SortFunc(sorted, func(a, b *mgv1.CanonicalToolDefinition) int {
		return cmp.Compare(a.GetName(), b.GetName())
	})

	var b strings.Builder
	b.WriteString("## XML Tool Calling Protocol\n\n")
	b.WriteString("You have access to the tools listed below. To invoke one or more tools, emit an XML `<tool_call>` block using this exact syntax:\n\n")
	b.WriteString("<tool_call>\n<function=TOOL_NAME>\n<parameter=PARAM_NAME>VALUE</parameter>\n</function>\n</tool_call>\n\n")
	b.WriteString("Rules:\n")
	b.WriteString("1. Write raw parameter values directly inside `<parameter=NAME>...</parameter>` without JSON-escaping strings or wrapping strings in extra quotes.\n")
	b.WriteString("2. For array or object parameters (such as `edits`), write valid JSON inside `<parameter=NAME>...</parameter>`.\n")
	b.WriteString("3. After emitting `<tool_call>` block(s), STOP generating immediately and wait for the `<tool_response>` message.\n\n")
	b.WriteString("### Available Tools\n\n")
	for _, t := range sorted {
		// A Responses namespace is not callable itself; its functions are listed on their own.
		if t == nil || strings.TrimSpace(t.GetName()) == "" || t.GetKind() == mgv1.CanonicalToolKind_CANONICAL_TOOL_KIND_NAMESPACE {
			continue
		}
		b.WriteString("- `")
		b.WriteString(t.GetName())
		b.WriteString("`: ")
		b.WriteString(strings.TrimSpace(t.GetDescription()))
		if schema := strings.TrimSpace(t.GetInputSchemaJson()); schema != "" {
			b.WriteString("\n  Parameters JSON Schema: `")
			b.WriteString(schema)
			b.WriteString("`")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// FormatXMLAssistantToolUse serializes a canonical `TOOL_USE` block into `<tool_call><function=...>...</function></tool_call>`
// for endpoints operating in non-native XML tool-calling mode.
func FormatXMLAssistantToolUse(name, argsJSON string) string {
	var b strings.Builder
	b.WriteString("<tool_call>\n<function=")
	b.WriteString(name)
	b.WriteString(">\n")
	var obj map[string]any
	if json.Unmarshal([]byte(WireSafeToolArguments(argsJSON)), &obj) == nil && len(obj) > 0 {
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			b.WriteString("<parameter=")
			b.WriteString(k)
			b.WriteByte('>')
			switch val := obj[k].(type) {
			case string:
				b.WriteString(val)
			default:
				raw, _ := json.Marshal(val)
				b.Write(raw)
			}
			b.WriteString("</parameter>\n")
		}
	}
	b.WriteString("</function>\n</tool_call>")
	return b.String()
}

// FormatXMLToolResult serializes a canonical `TOOL_RESULT` block into `<tool_response>` text for non-native XML tool mode.
func FormatXMLToolResult(callID, name, output string, isError bool) string {
	status := "ok"
	if isError {
		status = "error"
	}
	return fmt.Sprintf("<tool_response call_id=%q name=%q status=%q>\n%s\n</tool_response>", callID, name, status, output)
}

// DowngradeCanonicalRequestToXMLTools rewrites a `CanonicalGenerateRequest` in-memory (on a clone, never mutating `in`)
// so that an upstream LLM endpoint without native `tools` support receives:
//  1. Zero native `Tools` (`ToolChoiceMode = NONE`),
//  2. Deterministic `RenderXMLToolSystemPrompt(in.Tools)` appended to `System`,
//  3. Historical `TOOL_USE` blocks converted to XML `<tool_call>` text in `ASSISTANT` messages and
//     historical `TOOL_RESULT` blocks converted to `<tool_response>` `USER` messages.
func DowngradeCanonicalRequestToXMLTools(in *mgv1.CanonicalGenerateRequest) *mgv1.CanonicalGenerateRequest {
	if in == nil || len(in.GetTools()) == 0 {
		return in
	}
	cp := proto.Clone(in).(*mgv1.CanonicalGenerateRequest)
	xmlContract := RenderXMLToolSystemPrompt(cp.GetTools())
	cp.System = append(cp.System, &mgv1.CanonicalContentBlock{
		Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT,
		Text: xmlContract,
	})
	cp.Tools = nil
	cp.ToolChoiceMode = mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_UNSPECIFIED
	cp.ToolChoiceName = ""
	cp.AllowedToolNames = nil
	cp.ParallelToolCalls = nil

	rewritten := make([]*mgv1.CanonicalMessage, 0, len(cp.GetMessages()))
	for _, m := range cp.GetMessages() {
		if m == nil {
			continue
		}
		if m.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_TOOL {
			var uBlocks []*mgv1.CanonicalContentBlock
			for _, b := range m.GetBlocks() {
				if b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_RESULT {
					uBlocks = append(uBlocks, &mgv1.CanonicalContentBlock{
						Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT,
						Text: FormatXMLToolResult(b.GetToolCallId(), b.GetToolName(), b.GetText(), b.GetIsError()),
					})
				} else {
					uBlocks = append(uBlocks, b)
				}
			}
			if len(uBlocks) > 0 {
				rewritten = append(rewritten, &mgv1.CanonicalMessage{
					Role:   mgv1.CanonicalRole_CANONICAL_ROLE_USER,
					Blocks: uBlocks,
				})
			}
			continue
		}
		if m.GetRole() == mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT {
			var aBlocks []*mgv1.CanonicalContentBlock
			for _, b := range m.GetBlocks() {
				if b.GetKind() == mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE {
					aBlocks = append(aBlocks, &mgv1.CanonicalContentBlock{
						Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT,
						Text: FormatXMLAssistantToolUse(b.GetToolName(), b.GetArgumentsJson()),
					})
				} else {
					aBlocks = append(aBlocks, b)
				}
			}
			m.Blocks = aBlocks
			rewritten = append(rewritten, m)
			continue
		}
		rewritten = append(rewritten, m)
	}
	cp.Messages = rewritten
	return cp
}
