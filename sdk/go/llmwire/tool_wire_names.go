package llmwire

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

// Tools as an upstream without Responses namespaces or freeform (`custom`) tools sees them (chat completions,
// Anthropic). Namespace members go by `namespace__name`; a custom tool is a function taking `{"input": string}`, its
// grammar appended to the description. The gateway turns the calls back (namespace + original name, custom input).

const (
	namespacedToolSeparator = "__"
	maxWireToolNameLen      = 64
)

// FlattenToolName is the name a namespace member goes by upstream: `ns__name`, cut to 64 characters with a hash suffix
// when longer. Deterministic, so a history call gets the same name as the tool.
func FlattenToolName(namespace, name string) string {
	if namespace == "" {
		return name
	}
	full := namespace + namespacedToolSeparator + name
	if len(full) <= maxWireToolNameLen {
		return full
	}
	sum := sha256.Sum256([]byte(full))
	suffix := "_" + hex.EncodeToString(sum[:])[:8]
	return full[:maxWireToolNameLen-len(suffix)] + suffix
}

// CustomToolInputSchema is the function schema a freeform tool is wrapped in.
const CustomToolInputSchema = `{"type":"object","properties":{"input":{"type":"string","description":"The complete raw input for this tool, exactly in the format described above."}},"required":["input"],"additionalProperties":false}`

// CustomToolDescription is a freeform tool's description with its input format (grammar / regex) appended, so a model
// that only gets the wrapper function still knows what to write.
func CustomToolDescription(description, formatJSON string) string {
	desc := strings.TrimSpace(description)
	var f struct {
		Type       string `json:"type"`
		Syntax     string `json:"syntax"`
		Definition string `json:"definition"`
	}
	if strings.TrimSpace(formatJSON) == "" || json.Unmarshal([]byte(formatJSON), &f) != nil || f.Type != "grammar" || f.Definition == "" {
		return desc + "\n\nPut the tool's raw input text in `input`."
	}
	return fmt.Sprintf("%s\n\nPut the tool's raw input in `input`. It must follow this %s grammar:\n```\n%s\n```", desc, f.Syntax, f.Definition)
}

// WrapCustomToolInput is the wrapper function's arguments for a freeform input.
func WrapCustomToolInput(input string) string {
	raw, _ := json.Marshal(map[string]string{"input": input})
	return string(raw)
}

// UnwrapCustomToolInput reads the freeform input back from the wrapper function's arguments.
func UnwrapCustomToolInput(args string) (string, error) {
	var v struct {
		Input *string `json:"input"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(args)), &v); err != nil {
		return "", err
	}
	if v.Input == nil {
		return "", fmt.Errorf("arguments have no string `input`")
	}
	return *v.Input, nil
}

// UnsupportedToolError: a hosted tool the target protocol has no counterpart for. Reported (which tool, which protocol)
// instead of dropped, so the client knows why the request fails.
func UnsupportedToolError(t *mgv1.CanonicalToolDefinition, targetProtocol string) error {
	kind := strings.ToLower(strings.TrimPrefix(t.GetKind().String(), "CANONICAL_TOOL_KIND_"))
	name := t.GetName()
	var raw struct {
		Type string `json:"type"`
	}
	if t.GetRawToolJson() != "" && json.Unmarshal([]byte(t.GetRawToolJson()), &raw) == nil && raw.Type != "" {
		kind = raw.Type
	}
	if name == "" || name == kind {
		return fmt.Errorf("工具 `%s` 在 %s 里没有对应，这条路由转不了 / tool `%s` has no counterpart in %s", kind, targetProtocol, kind, targetProtocol)
	}
	return fmt.Errorf("工具 `%s`（%s）在 %s 里没有对应，这条路由转不了 / tool `%s` (%s) has no counterpart in %s", name, kind, targetProtocol, name, kind, targetProtocol)
}

// ErrRemoteCompactionUnsupported: the client asked the upstream to compact the conversation (Codex
// `compaction_trigger`), which only a Responses upstream can do.
var ErrRemoteCompactionUnsupported = fmt.Errorf("这条路由的上游不支持远程压缩（compaction_trigger）/ this route's upstream cannot compact remotely (compaction_trigger)")

// CheckStatelessUpstream: a chat / Anthropic upstream keeps no responses, so a request that chains onto a stored one
// (Responses previous_response_id / conversation) cannot be served — reported instead of silently losing the context
// the client left out (L76 §4 #30).
func CheckStatelessUpstream(req *mgv1.CanonicalGenerateRequest, targetProtocol string) error {
	if id := strings.TrimSpace(req.GetPreviousResponseId()); id != "" {
		return fmt.Errorf("这条路由的上游（%s）不保存会话，不能用 previous_response_id %q，请发完整对话 / "+
			"this route's upstream (%s) keeps no responses; previous_response_id %q cannot be used, send the full conversation",
			targetProtocol, id, targetProtocol, id)
	}
	if id := strings.TrimSpace(req.GetConversationId()); id != "" {
		return fmt.Errorf("这条路由的上游（%s）不保存会话，不能用 conversation %q / this route's upstream (%s) keeps no conversations; conversation %q cannot be used",
			targetProtocol, id, targetProtocol, id)
	}
	return nil
}

// WireTool is what a wire name stands for.
type WireTool struct {
	Namespace string
	Name      string
	Custom    bool
}

// isCallableTool: a tool the model calls by name (function or freeform), as opposed to a hosted / namespace entry.
func isCallableTool(t *mgv1.CanonicalToolDefinition) bool {
	switch t.GetKind() {
	case mgv1.CanonicalToolKind_CANONICAL_TOOL_KIND_UNSPECIFIED, mgv1.CanonicalToolKind_CANONICAL_TOOL_KIND_FUNCTION,
		mgv1.CanonicalToolKind_CANONICAL_TOOL_KIND_CUSTOM:
		return strings.TrimSpace(t.GetName()) != ""
	}
	return false
}

// WireToolNames maps every callable tool's upstream name to the tool it stands for. Two tools ending up with the same
// name (a namespace member flattened onto a top-level tool or onto another member) is an error, not a guess.
func WireToolNames(tools []*mgv1.CanonicalToolDefinition) (map[string]WireTool, error) {
	out := make(map[string]WireTool)
	for _, t := range tools {
		if !isCallableTool(t) {
			continue
		}
		wire := FlattenToolName(t.GetNamespace(), t.GetName())
		wt := WireTool{Namespace: t.GetNamespace(), Name: t.GetName(), Custom: t.GetKind() == mgv1.CanonicalToolKind_CANONICAL_TOOL_KIND_CUSTOM}
		if prev, dup := out[wire]; dup {
			if prev == wt {
				continue
			}
			return nil, fmt.Errorf("工具名冲突：上游看到的 `%s` 同时是 %s 和 %s / tool name collision: upstream name `%s` is both %s and %s",
				wire, describeWireTool(prev), describeWireTool(wt), wire, describeWireTool(prev), describeWireTool(wt))
		}
		out[wire] = wt
	}
	return out, nil
}

func describeWireTool(w WireTool) string {
	if w.Namespace != "" {
		return "`" + w.Namespace + "." + w.Name + "`"
	}
	return "`" + w.Name + "`"
}

// ToolRestoreMap is how the gateway gives a call from an upstream without namespaces / custom tools its real identity
// back: by its wire name, and by a member's bare name when that is unambiguous (the XML tool downgrade lists members by
// bare name).
func ToolRestoreMap(tools []*mgv1.CanonicalToolDefinition) map[string]WireTool {
	wire, err := WireToolNames(tools)
	if err != nil {
		return nil
	}
	out := make(map[string]WireTool, len(wire))
	bareCount := make(map[string]int)
	for _, wt := range wire {
		bareCount[wt.Name]++
	}
	keys := make([]string, 0, len(wire))
	for k := range wire {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		wt := wire[k]
		if wt.Namespace == "" && !wt.Custom {
			continue // a plain function comes back as itself
		}
		out[k] = wt
		if wt.Namespace != "" && bareCount[wt.Name] == 1 {
			if _, taken := wire[wt.Name]; !taken {
				out[wt.Name] = wt
			}
		}
	}
	return out
}
