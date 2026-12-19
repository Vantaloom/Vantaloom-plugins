package llmwire

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

// RecoveredToolCall represents a structured tool invocation recovered from XML or text output
// when a model/endpoint lacks native function calling or leaks tool markup into assistant text.
type RecoveredToolCall struct {
	ID            string
	Name          string
	ArgumentsJSON string
}

var (
	qwenFnStartRe     = regexp.MustCompile(`(?i)<function\s*=\s*([a-zA-Z0-9_.:-]+)\s*>`)
	qwenParamTagRe    = regexp.MustCompile(`(?i)<parameter\s*=\s*([a-zA-Z0-9_.:-]+)\s*>`)
	antmlInvokeBlock  = regexp.MustCompile(`(?is)<(?:antml:)?invoke\s+name\s*=\s*["']([a-zA-Z0-9_.:-]+)["']\s*>(.*?)</(?:antml:)?invoke>`)
	antmlParamTagRe   = regexp.MustCompile(`(?i)<(?:antml:)?parameter\s+name\s*=\s*["']([a-zA-Z0-9_.:-]+)["']\s*>`)
	deepseekCallBlock = regexp.MustCompile(`(?s)(?:<｜tool▁call▁begin｜>|<\|\s*tool_call_begin\s*\|>)\s*(?:function\s*(?:<｜tool▁sep｜>|<\|\s*tool_sep\s*\|>)\s*)?([a-zA-Z0-9_.:-]+)\s*(.*?)(?:<｜tool▁call▁end｜>|<\|\s*tool_call_end\s*\|>)`)
	fencedToolCallRe  = regexp.MustCompile("(?is)```(?:tool_call|function_call|tool_use)\\s*\\n(.*?)```")
	emptyXMLFenceRe   = regexp.MustCompile("(?is)```(?:xml)?\\s*```")
)

// parseQwenFunctionBlocks extracts `<function=NAME><parameter=K>V</parameter>...</function>` calls.
// Critically, each `<parameter=K>` value is read up to the next `<parameter=` tag or `</function>` (stripping the
// trailing `</parameter>`), so editing source code that literally contains `</parameter>` NEVER truncates the value!
func parseQwenFunctionBlocks(segment string, propTypes map[string]schemaPropMap) ([]RecoveredToolCall, bool) {
	var calls []RecoveredToolCall
	pos := 0
	matchedAny := false
	for pos < len(segment) {
		loc := qwenFnStartRe.FindStringSubmatchIndex(segment[pos:])
		if loc == nil {
			break
		}
		fnName := strings.TrimSpace(segment[pos+loc[2] : pos+loc[3]])
		bodyStart := pos + loc[1]
		endRel := strings.Index(strings.ToLower(segment[bodyStart:]), "</function>")
		var body string
		if endRel >= 0 {
			body = segment[bodyStart : bodyStart+endRel]
			pos = bodyStart + endRel + len("</function>")
		} else {
			body = segment[bodyStart:]
			pos = len(segment)
		}
		matchedAny = true

		argsMap := make(map[string]any)
		pMatches := qwenParamTagRe.FindAllStringSubmatchIndex(body, -1)
		schemaForTool := propTypes[fnName]
		for i, pm := range pMatches {
			pKey := strings.TrimSpace(body[pm[2]:pm[3]])
			valStart := pm[1]
			valEnd := len(body)
			if i+1 < len(pMatches) {
				valEnd = pMatches[i+1][0]
			}
			rawSegment := body[valStart:valEnd]
			// Strip the LAST `</parameter>` before the next `<parameter=` or `</function>`, preserving any inner `</parameter>` literals!
			lowerSeg := strings.ToLower(rawSegment)
			if closeIdx := strings.LastIndex(lowerSeg, "</parameter>"); closeIdx >= 0 {
				rawSegment = rawSegment[:closeIdx]
			}
			cleanVal := stripSingleOuterNewline(rawSegment)
			expectedType := ""
			if schemaForTool != nil {
				expectedType = schemaForTool[pKey]
			}
			argsMap[pKey] = coerceXMLParamValue(cleanVal, expectedType)
		}
		if len(pMatches) == 0 {
			// Check if model wrote JSON directly inside `<function=NAME>{...}</function>`
			trimmedBody := stripMarkdownJSONFence(body)
			if strings.HasPrefix(trimmedBody, "{") && isValidJSONObject(trimmedBody) {
				calls = append(calls, RecoveredToolCall{
					Name:          fnName,
					ArgumentsJSON: trimmedBody,
				})
				continue
			}
		}
		argsBytes, _ := marshalJSONNoEscape(argsMap)
		calls = append(calls, RecoveredToolCall{
			Name:          fnName,
			ArgumentsJSON: string(argsBytes),
		})
	}
	return calls, matchedAny
}

func parseHermesJSONToolCalls(inner string) []RecoveredToolCall {
	cleaned := stripMarkdownJSONFence(inner)
	if cleaned == "" {
		return nil
	}
	parseOneObj := func(m map[string]any) (RecoveredToolCall, bool) {
		name, _ := m["name"].(string)
		if name == "" {
			if fnObj, ok := m["function"].(map[string]any); ok {
				name, _ = fnObj["name"].(string)
				if m["arguments"] == nil && fnObj["arguments"] != nil {
					m["arguments"] = fnObj["arguments"]
				}
			}
		}
		name = strings.TrimSpace(name)
		if name == "" {
			return RecoveredToolCall{}, false
		}
		rawArgs := m["arguments"]
		if rawArgs == nil {
			rawArgs = m["parameters"]
		}
		if rawArgs == nil {
			rawArgs = m["input"]
		}
		argsJSON := "{}"
		switch v := rawArgs.(type) {
		case string:
			argsJSON = WireSafeToolArguments(v)
		case map[string]any:
			if b, err := marshalJSONNoEscape(v); err == nil {
				argsJSON = string(b)
			}
		case nil:
			argsJSON = "{}"
		default:
			if b, err := json.Marshal(v); err == nil {
				argsJSON = WireSafeToolArguments(string(b))
			}
		}
		id, _ := m["id"].(string)
		return RecoveredToolCall{ID: id, Name: name, ArgumentsJSON: argsJSON}, true
	}

	if strings.HasPrefix(cleaned, "[") {
		var arr []map[string]any
		if json.Unmarshal([]byte(cleaned), &arr) == nil {
			var out []RecoveredToolCall
			for _, item := range arr {
				if tc, ok := parseOneObj(item); ok {
					out = append(out, tc)
				}
			}
			return out
		}
	}

	var single map[string]any
	repaired := RepairToolArguments(cleaned)
	if json.Unmarshal([]byte(repaired), &single) == nil && single != nil {
		if tc, ok := parseOneObj(single); ok {
			return []RecoveredToolCall{tc}
		}
	}
	return nil
}

func parseAntmlInvokeCalls(segment string, propTypes map[string]schemaPropMap) []RecoveredToolCall {
	matches := antmlInvokeBlock.FindAllStringSubmatch(segment, -1)
	if len(matches) == 0 {
		return nil
	}
	var calls []RecoveredToolCall
	for _, m := range matches {
		fnName := strings.TrimSpace(m[1])
		body := m[2]
		argsMap := make(map[string]any)
		pMatches := antmlParamTagRe.FindAllStringSubmatchIndex(body, -1)
		schemaForTool := propTypes[fnName]
		for i, pm := range pMatches {
			pKey := strings.TrimSpace(body[pm[2]:pm[3]])
			valStart := pm[1]
			valEnd := len(body)
			if i+1 < len(pMatches) {
				valEnd = pMatches[i+1][0]
			}
			rawSeg := body[valStart:valEnd]
			lowerSeg := strings.ToLower(rawSeg)
			if idx := strings.LastIndex(lowerSeg, "</antml:parameter>"); idx >= 0 {
				rawSeg = rawSeg[:idx]
			} else if idx := strings.LastIndex(lowerSeg, "</parameter>"); idx >= 0 {
				rawSeg = rawSeg[:idx]
			}
			cleanVal := stripSingleOuterNewline(rawSeg)
			expectedType := ""
			if schemaForTool != nil {
				expectedType = schemaForTool[pKey]
			}
			argsMap[pKey] = coerceXMLParamValue(cleanVal, expectedType)
		}
		argsBytes, _ := marshalJSONNoEscape(argsMap)
		calls = append(calls, RecoveredToolCall{
			Name:          fnName,
			ArgumentsJSON: string(argsBytes),
		})
	}
	return calls
}

// isInsideSafeCodeFence checks whether `idx` falls inside an ordinary markdown code block
// (excluding ```tool_call / ```function_call / ```xml containing `<tool_call>`), so documentation examples
// inside regular code fences aren't accidentally executed as tool calls.
func isInsideSafeCodeFence(text string, idx int) bool {
	fenceCount := 0
	pos := 0
	for pos < len(text) && pos <= idx {
		next := strings.Index(text[pos:], "```")
		if next < 0 || pos+next > idx {
			break
		}
		fenceStart := pos + next
		rest := text[fenceStart+3:]
		langEnd := strings.IndexAny(rest, " \t\r\n")
		lang := rest
		if langEnd >= 0 {
			lang = rest[:langEnd]
		}
		lang = strings.ToLower(strings.TrimSpace(lang))
		if fenceCount%2 == 0 {
			// Opening fence: if it's explicitly a tool_call/xml fence at the end of response, do NOT mask it!
			if lang == "tool_call" || lang == "function_call" || lang == "tool_use" || lang == "xml" {
				return false
			}
		}
		fenceCount++
		pos = fenceStart + 3
	}
	return fenceCount%2 == 1
}

// RecoverTextToolCalls extracts structured tool calls from assistant text across all 5 non-native / leaked formats
// (`<tool_call><function=...>`, `<tool_call>{...}</tool_call>`, `<function_calls><invoke ...>`, DeepSeek `<｜tool▁calls▁begin｜>`,
// and ```` ```tool_call ````), normalizes weak-model tool/parameter aliases against `tools`, and returns the cleaned
// user-visible text with all tool markup stripped.
func RecoverTextToolCalls(text string, tools []*mgv1.CanonicalToolDefinition) (string, []RecoveredToolCall) {
	if text == "" || (!strings.Contains(text, "<") && !strings.Contains(text, "```")) {
		return text, nil
	}
	propTypes, _ := parseToolSchemaTypes(tools)
	var recovered []RecoveredToolCall
	cleaned := text

	var removeSpans []cutSpan

	// 1. `<tool_call>...</tool_call>` blocks (handles BOTH Qwen `<function=NAME>` and Hermes JSON `{"name":...}`)
	searchPos := 0
	for searchPos < len(cleaned) {
		lower := strings.ToLower(cleaned[searchPos:])
		openRel := strings.Index(lower, "<tool_call>")
		if openRel < 0 {
			break
		}
		absOpen := searchPos + openRel
		if isInsideSafeCodeFence(cleaned, absOpen) {
			searchPos = absOpen + len("<tool_call>")
			continue
		}
		innerStart := absOpen + len("<tool_call>")
		closeRel := strings.Index(strings.ToLower(cleaned[innerStart:]), "</tool_call>")
		var inner string
		var absEnd int
		if closeRel >= 0 {
			inner = cleaned[innerStart : innerStart+closeRel]
			absEnd = innerStart + closeRel + len("</tool_call>")
		} else {
			// Unclosed trailing `<tool_call>` at end of generation
			inner = cleaned[innerStart:]
			absEnd = len(cleaned)
		}
		if qCalls, ok := parseQwenFunctionBlocks(inner, propTypes); ok && len(qCalls) > 0 {
			recovered = append(recovered, qCalls...)
			removeSpans = append(removeSpans, cutSpan{absOpen, absEnd})
		} else if hCalls := parseHermesJSONToolCalls(inner); len(hCalls) > 0 {
			recovered = append(recovered, hCalls...)
			removeSpans = append(removeSpans, cutSpan{absOpen, absEnd})
		} else if aCalls := parseAntmlInvokeCalls(inner, propTypes); len(aCalls) > 0 {
			recovered = append(recovered, aCalls...)
			removeSpans = append(removeSpans, cutSpan{absOpen, absEnd})
		}
		searchPos = absEnd
	}
	cleaned = cutSpans(cleaned, removeSpans)
	removeSpans = removeSpans[:0]

	// 2. Bare `<function=NAME>...</function>` blocks (models omitting outer `<tool_call>` wrapper)
	searchPos = 0
	for searchPos < len(cleaned) {
		loc := qwenFnStartRe.FindStringIndex(cleaned[searchPos:])
		if loc == nil {
			break
		}
		absOpen := searchPos + loc[0]
		if isInsideSafeCodeFence(cleaned, absOpen) {
			searchPos = searchPos + loc[1]
			continue
		}
		closeRel := strings.Index(strings.ToLower(cleaned[absOpen:]), "</function>")
		if closeRel < 0 {
			break
		}
		absEnd := absOpen + closeRel + len("</function>")
		if qCalls, ok := parseQwenFunctionBlocks(cleaned[absOpen:absEnd], propTypes); ok && len(qCalls) > 0 {
			recovered = append(recovered, qCalls...)
			removeSpans = append(removeSpans, cutSpan{absOpen, absEnd})
		}
		searchPos = absEnd
	}
	cleaned = cutSpans(cleaned, removeSpans)
	removeSpans = removeSpans[:0]

	// 3. Anthropic / GLM / MiniMax `<function_calls>...</function_calls>` (or `<antml:function_calls>`)
	for _, pair := range []struct{ open, close string }{
		{"<antml:function_calls>", "</antml:function_calls>"},
		{"<function_calls>", "</function_calls>"},
	} {
		searchPos = 0
		for searchPos < len(cleaned) {
			openRel := strings.Index(strings.ToLower(cleaned[searchPos:]), pair.open)
			if openRel < 0 {
				break
			}
			absOpen := searchPos + openRel
			if isInsideSafeCodeFence(cleaned, absOpen) {
				searchPos = absOpen + len(pair.open)
				continue
			}
			innerStart := absOpen + len(pair.open)
			closeRel := strings.Index(strings.ToLower(cleaned[innerStart:]), pair.close)
			var inner string
			var absEnd int
			if closeRel >= 0 {
				inner = cleaned[innerStart : innerStart+closeRel]
				absEnd = innerStart + closeRel + len(pair.close)
			} else {
				inner = cleaned[innerStart:]
				absEnd = len(cleaned)
			}
			if aCalls := parseAntmlInvokeCalls(inner, propTypes); len(aCalls) > 0 {
				recovered = append(recovered, aCalls...)
				removeSpans = append(removeSpans, cutSpan{absOpen, absEnd})
			}
			searchPos = absEnd
		}
		cleaned = cutSpans(cleaned, removeSpans)
		removeSpans = removeSpans[:0]
	}

	// 4. DeepSeek raw token leak (`<｜tool▁calls▁begin｜>...<｜tool▁calls▁end｜>` or `<|tool_calls_begin|>...`)
	for _, pair := range []struct{ open, close string }{
		{"<｜tool▁calls▁begin｜>", "<｜tool▁calls▁end｜>"},
		{"<|tool_calls_begin|>", "<|tool_calls_end|>"},
	} {
		for {
			openIdx := strings.Index(cleaned, pair.open)
			if openIdx < 0 {
				break
			}
			closeIdx := strings.Index(cleaned[openIdx:], pair.close)
			endIdx := len(cleaned)
			if closeIdx >= 0 {
				endIdx = openIdx + closeIdx + len(pair.close)
			}
			block := cleaned[openIdx:endIdx]
			matches := deepseekCallBlock.FindAllStringSubmatch(block, -1)
			for _, m := range matches {
				fnName := strings.TrimSpace(m[1])
				argsRaw := stripMarkdownJSONFence(m[2])
				recovered = append(recovered, RecoveredToolCall{
					Name:          fnName,
					ArgumentsJSON: WireSafeToolArguments(argsRaw),
				})
			}
			cleaned = cleaned[:openIdx] + cleaned[endIdx:]
		}
	}

	// 5. Markdown fenced ```` ```tool_call ... ``` ````
	fencedLocs := fencedToolCallRe.FindAllStringSubmatchIndex(cleaned, -1)
	for _, loc := range fencedLocs {
		inner := cleaned[loc[2]:loc[3]]
		if hCalls := parseHermesJSONToolCalls(inner); len(hCalls) > 0 {
			recovered = append(recovered, hCalls...)
			removeSpans = append(removeSpans, cutSpan{loc[0], loc[1]})
		} else if qCalls, ok := parseQwenFunctionBlocks(inner, propTypes); ok && len(qCalls) > 0 {
			recovered = append(recovered, qCalls...)
			removeSpans = append(removeSpans, cutSpan{loc[0], loc[1]})
		}
	}
	cleaned = cutSpans(cleaned, removeSpans)

	// Normalize tool/parameter aliases and assign deterministic IDs
	for i := range recovered {
		normName, normArgs := NormalizeWeakModelToolCall(recovered[i].Name, recovered[i].ArgumentsJSON, tools)
		recovered[i].Name = normName
		recovered[i].ArgumentsJSON = normArgs
		if strings.TrimSpace(recovered[i].ID) == "" {
			recovered[i].ID = fmt.Sprintf("call_xml_%d", i+1)
		}
	}
	if len(recovered) > 0 {
		// Also strip optional ` ```xml ... ``` ` empty shell left behind if model wrapped `<tool_call>` in ```xml
		cleaned = stripEmptyXMLCodeFences(cleaned)
		cleaned = strings.TrimRight(cleaned, " \t\r\n")
	}
	return cleaned, recovered
}

func stripEmptyXMLCodeFences(s string) string {
	return emptyXMLFenceRe.ReplaceAllString(s, "")
}

type cutSpan struct{ start, end int }

func cutSpans(s string, spans []cutSpan) string {
	if len(spans) == 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	cursor := 0
	for _, sp := range spans {
		if sp.start > cursor {
			b.WriteString(s[cursor:sp.start])
		}
		if sp.end > cursor {
			cursor = sp.end
		}
	}
	if cursor < len(s) {
		b.WriteString(s[cursor:])
	}
	return b.String()
}
