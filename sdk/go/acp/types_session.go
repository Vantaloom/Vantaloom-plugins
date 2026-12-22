package acp

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
)

// SystemPromptSpec represents `session/new.systemPrompt` (`append` or `replace`).
type SystemPromptSpec struct {
	Mode    string `json:"mode"` // "append" (universal safe default) | "replace"
	Content string `json:"content"`
}

type SessionNewParams struct {
	Cwd                   string            `json:"cwd"`
	AdditionalDirectories []string          `json:"additionalDirectories,omitempty"`
	McpServers            []McpServerSpec   `json:"mcpServers"`
	SystemPrompt          *SystemPromptSpec `json:"systemPrompt,omitempty"`
	Meta                  map[string]any    `json:"_meta,omitempty"`
}

type SessionConfigChoice struct {
	Value       string `json:"value"`
	Name        string `json:"name,omitempty"`
	Label       string `json:"label,omitempty"`
	Description string `json:"description,omitempty"`
	// Meta: the choice's own `_meta` (MetaModelEfforts on a model choice, model_efforts.go).
	Meta map[string]any `json:"_meta,omitempty"`
	// Group / Options: an ACP select group (`{group, name, options}`) in place of a value; SessionConfigOption.Choices
	// flattens them.
	Group   string                `json:"group,omitempty"`
	Options []SessionConfigChoice `json:"options,omitempty"`
}

type SessionConfigOption struct {
	ID           string                `json:"id"`
	Name         string                `json:"name,omitempty"`
	Label        string                `json:"label,omitempty"`
	Category     string                `json:"category,omitempty"`
	Type         string                `json:"type,omitempty"` // "select" | "boolean"
	CurrentValue any                   `json:"currentValue,omitempty"`
	SelectedVal  any                   `json:"selected_value,omitempty"` // W-10 snake_case compat
	Options      []SessionConfigChoice `json:"options,omitempty"`
}

type SessionNewResult struct {
	SessionID     string                `json:"sessionId"`
	ConfigOptions []SessionConfigOption `json:"configOptions,omitempty"`
	Modes         json.RawMessage       `json:"modes,omitempty"`
	Models        json.RawMessage       `json:"models,omitempty"`
}

type SessionLoadParams struct {
	SessionID  string          `json:"sessionId"`
	Cwd        string          `json:"cwd"`
	McpServers []McpServerSpec `json:"mcpServers"`
}

type SessionResumeParams struct {
	SessionID  string          `json:"sessionId"`
	Cwd        string          `json:"cwd"`
	McpServers []McpServerSpec `json:"mcpServers"`
}

type SessionForkParams struct {
	SessionID  string          `json:"sessionId"`
	Cwd        string          `json:"cwd"`
	CursorID   string          `json:"cursorId,omitempty"`
	McpServers []McpServerSpec `json:"mcpServers"`
}

type SessionCloseParams struct {
	SessionID string `json:"sessionId"`
}

type SessionCancelParams struct {
	SessionID string `json:"sessionId"`
}

type SessionSteerParams struct {
	SessionID string         `json:"sessionId"`
	Prompt    []ContentBlock `json:"prompt"`
}

type SessionSteerResult struct {
	Steered bool `json:"steered"`
}

// SessionRollbackParams asks a live ACP agent to natively roll back its in-memory/on-disk session context
// to the specified round boundary without restarting the process.
type SessionRollbackParams struct {
	SessionID       string   `json:"sessionId"`
	RoundID         string   `json:"roundId"`
	Inclusive       bool     `json:"inclusive"`
	RemainingRounds int      `json:"remainingRounds"`
	DroppedTurns    int      `json:"droppedTurns"`
	KeptRoundIDs    []string `json:"keptRoundIds,omitempty"`
}

type SessionRollbackResult struct {
	Handled bool `json:"handled"`
}

type SessionSetModeParams struct {
	SessionID string `json:"sessionId"`
	ModeID    string `json:"modeId"`
}

type SessionSetConfigOptionParams struct {
	SessionID string `json:"sessionId"`
	ConfigID  string `json:"configId"`
	Value     any    `json:"value"`
}

type SessionPromptParams struct {
	SessionID string         `json:"sessionId"`
	Prompt    []ContentBlock `json:"prompt"`
	Meta      map[string]any `json:"_meta,omitempty"`
}

type TokenUsage struct {
	InputTokens       uint64 `json:"inputTokens,omitempty"`
	OutputTokens      uint64 `json:"outputTokens,omitempty"`
	CachedReadTokens  uint64 `json:"cachedReadTokens,omitempty"`
	CachedWriteTokens uint64 `json:"cachedWriteTokens,omitempty"`
	TotalTokens       uint64 `json:"totalTokens,omitempty"`
}

type SessionPromptResult struct {
	StopReason    string      `json:"stopReason,omitempty"`    // v1 blocking result
	MessageID     string      `json:"messageId,omitempty"`     // v2 non-blocking result
	UserMessageID string      `json:"userMessageId,omitempty"` // v1 optional echo
	Usage         *TokenUsage `json:"usage,omitempty"`
}

// ContextSegment represents a single measured breakdown bucket of a session's context occupancy.
type ContextSegment struct {
	Key    string `json:"key"`
	Label  string `json:"label,omitempty"`
	Tokens uint64 `json:"tokens"`
}

// SessionCompactParams requests native context compaction on an active ACP session.
type SessionCompactParams struct {
	SessionID    string `json:"sessionId"`
	Instructions string `json:"instructions,omitempty"`
}

// SessionCompactResult summarizes the outcome of a native `session/compact` invocation.
type SessionCompactResult struct {
	Compacted           bool   `json:"compacted"`
	PreTokens           uint64 `json:"preTokens,omitempty"`
	PostTokens          uint64 `json:"postTokens,omitempty"`
	ContextWindowTokens uint64 `json:"contextWindowTokens,omitempty"`
	SummaryMessage      string `json:"summaryMessage,omitempty"`
}

// QuotaWindow represents one normalized official subscription rate-limit bucket (e.g. 5h, 7d, Fable, Opus, Gemini).
type QuotaWindow struct {
	Key                string  `json:"key"`
	Label              string  `json:"label"`
	UsedPercent        float64 `json:"usedPercent"`
	ResetsAtUnixMs     int64   `json:"resetsAtUnixMs,omitempty"`
	WindowDurationMins uint32  `json:"windowDurationMins,omitempty"`
	Status             string  `json:"status,omitempty"`
}

// SessionQuotaParams queries official subscription quota strictly via the running agent subprocess.
type SessionQuotaParams struct {
	SessionID string `json:"sessionId,omitempty"`
}

// SessionQuotaResult returns normalized subscription quota windows reported by the agent subprocess.
type SessionQuotaResult struct {
	SubscriptionType string        `json:"subscriptionType,omitempty"`
	Windows          []QuotaWindow `json:"windows"`
	FetchedAtUnixMs  int64         `json:"fetchedAtUnixMs"`
}

// DiscoveredModel represents a model entry dynamically reported by an ACP agent itself
// (via `session/new` `configOptions` / `models` or `session/update` `config_option_update`).
type DiscoveredModel struct {
	ID          string
	Label       string
	Description string
	IsDefault   bool
	// L87: the model's thinking-effort levels as the agent names them, lowest first, and its default level ("" = the
	// agent did not say). EffortsReported: the agent said which levels this model has (Efforts empty = none); false =
	// unknown, the client may only guess.
	Efforts         []string
	DefaultEffort   string
	EffortsReported bool
}

// ExtractDiscoveredModels parses models reported dynamically by an ACP agent in the `SessionNewResult` of a fresh
// `session/new` (the thinking-effort option's current value is the agent's default for the current model).
func ExtractDiscoveredModels(res SessionNewResult) []DiscoveredModel {
	return ExtractSessionModels(res, true)
}

// ExtractSessionModels parses the models of a session/new (fresh = true) or session/resume / session/load result (fresh
// = false: the effort option's current value is the resumed session's own choice, not a default).
func ExtractSessionModels(res SessionNewResult, fresh bool) []DiscoveredModel {
	if fromCfg := ModelsFromConfigOptions(res.ConfigOptions, fresh); len(fromCfg) > 0 {
		return fromCfg
	}
	trimmed := bytes.TrimSpace(res.Models)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil
	}

	var obj struct {
		CurrentModelID  string `json:"currentModelId"`
		CurrentSnake    string `json:"current_model_id"`
		AvailableModels []struct {
			ModelID     string `json:"modelId"`
			ModelSnake  string `json:"model_id"`
			ID          string `json:"id"`
			Name        string `json:"name"`
			Label       string `json:"label"`
			Description string `json:"description"`
		} `json:"availableModels"`
		AvailableSnake []struct {
			ModelID     string `json:"modelId"`
			ModelSnake  string `json:"model_id"`
			ID          string `json:"id"`
			Name        string `json:"name"`
			Label       string `json:"label"`
			Description string `json:"description"`
		} `json:"available_models"`
	}
	if json.Unmarshal(trimmed, &obj) == nil {
		cur := strings.TrimSpace(obj.CurrentModelID)
		if cur == "" {
			cur = strings.TrimSpace(obj.CurrentSnake)
		}
		list := obj.AvailableModels
		if len(list) == 0 {
			list = obj.AvailableSnake
		}
		var out []DiscoveredModel
		seen := make(map[string]struct{})
		for _, m := range list {
			id := strings.TrimSpace(m.ModelID)
			if id == "" {
				id = strings.TrimSpace(m.ModelSnake)
			}
			if id == "" {
				id = strings.TrimSpace(m.ID)
			}
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			lbl := strings.TrimSpace(m.Name)
			if lbl == "" {
				lbl = strings.TrimSpace(m.Label)
			}
			if lbl == "" {
				lbl = id
			}
			out = append(out, DiscoveredModel{
				ID:          id,
				Label:       lbl,
				Description: strings.TrimSpace(m.Description),
				IsDefault:   cur != "" && id == cur,
			})
		}
		if len(out) > 0 {
			return out
		}
	}

	var arr []struct {
		ModelID     string `json:"modelId"`
		ID          string `json:"id"`
		Value       string `json:"value"`
		Name        string `json:"name"`
		Label       string `json:"label"`
		Description string `json:"description"`
		IsDefault   bool   `json:"isDefault"`
	}
	if json.Unmarshal(trimmed, &arr) == nil && len(arr) > 0 {
		var out []DiscoveredModel
		seen := make(map[string]struct{})
		for _, m := range arr {
			id := strings.TrimSpace(m.ModelID)
			if id == "" {
				id = strings.TrimSpace(m.ID)
			}
			if id == "" {
				id = strings.TrimSpace(m.Value)
			}
			if id == "" {
				continue
			}
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			lbl := strings.TrimSpace(m.Name)
			if lbl == "" {
				lbl = strings.TrimSpace(m.Label)
			}
			if lbl == "" {
				lbl = id
			}
			out = append(out, DiscoveredModel{
				ID:          id,
				Label:       lbl,
				Description: strings.TrimSpace(m.Description),
				IsDefault:   m.IsDefault,
			})
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// ExtractDiscoveredModelsFromConfigOptions extracts model options from a mid-session ACP `SessionConfigOption[]`
// snapshot (`config_option_update`, a `session/set_config_option` reply): the effort option's current value is the
// session's choice, so it is not taken as the model's default.
func ExtractDiscoveredModelsFromConfigOptions(opts []SessionConfigOption) []DiscoveredModel {
	return ModelsFromConfigOptions(opts, false)
}

// ModelsFromConfigOptions lists the model option's choices with their thinking-effort levels: a choice's own
// MetaModelEfforts, else — for the current model only — the thinking-effort option (model_efforts.go).
// currentEffortIsDefault: the snapshot is a fresh session's (or the one right after the probe switched to the model),
// so that option's current value is the model's default level.
func ModelsFromConfigOptions(opts []SessionConfigOption, currentEffortIsDefault bool) []DiscoveredModel {
	opt := ModelConfigOption(opts)
	if opt == nil {
		return nil
	}
	cur := opt.CurrentString()
	curLevels, curValue, hasEffortOpt := currentEffortChoices(opts)
	var out []DiscoveredModel
	seen := make(map[string]struct{})
	for _, ch := range opt.Choices() {
		val := strings.TrimSpace(ch.Value)
		if val == "" {
			continue
		}
		if _, dup := seen[val]; dup {
			continue
		}
		seen[val] = struct{}{}
		lbl := strings.TrimSpace(ch.Name)
		if lbl == "" {
			lbl = strings.TrimSpace(ch.Label)
		}
		if lbl == "" {
			lbl = val
		}
		m := DiscoveredModel{
			ID:          val,
			Label:       lbl,
			Description: strings.TrimSpace(ch.Description),
			IsDefault:   cur != "" && val == cur,
		}
		if levels, def, ok := modelEffortsFromMeta(ch.Meta); ok {
			m.Efforts, m.DefaultEffort, m.EffortsReported = levels, def, true
		} else if hasEffortOpt && val == cur {
			m.Efforts, m.EffortsReported = curLevels, true
			if currentEffortIsDefault && slices.Contains(curLevels, curValue) {
				m.DefaultEffort = curValue
			}
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
