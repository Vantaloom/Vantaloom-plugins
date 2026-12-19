package acp

import (
	"bytes"
	"encoding/json"
	"strings"
)

// ContentBlock represents an ACP multimodal content block (`text`, `image`, `audio`, `resource_link`, `resource`).
type ContentBlock struct {
	Type     string          `json:"type"`
	Text     string          `json:"text,omitempty"`
	Data     string          `json:"data,omitempty"`
	MimeType string          `json:"mimeType,omitempty"`
	URI      string          `json:"uri,omitempty"`
	Name     string          `json:"name,omitempty"`
	Title    string          `json:"title,omitempty"`
	Resource json.RawMessage `json:"resource,omitempty"`
}

func TextBlock(text string) ContentBlock {
	return ContentBlock{Type: "text", Text: text}
}

// ToolCallLocation points to a 1-based line in a file.
type ToolCallLocation struct {
	Path string `json:"path"`
	Line int    `json:"line,omitempty"`
}

type DiffChangeItem struct {
	Operation string `json:"operation"` // "add" | "delete" | "modify" | "move" | "copy"
	Path      string `json:"path"`
	OldPath   string `json:"oldPath,omitempty"`
}

type DiffPatchSpec struct {
	Format string `json:"format"` // "git_patch"
	Text   string `json:"text"`
}

// ToolCallContent unifies v1 & v2 tool output items (`content`, `diff`, `terminal`, `session`).
type ToolCallContent struct {
	Type       string           `json:"type"`
	Content    *ContentBlock    `json:"content,omitempty"`
	Path       string           `json:"path,omitempty"`    // v1 diff
	OldText    *string          `json:"oldText,omitempty"` // v1 diff (nil for new file)
	NewText    string           `json:"newText,omitempty"` // v1 diff
	Changes    []DiffChangeItem `json:"changes,omitempty"` // v2 diff
	Patch      *DiffPatchSpec   `json:"patch,omitempty"`   // v2 diff
	TerminalID string           `json:"terminalId,omitempty"`
	SessionID  string           `json:"sessionId,omitempty"`
}

type PlanEntry struct {
	Content  string `json:"content"`
	Priority string `json:"priority,omitempty"` // "high" | "medium" | "low"
	Status   string `json:"status"`             // "pending" | "in_progress" | "completed"
}

// NormalizedUpdate represents a decoded `session/update` notification normalized across ACP v1, v2,
// and snake_case/camelCase field aliases (W-10).
type NormalizedUpdate struct {
	SessionID  string
	UpdateKind string // e.g. "agent_message_chunk", "agent_thought_chunk", "tool_call", "tool_call_update", "plan", "state_update", ...

	// Message / Thought chunk fields
	MessageID string
	Content   *ContentBlock

	// Tool call / update fields
	ToolCallID string
	Title      string
	HasTitle   bool
	Detail     string
	ToolKind   string // "read" | "edit" | "delete" | "move" | "search" | "execute" | "think" | "fetch" | "other"
	Status     string // "pending" | "in_progress" | "paused" | "completed" | "failed" | "cancelled"
	RawInput   json.RawMessage
	RawOutput  json.RawMessage
	ToolItems  []ToolCallContent
	Locations  []ToolCallLocation
	Meta       map[string]any

	// Plan fields
	PlanEntries []PlanEntry

	// Config options dynamically updated by the agent (`config_option_update`)
	ConfigOptions []SessionConfigOption

	// Slash commands the agent offers (`available_commands_update`); the list replaces the previous one.
	AvailableCommands []AvailableCommand

	// Usage fields
	UsedTokens uint64
	SizeTokens uint64

	// Quota update fields (`quota_update`)
	QuotaWindows     []QuotaWindow
	SubscriptionType string

	// v2 State update fields (`running` | `requires_action` | `idle`)
	SessionState string
	StopReason   string

	// The mode the agent switched itself to (`current_mode_update`, e.g. Antigravity entering plan mode).
	CurrentModeID string
}

// ParseSessionUpdate decodes a raw `session/update` JSON payload into a clean `NormalizedUpdate`.
func ParseSessionUpdate(raw json.RawMessage) (NormalizedUpdate, error) {
	var outer struct {
		SessionID   string          `json:"sessionId"`
		SessionIDSn string          `json:"session_id"`
		Update      json.RawMessage `json:"update"`
	}
	if err := json.Unmarshal(raw, &outer); err != nil {
		return NormalizedUpdate{}, err
	}
	sid := outer.SessionID
	if sid == "" {
		sid = outer.SessionIDSn
	}

	var u map[string]json.RawMessage
	if err := json.Unmarshal(outer.Update, &u); err != nil {
		return NormalizedUpdate{}, err
	}

	readStr := func(keys ...string) (string, bool) {
		for _, k := range keys {
			if b, ok := u[k]; ok && len(b) > 0 && !bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
				var s string
				if json.Unmarshal(b, &s) == nil {
					return s, true
				}
			}
		}
		return "", false
	}

	kind, _ := readStr("sessionUpdate", "session_update", "type")
	out := NormalizedUpdate{
		SessionID:  sid,
		UpdateKind: kind,
	}

	out.MessageID, _ = readStr("messageId", "message_id")
	if b, ok := u["content"]; ok && len(b) > 0 {
		trimmed := bytes.TrimSpace(b)
		if len(trimmed) > 0 && trimmed[0] == '{' {
			var cb ContentBlock
			if json.Unmarshal(trimmed, &cb) == nil {
				out.Content = &cb
			}
		} else if len(trimmed) > 0 && trimmed[0] == '[' {
			var items []ToolCallContent
			if json.Unmarshal(trimmed, &items) == nil {
				out.ToolItems = items
			}
		}
	}

	out.ToolCallID, _ = readStr("toolCallId", "tool_call_id", "id")
	if title, has := readStr("title"); has {
		out.Title = title
		out.HasTitle = true
	}
	out.Detail, _ = readStr("detail", "summary")
	out.ToolKind, _ = readStr("kind")
	out.Status, _ = readStr("status")
	out.SessionState, _ = readStr("state")
	out.StopReason, _ = readStr("stopReason", "stop_reason")
	out.CurrentModeID, _ = readStr("currentModeId", "current_mode_id")

	if b, ok := u["rawInput"]; ok {
		out.RawInput = b
	} else if b, ok := u["raw_input"]; ok {
		out.RawInput = b
	}
	if b, ok := u["rawOutput"]; ok {
		out.RawOutput = b
	} else if b, ok := u["raw_output"]; ok {
		out.RawOutput = b
	}
	if b, ok := u["locations"]; ok {
		_ = json.Unmarshal(b, &out.Locations)
	}
	if b, ok := u["entries"]; ok {
		_ = json.Unmarshal(b, &out.PlanEntries)
	}
	readUint64 := func(keys ...string) uint64 {
		for _, k := range keys {
			if b, ok := u[k]; ok && len(b) > 0 && !bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
				var v uint64
				if json.Unmarshal(b, &v) == nil && v > 0 {
					return v
				}
				var f float64
				if json.Unmarshal(b, &f) == nil && f > 0 {
					return uint64(f)
				}
			}
		}
		return 0
	}
	out.UsedTokens = readUint64("used", "usedTokens", "used_tokens", "totalTokens", "total_tokens")
	out.SizeTokens = readUint64("size", "sizeTokens", "size_tokens", "maxTokens", "max_tokens", "contextWindow", "context_window")
	if b, ok := u["usage"]; ok && len(b) > 0 {
		var nestedUsage TokenUsage
		if json.Unmarshal(b, &nestedUsage) == nil {
			if out.UsedTokens == 0 {
				if nestedUsage.TotalTokens > 0 {
					out.UsedTokens = nestedUsage.TotalTokens
				} else {
					out.UsedTokens = nestedUsage.InputTokens + nestedUsage.OutputTokens
				}
			}
		}
	}
	if b, ok := u["windows"]; ok && len(b) > 0 {
		_ = json.Unmarshal(b, &out.QuotaWindows)
	}
	out.SubscriptionType, _ = readStr("subscriptionType", "subscription_type")
	if b, ok := u["_meta"]; ok {
		_ = json.Unmarshal(b, &out.Meta)
	}
	if b, ok := u["configOptions"]; ok {
		_ = json.Unmarshal(b, &out.ConfigOptions)
	} else if b, ok := u["config_options"]; ok {
		_ = json.Unmarshal(b, &out.ConfigOptions)
	}
	if b, ok := u["availableCommands"]; ok {
		_ = json.Unmarshal(b, &out.AvailableCommands)
	} else if b, ok := u["available_commands"]; ok {
		_ = json.Unmarshal(b, &out.AvailableCommands)
	}
	return out, nil
}

// UpdateAvailableCommands is the `session/update` kind an agent uses to (re)announce its slash commands.
const UpdateAvailableCommands = "available_commands_update"

// AvailableCommand is one slash command an agent offers (ACP `available_commands_update`). The user invokes it by
// sending "/<name> <input>" as prompt text.
type AvailableCommand struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	Input       *AvailableCommandInput `json:"input,omitempty"`
	Meta        map[string]any         `json:"_meta,omitempty"`
}

// AvailableCommandInput describes the free-text argument a command takes.
type AvailableCommandInput struct {
	Hint string `json:"hint,omitempty"`
}

// AvailableCommandsUpdate builds the session/update payload announcing commands.
func AvailableCommandsUpdate(commands []AvailableCommand) map[string]any {
	if commands == nil {
		commands = []AvailableCommand{}
	}
	return map[string]any{"sessionUpdate": UpdateAvailableCommands, "availableCommands": commands}
}

// MetaParentToolCallID is the `_meta` key on a `session/update` that comes from a sub-agent running inside the
// agent process: its value is the tool call that dispatched the sub-agent. The host mirrors such updates into a
// read-only child conversation instead of the caller's own flow.
const MetaParentToolCallID = "parentToolCallId"

// MetaSubagentEnded marks, on an update tagged with MetaParentToolCallID, that the sub-agent ended: its value is how
// ("completed" | "failed" | "killed").
const MetaSubagentEnded = "vantaloom/subagentEnded"

// ParentToolCallID returns the dispatching tool call of a sub-agent's update ("" for the agent's own updates).
func (u NormalizedUpdate) ParentToolCallID() string {
	if u.Meta == nil {
		return ""
	}
	v, _ := u.Meta[MetaParentToolCallID].(string)
	return strings.TrimSpace(v)
}
