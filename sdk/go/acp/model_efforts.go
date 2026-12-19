package acp

import (
	"slices"
	"strings"
)

// L87: each model's thinking-effort levels come from the agent itself. Two ways an agent reports them:
//
//   - per model choice, in the choice's `_meta[MetaModelEfforts]` — Vantaloom's own bridges (Codex `model/list`,
//     Claude Code `initialize`) know every model's levels at once and put them there;
//   - ACP's thinking-effort config option (category `thought_level`): its choices are the CURRENT model's levels only
//     (Antigravity); a client learns another model's levels by switching to it.

// MetaModelEfforts is the `_meta` key of a model choice that carries the model's levels:
// `{"levels": ["low", …], "default": "medium"}` — levels lowest first, as the agent names them; `levels: []` = the model
// has no levels; no "default" = the agent does not say which one it uses.
const MetaModelEfforts = "vantaloom/efforts"

// ModelEffortsMeta builds a model choice's `_meta` from the levels its agent reported (nil / empty = no levels). A
// default that is not one of the levels is left out.
func ModelEffortsMeta(levels []string, defaultLevel string) map[string]any {
	clean := cleanEffortLevels(levels)
	entry := map[string]any{"levels": clean}
	if d := strings.TrimSpace(defaultLevel); d != "" && slices.Contains(clean, d) {
		entry["default"] = d
	}
	return map[string]any{MetaModelEfforts: entry}
}

// ChoiceEfforts reads a model choice's MetaModelEfforts; ok = the choice carries it.
func ChoiceEfforts(ch SessionConfigChoice) (levels []string, defaultLevel string, ok bool) {
	return modelEffortsFromMeta(ch.Meta)
}

// modelEffortsFromMeta reads MetaModelEfforts; ok = the choice carries it.
func modelEffortsFromMeta(meta map[string]any) (levels []string, defaultLevel string, ok bool) {
	entry, isMap := meta[MetaModelEfforts].(map[string]any)
	if !isMap {
		return nil, "", false
	}
	switch raw := entry["levels"].(type) {
	case []any:
		for _, v := range raw {
			if s, isStr := v.(string); isStr {
				levels = append(levels, s)
			}
		}
	case []string:
		levels = raw
	}
	levels = cleanEffortLevels(levels)
	if d, isStr := entry["default"].(string); isStr && slices.Contains(levels, strings.TrimSpace(d)) {
		defaultLevel = strings.TrimSpace(d)
	}
	return levels, defaultLevel, true
}

func cleanEffortLevels(levels []string) []string {
	out := make([]string, 0, len(levels))
	for _, l := range levels {
		if l = strings.TrimSpace(l); l != "" && !slices.Contains(out, l) {
			out = append(out, l)
		}
	}
	return out
}

// Choices returns a select option's values with ACP select groups (`{group, name, options}`) flattened.
func (o SessionConfigOption) Choices() []SessionConfigChoice {
	var out []SessionConfigChoice
	for _, ch := range o.Options {
		if strings.TrimSpace(ch.Value) == "" && len(ch.Options) > 0 {
			out = append(out, ch.Options...)
			continue
		}
		out = append(out, ch)
	}
	return out
}

// CurrentString is a select option's current value ("" for none or a non-string value).
func (o SessionConfigOption) CurrentString() string {
	if s, ok := o.CurrentValue.(string); ok {
		return strings.TrimSpace(s)
	}
	if s, ok := o.SelectedVal.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func isSelectOption(o SessionConfigOption) bool {
	t := strings.ToLower(strings.TrimSpace(o.Type))
	return t == "" || t == "select"
}

// ModelConfigOption is the session's model selector: the first option of category `model`, or with id `model`.
func ModelConfigOption(opts []SessionConfigOption) *SessionConfigOption {
	for i := range opts {
		if strings.EqualFold(strings.TrimSpace(opts[i].Category), "model") || strings.EqualFold(strings.TrimSpace(opts[i].ID), "model") {
			return &opts[i]
		}
	}
	return nil
}

// effortOptionIDs are the ids a thinking-effort option goes by when it has no `thought_level` category.
var effortOptionIDs = []string{"thought_level", "thinking_level", "effort", "reasoning_effort"}

// EffortConfigOption is the session's thinking-effort selector: the first select option of category `thought_level`,
// else the first select option with one of effortOptionIDs.
func EffortConfigOption(opts []SessionConfigOption) *SessionConfigOption {
	for i := range opts {
		if isSelectOption(opts[i]) && strings.EqualFold(strings.TrimSpace(opts[i].Category), "thought_level") {
			return &opts[i]
		}
	}
	for i := range opts {
		if isSelectOption(opts[i]) && slices.Contains(effortOptionIDs, strings.ToLower(strings.TrimSpace(opts[i].ID))) {
			return &opts[i]
		}
	}
	return nil
}

// currentEffortChoices: the thinking-effort option's values (the current model's levels) and current value; ok =
// the snapshot has such an option.
func currentEffortChoices(opts []SessionConfigOption) (levels []string, current string, ok bool) {
	opt := EffortConfigOption(opts)
	if opt == nil {
		return nil, "", false
	}
	for _, ch := range opt.Choices() {
		levels = append(levels, ch.Value)
	}
	return cleanEffortLevels(levels), opt.CurrentString(), true
}

// CurrentModelEfforts reads a config snapshot for its current model and that model's levels: model = the model
// option's current value; ok = the snapshot has a thinking-effort option (levels are its values, current its current
// value). No thinking-effort option: ok = false.
func CurrentModelEfforts(opts []SessionConfigOption) (model string, levels []string, current string, ok bool) {
	if mo := ModelConfigOption(opts); mo != nil {
		model = mo.CurrentString()
	}
	levels, current, ok = currentEffortChoices(opts)
	return model, levels, current, ok
}
