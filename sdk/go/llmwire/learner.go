package llmwire

import (
	"regexp"
	"strings"
	"sync"
)

const maxLearnedCapabilities = 512

var stripAllowlist = map[string]bool{
	"reasoning_effort":       true,
	"reasoning":              true,
	"thinking":               true,
	"output_config":          true,
	"verbosity":              true,
	"service_tier":           true,
	"prompt_cache_key":       true,
	"prompt_cache_retention": true,
	"prompt_cache_options":   true,
	"safety_identifier":      true,
	"parallel_tool_calls":    true,
	"stream_options":         true,
	"store":                  true,
	"truncation":             true,
	"temperature":            true,
	"top_p":                  true,
	"top_k":                  true,
	"frequency_penalty":      true,
	"presence_penalty":       true,
	"logprobs":               true,
	"top_logprobs":           true,
	"reasoning_split":        true,
	"reasoning_format":       true,
	"enable_thinking":        true,
	"thinking_budget":        true,
}

var unsupportedParamPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)unsupported parameter:\s*['"]?([a-zA-Z0-9_.-]+)['"]?`),
	regexp.MustCompile(`(?i)unknown (?:name|field|parameter)\s*['"]([a-zA-Z0-9_.-]+)['"]`),
	regexp.MustCompile(`(?i)extra inputs are not permitted[^\n]*['"]([a-zA-Z0-9_.-]+)['"]`),
	regexp.MustCompile(`(?i)unrecognized request argument supplied:\s*['"]?([a-zA-Z0-9_.-]+)['"]?`),
}

// LearnedQuirks captures runtime-discovered parameter/mode constraints for a `(routeKey, model)` pair.
type LearnedQuirks struct {
	StrippedParams        map[string]bool
	ThinkingModeOverride  string // "adaptive" | "enabled" | "between_tools" | ""
	EffortCeiling         string // "high" | "medium" | "low" | "omit" | ""
	RejectsReasoningInput bool
	RejectsSampling       bool
	RejectsNativeTools    bool
}

type learnedEntry struct {
	key    string
	quirks LearnedQuirks
}

// CapabilityLearner is a bounded thread-safe LRU registry that learns upstream HTTP 400 parameter/mode rejections
// per `(routeKey, model)` so inline retry heals the current call and subsequent calls succeed on the first shot.
type CapabilityLearner struct {
	mu    sync.Mutex
	order []string
	items map[string]*learnedEntry
}

// DefaultLearner is the process-wide capability learner shared within a dialect plugin process.
var DefaultLearner = NewCapabilityLearner()

func NewCapabilityLearner() *CapabilityLearner {
	return &CapabilityLearner{
		items: make(map[string]*learnedEntry),
	}
}

func learnerKey(routeKey, model string) string {
	return strings.ToLower(strings.TrimSpace(routeKey)) + "::" + strings.ToLower(strings.TrimSpace(model))
}

func (l *CapabilityLearner) getOrCreateLocked(key string) *learnedEntry {
	if ent, ok := l.items[key]; ok {
		return ent
	}
	if len(l.order) >= maxLearnedCapabilities {
		oldest := l.order[0]
		l.order = l.order[1:]
		delete(l.items, oldest)
	}
	ent := &learnedEntry{
		key: key,
		quirks: LearnedQuirks{
			StrippedParams: make(map[string]bool),
		},
	}
	l.items[key] = ent
	l.order = append(l.order, key)
	return ent
}

// Snapshot returns a copy of learned quirks for `(routeKey, model)`.
func (l *CapabilityLearner) Snapshot(routeKey, model string) LearnedQuirks {
	key := learnerKey(routeKey, model)
	l.mu.Lock()
	defer l.mu.Unlock()
	ent, ok := l.items[key]
	if !ok {
		return LearnedQuirks{}
	}
	cp := ent.quirks
	if len(ent.quirks.StrippedParams) > 0 {
		cp.StrippedParams = make(map[string]bool, len(ent.quirks.StrippedParams))
		for k, v := range ent.quirks.StrippedParams {
			cp.StrippedParams[k] = v
		}
	}
	return cp
}

// LearnFromHTTP400 inspects an HTTP 400/422 upstream error body, updates learned quirks if a known recoverable
// rejection occurred, and returns `true` if retrying immediately with the updated `Snapshot` can heal the call!
func (l *CapabilityLearner) LearnFromHTTP400(routeKey, model, errBody string) bool {
	lower := strings.ToLower(errBody)
	if lower == "" {
		return false
	}
	key := learnerKey(routeKey, model)

	l.mu.Lock()
	defer l.mu.Unlock()
	ent := l.getOrCreateLocked(key)
	changed := false

	// 1. Anthropic / compat `adaptive` <-> `enabled` / `between_tools` self-healing
	if strings.Contains(lower, "adaptive") &&
		(strings.Contains(lower, "invalid") || strings.Contains(lower, "not supported") || strings.Contains(lower, "unexpected value") || strings.Contains(lower, "input should be 'enabled'")) {
		if ent.quirks.ThinkingModeOverride != "enabled" {
			ent.quirks.ThinkingModeOverride = "enabled"
			changed = true
		}
	} else if (strings.Contains(lower, "budget_tokens") || strings.Contains(lower, "thinking.type") || strings.Contains(lower, "'enabled'")) &&
		strings.Contains(lower, "adaptive") {
		if ent.quirks.ThinkingModeOverride != "adaptive" {
			ent.quirks.ThinkingModeOverride = "adaptive"
			changed = true
		}
	} else if strings.Contains(lower, "disabled") && strings.Contains(lower, "between_tools") {
		if ent.quirks.ThinkingModeOverride != "between_tools" {
			ent.quirks.ThinkingModeOverride = "between_tools"
			changed = true
		}
	}

	// 2. Effort tier clamping (`xhigh` / `max` rejected -> clamp to `high`; `high` rejected -> `omit`)
	if strings.Contains(lower, "effort") &&
		(strings.Contains(lower, "xhigh") || strings.Contains(lower, "'max'") || strings.Contains(lower, "\"max\"") || strings.Contains(lower, "not supported")) {
		switch ent.quirks.EffortCeiling {
		case "":
			ent.quirks.EffortCeiling = "high"
			changed = true
		case "high":
			ent.quirks.EffortCeiling = "omit"
			ent.quirks.StrippedParams["reasoning_effort"] = true
			changed = true
		}
	}

	// 3. Sampling rejection (`temperature` / `top_p` / `top_k` forbidden on strict reasoning models)
	if (strings.Contains(lower, "temperature") || strings.Contains(lower, "top_p") || strings.Contains(lower, "top_k")) &&
		(strings.Contains(lower, "not supported") || strings.Contains(lower, "cannot be set") || strings.Contains(lower, "not permitted") || strings.Contains(lower, "unsupported")) {
		if !ent.quirks.RejectsSampling {
			ent.quirks.RejectsSampling = true
			ent.quirks.StrippedParams["temperature"] = true
			ent.quirks.StrippedParams["top_p"] = true
			ent.quirks.StrippedParams["top_k"] = true
			changed = true
		}
	}

	// 4. Input `reasoning_content` rejected by strict OpenAI-compat schema validator
	if strings.Contains(lower, "reasoning_content") &&
		(strings.Contains(lower, "extra inputs") || strings.Contains(lower, "unrecognized") || strings.Contains(lower, "unknown") || strings.Contains(lower, "not permitted")) {
		if !ent.quirks.RejectsReasoningInput {
			ent.quirks.RejectsReasoningInput = true
			changed = true
		}
	}

	// 4b. Upstream model/endpoint does not support native `tools` / function calling -> auto-switch to XML tool-call mode!
	if IsNativeToolsUnsupportedError(lower) && !ent.quirks.RejectsNativeTools {
		ent.quirks.RejectsNativeTools = true
		changed = true
	}

	// 5. Explicit allowlisted `Unsupported parameter: '<param>'` extraction
	for _, re := range unsupportedParamPatterns {
		matches := re.FindAllStringSubmatch(errBody, -1)
		for _, m := range matches {
			if len(m) < 2 {
				continue
			}
			param := strings.TrimSpace(m[1])
			// Take root key if dotted (e.g. `stream_options.include_usage` -> `stream_options`)
			if dot := strings.IndexByte(param, '.'); dot > 0 {
				param = param[:dot]
			}
			param = strings.ToLower(param)
			if stripAllowlist[param] && !ent.quirks.StrippedParams[param] {
				ent.quirks.StrippedParams[param] = true
				changed = true
			}
		}
	}

	return changed
}

// IsNativeToolsUnsupportedError detects HTTP 400/422 error bodies indicating an LLM endpoint or model
// does not implement native OpenAI/Anthropic `tools` / `function_call` / `tool_choice`.
func IsNativeToolsUnsupportedError(errText string) bool {
	lower := strings.ToLower(errText)
	if lower == "" {
		return false
	}
	phrases := []string{
		"does not support tools",
		"doesn't support tools",
		"do not support tools",
		"tool use is not supported",
		"tools are not supported",
		"tools is not supported",
		"tool_choice is not supported",
		"function calling is not supported",
		"does not support function calling",
		"does not support function",
		"no endpoints found that support tool use",
		"tool calling is not supported",
		"does not support tool",
		"unsupported parameter: 'tools'",
		"unsupported parameter: \"tools\"",
		"unknown field \"tools\"",
		"unknown parameter 'tools'",
		"extra inputs are not permitted: 'tools'",
	}
	for _, p := range phrases {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}
