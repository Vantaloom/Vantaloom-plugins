package llmwire

import (
	"encoding/json"
	"strconv"
	"strings"
)

// ReplaceLoneUTF16Surrogates scans a JSON text or argument string for lone `\uD800`..`\uDFFF` escape
// sequences (e.g. truncated emoji `\ud83d`) and replaces only unpaired surrogates with `\ufffd`,
// preserving valid UTF-16 surrogate pairs (`\ud83d\ude00`). Prevents HTTP 400 UTF-8 rejections on
// Anthropic `/v1/messages` and strict Rust/C++ upstream validators.
func ReplaceLoneUTF16Surrogates(s string) string {
	if !strings.Contains(s, `\u`) && !strings.Contains(s, `\U`) {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	n := len(s)
	i := 0
	for i < n {
		if s[i] == '\\' {
			// Count consecutive backslashes to avoid misreading `\\ud83d`
			bsStart := i
			for i < n && s[i] == '\\' {
				i++
			}
			bsCount := i - bsStart
			if bsCount%2 == 1 && i+5 <= n && s[i] == 'u' {
				if hi, ok := parseHexUint16(s[i+1 : i+5]); ok && hi >= 0xD800 && hi <= 0xDFFF {
					// Write preceding even backslashes
					if bsCount > 1 {
						out.WriteString(s[bsStart : i-1])
					}
					if hi <= 0xDBFF && i+11 <= n && s[i+5] == '\\' && s[i+6] == 'u' {
						if lo, okLo := parseHexUint16(s[i+7 : i+11]); okLo && lo >= 0xDC00 && lo <= 0xDFFF {
							// Valid high+low surrogate pair — preserve verbatim!
							out.WriteString(s[i-1 : i+11])
							i += 11
							continue
						}
					}
					// Lone high or lone low surrogate -> replace with U+FFFD
					out.WriteString(`\ufffd`)
					i += 5
					continue
				}
			}
			out.WriteString(s[bsStart:i])
			continue
		}
		out.WriteByte(s[i])
		i++
	}
	return out.String()
}

func parseHexUint16(hex4 string) (uint16, bool) {
	if len(hex4) != 4 {
		return 0, false
	}
	v, err := strconv.ParseUint(hex4, 16, 16)
	if err != nil {
		return 0, false
	}
	return uint16(v), true
}

func stripMarkdownJSONFence(s string) string {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "```") {
		return trimmed
	}
	rest := trimmed[3:]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[nl+1:]
	}
	if end := strings.LastIndex(rest, "```"); end >= 0 {
		rest = rest[:end]
	}
	return strings.TrimSpace(rest)
}

func stripTrailingJSONCommas(s string) string {
	if !strings.Contains(s, ",") {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	inStr := false
	esc := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if inStr {
			out.WriteByte(ch)
			if esc {
				esc = false
			} else if ch == '\\' {
				esc = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			out.WriteByte(ch)
			continue
		}
		if ch == ',' {
			j := i + 1
			for j < len(s) && (s[j] == ' ' || s[j] == '\t' || s[j] == '\r' || s[j] == '\n') {
				j++
			}
			if j < len(s) && (s[j] == '}' || s[j] == ']') {
				continue
			}
		}
		out.WriteByte(ch)
	}
	return out.String()
}

func isValidJSONObject(s string) bool {
	var probe map[string]any
	return json.Unmarshal([]byte(s), &probe) == nil && probe != nil
}

// RepairToolArguments salvages common malformed JSON tool arguments emitted by third-party OpenAI-compatible
// proxies and weak models WITHOUT ever auto-closing truncated string literals (which would corrupt code edits):
//  1. Strips markdown ```json ... ``` fences.
//  2. Unwraps double-stringified JSON (`"{\"path\":\"a.go\"}"` -> `{"path":"a.go"}`).
//  3. Merges concatenated JSON objects (`{"a":1}{"b":2}` -> `{"a":1,"b":2}`).
//  4. Strips trailing commas outside string literals (`{"path":"a.go",}` -> `{"path":"a.go"}`).
//  5. Salvages a valid trailing `{...}` JSON object suffix (up to 64 `{` offsets from the end) when a broken
//     proxy prepended a partial chunk before resending the complete JSON object (`{"pa{"path":"a.go"}`).
func RepairToolArguments(raw string) string {
	trimmed := stripMarkdownJSONFence(raw)
	if trimmed == "" {
		return "{}"
	}
	if isValidJSONObject(trimmed) {
		return trimmed
	}

	// Double-stringified JSON object (`"{\"a\":1}"`)
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		var inner string
		if json.Unmarshal([]byte(trimmed), &inner) == nil {
			inner = stripMarkdownJSONFence(inner)
			if isValidJSONObject(inner) {
				return inner
			}
			trimmed = inner
		}
	}

	// Concatenated JSON objects (`{"a":1}{"b":2}`)
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	merged := make(map[string]any)
	decodedCount := 0
	for dec.More() {
		var obj map[string]any
		if err := dec.Decode(&obj); err != nil || obj == nil {
			decodedCount = 0
			break
		}
		for k, v := range obj {
			merged[k] = v
		}
		decodedCount++
	}
	if decodedCount >= 2 {
		if b, err := json.Marshal(merged); err == nil {
			return string(b)
		}
	}

	// Trailing comma cleanup (`{"a": 1, }`)
	noTrailingCommas := stripTrailingJSONCommas(trimmed)
	if noTrailingCommas != trimmed && isValidJSONObject(noTrailingCommas) {
		return noTrailingCommas
	}

	// Backward `{` suffix salvage (handles `{"path":"foo{"path":"foo.go"}` broken proxy prefixing)
	attempts := 0
	for i := len(trimmed) - 2; i > 0 && attempts < 64; i-- {
		if trimmed[i] == '{' {
			attempts++
			candidate := stripTrailingJSONCommas(strings.TrimSpace(trimmed[i:]))
			if isValidJSONObject(candidate) {
				return candidate
			}
		}
	}

	return trimmed
}

// WireSafeToolArguments guarantees that a function tool call's `arguments` / `input` string is ALWAYS
// a syntactically valid UTF-8 JSON object (`{...}`), never empty `""`, `null`, a JSON primitive, or broken JSON.
func WireSafeToolArguments(raw string) string {
	cleaned := ReplaceLoneUTF16Surrogates(strings.TrimSpace(raw))
	if cleaned == "" || cleaned == "null" {
		return "{}"
	}
	repaired := RepairToolArguments(cleaned)
	var obj map[string]json.RawMessage
	if err := json.Unmarshal([]byte(repaired), &obj); err == nil && obj != nil {
		return repaired
	}
	wrapped, _ := json.Marshal(map[string]string{
		"__invalid_arguments__": cleaned,
	})
	return string(wrapped)
}

// AccumulatedToolCall represents a single in-flight or completed tool call tracked by index.
type AccumulatedToolCall struct {
	Index             int
	ID                string
	ItemID            string
	Name              string
	IsCustomFreeform  bool
	ThoughtSignature  string
	ExtraContentJSON  string
	ArgsBuf           strings.Builder
	Completed         bool
	argumentsComplete bool
}

// Arguments returns the finalized arguments string (normalized to valid JSON object for function tools,
// or raw text for `custom` freeform tools).
func (tc *AccumulatedToolCall) Arguments() string {
	raw := tc.ArgsBuf.String()
	if tc.IsCustomFreeform {
		return ReplaceLoneUTF16Surrogates(raw)
	}
	return WireSafeToolArguments(raw)
}

// ToolCallAccumulator accumulates parallel streaming tool calls by index, supporting:
//  1. Incremental `.delta` concatenation (`MergeDelta`),
//  2. Broken proxy cumulative-prefix streaming (`{"p` -> `{"path":` -> `{"path":"a.go"}`),
//  3. Broken proxy redundant full-JSON resend after arguments already formed a complete JSON object,
//  4. Authoritative `.done` replacement (`CompleteAt`).
type ToolCallAccumulator struct {
	slots []*AccumulatedToolCall
}

func (a *ToolCallAccumulator) slot(idx int) *AccumulatedToolCall {
	if idx < 0 {
		idx = 0
	}
	for len(a.slots) <= idx {
		a.slots = append(a.slots, nil)
	}
	if a.slots[idx] == nil {
		a.slots[idx] = &AccumulatedToolCall{Index: idx}
	}
	return a.slots[idx]
}

// MergeDelta appends (or deduplicates) an incremental argument fragment at `idx`.
func (a *ToolCallAccumulator) MergeDelta(idx int, id, itemID, name, argsDelta string, isCustom bool, thoughtSig, extraJSON string) *AccumulatedToolCall {
	s := a.slot(idx)
	if id != "" {
		s.ID = id
	}
	if itemID != "" {
		s.ItemID = itemID
	}
	if name != "" {
		s.Name = name
	}
	if isCustom {
		s.IsCustomFreeform = true
	}
	if thoughtSig != "" {
		s.ThoughtSignature = thoughtSig
	}
	if extraJSON != "" {
		s.ExtraContentJSON = extraJSON
	}
	if argsDelta != "" && !s.Completed {
		if s.IsCustomFreeform {
			s.ArgsBuf.WriteString(argsDelta)
			return s
		}
		cur := s.ArgsBuf.String()
		trimmedDelta := strings.TrimSpace(argsDelta)
		// Guard 1: If we already accumulated a valid JSON object `{...}`, ignore duplicate full-object resends!
		if s.argumentsComplete && strings.HasPrefix(trimmedDelta, "{") && isValidJSONObject(trimmedDelta) {
			s.ArgsBuf.Reset()
			s.ArgsBuf.WriteString(trimmedDelta)
			return s
		}
		// Guard 2: Cumulative prefix replay (`{"p` -> `{"path":` -> `{"path":"a.go"}`)
		if len(cur) >= 2 && len(argsDelta) > len(cur) && strings.HasPrefix(argsDelta, cur) {
			s.ArgsBuf.Reset()
			s.ArgsBuf.WriteString(argsDelta)
		} else {
			s.ArgsBuf.WriteString(argsDelta)
		}
		full := strings.TrimSpace(s.ArgsBuf.String())
		s.argumentsComplete = len(full) >= 2 && full[0] == '{' && full[len(full)-1] == '}' && isValidJSONObject(full)
	}
	return s
}

// CompleteAt authoritatively replaces (never appends!) the accumulated arguments at `idx` when a
// `.done` event (`response.function_call_arguments.done` / `response.output_item.done`) arrives.
func (a *ToolCallAccumulator) CompleteAt(idx int, id, itemID, name, fullArgs string, isCustom bool) (*AccumulatedToolCall, string) {
	s := a.slot(idx)
	if id != "" {
		s.ID = id
	}
	if itemID != "" {
		s.ItemID = itemID
	}
	if name != "" {
		s.Name = name
	}
	if isCustom {
		s.IsCustomFreeform = true
	}
	alreadyLen := s.ArgsBuf.Len()
	missingSuffix := ""
	if fullArgs != "" {
		if alreadyLen == 0 {
			missingSuffix = fullArgs
		} else if strings.HasPrefix(fullArgs, s.ArgsBuf.String()) {
			missingSuffix = fullArgs[alreadyLen:]
		}
		s.ArgsBuf.Reset()
		s.ArgsBuf.WriteString(fullArgs)
	}
	s.Completed = true
	s.argumentsComplete = true
	return s, missingSuffix
}

// Items returns all accumulated tool calls in index order.
func (a *ToolCallAccumulator) Items() []*AccumulatedToolCall {
	out := make([]*AccumulatedToolCall, 0, len(a.slots))
	for _, s := range a.slots {
		if s != nil && (s.ID != "" || s.Name != "" || s.ArgsBuf.Len() > 0) {
			out = append(out, s)
		}
	}
	return out
}
