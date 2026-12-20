package acp

import (
	"encoding/json"
	"slices"
	"testing"
)

// agySessionNew is shaped like agy 1.5.x's `session/new` reply (L87 做法): models are families in an `id: "model"`
// select (here grouped), the thinking level is a `thought_level`-category select holding the CURRENT family's levels.
const agySessionNew = `{
  "sessionId": "s1",
  "configOptions": [
    {"id": "mode", "name": "Mode", "category": "mode", "type": "select", "currentValue": "default",
     "options": [{"value": "default", "name": "Default"}]},
    {"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": "gemini-4-neon",
     "options": [
       {"group": "gemini", "name": "Gemini", "options": [
         {"value": "gemini-4-neon", "name": "Gemini 4 Neon"},
         {"value": "gemini-4-carbon", "name": "Gemini 4 Carbon"}
       ]},
       {"group": "claude", "name": "Claude", "options": [
         {"value": "claude-opus-5-5", "name": "Claude Opus 5.5"}
       ]}
     ]},
    {"id": "thinking_level", "name": "Thinking Level", "category": "thought_level", "type": "select", "currentValue": "high",
     "options": [{"value": "low", "name": "Low"}, {"value": "medium", "name": "Medium"},
                 {"value": "high", "name": "High"}, {"value": "xhigh", "name": "XHigh"}]}
  ]
}`

func TestModelsFromConfigOptions_AgyThoughtLevelIsTheCurrentModelsLevels(t *testing.T) {
	var res SessionNewResult
	if err := json.Unmarshal([]byte(agySessionNew), &res); err != nil {
		t.Fatal(err)
	}
	fresh := ExtractDiscoveredModels(res)
	if len(fresh) != 3 || fresh[0].ID != "gemini-4-neon" || fresh[1].ID != "gemini-4-carbon" || fresh[2].ID != "claude-opus-5-5" {
		t.Fatalf("grouped model choices are flattened in order: %+v", fresh)
	}
	neon := fresh[0]
	if !neon.IsDefault || !neon.EffortsReported || !slices.Equal(neon.Efforts, []string{"low", "medium", "high", "xhigh"}) || neon.DefaultEffort != "high" {
		t.Fatalf("a fresh session's thought_level option is the current model's levels and default: %+v", neon)
	}
	for _, m := range fresh[1:] {
		if m.EffortsReported || len(m.Efforts) > 0 || m.DefaultEffort != "" {
			t.Fatalf("the option says nothing about models that are not current: %+v", m)
		}
	}

	resumed := ExtractSessionModels(res, false)
	if !resumed[0].EffortsReported || len(resumed[0].Efforts) != 4 || resumed[0].DefaultEffort != "" {
		t.Fatalf("a resumed session's current level is its own choice, not a default: %+v", resumed[0])
	}
	mid := ExtractDiscoveredModelsFromConfigOptions(res.ConfigOptions)
	if mid[0].DefaultEffort != "" || !mid[0].EffortsReported {
		t.Fatalf("a mid-session snapshot gives levels but no default: %+v", mid[0])
	}
}

func TestModelsFromConfigOptions_BridgeMetaCarriesEveryModelsLevels(t *testing.T) {
	opt := SessionConfigOption{
		ID: "model", Name: "Model", Category: "model", Type: "select", CurrentValue: "gpt-5.5",
		Options: []SessionConfigChoice{
			{Value: "gpt-5.5", Name: "GPT-5.5", Meta: ModelEffortsMeta([]string{"none", "low", "medium", "high", "xhigh"}, "medium")},
			{Value: "gpt-5.5-mini", Name: "mini", Meta: ModelEffortsMeta([]string{"low", "high"}, "max")},
			{Value: "plain", Name: "Plain", Meta: ModelEffortsMeta(nil, "")},
			{Value: "unknown", Name: "Unknown"},
		},
	}
	raw, err := json.Marshal(SessionNewResult{SessionID: "s", ConfigOptions: []SessionConfigOption{opt}})
	if err != nil {
		t.Fatal(err)
	}
	var wire SessionNewResult
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	got := ExtractDiscoveredModels(wire)
	if len(got) != 4 {
		t.Fatalf("models: %+v", got)
	}
	if !got[0].EffortsReported || !slices.Equal(got[0].Efforts, []string{"none", "low", "medium", "high", "xhigh"}) || got[0].DefaultEffort != "medium" {
		t.Fatalf("levels and default ride the choice's _meta over the wire: %+v", got[0])
	}
	if !got[1].EffortsReported || got[1].DefaultEffort != "" {
		t.Fatalf("a default that is not one of the levels is dropped: %+v", got[1])
	}
	if !got[2].EffortsReported || len(got[2].Efforts) != 0 {
		t.Fatalf("levels: [] = reported, no levels: %+v", got[2])
	}
	if got[3].EffortsReported {
		t.Fatalf("no _meta and not current = unknown: %+v", got[3])
	}
}

func TestEffortConfigOption_CategoryFirstThenKnownIDs(t *testing.T) {
	opts := []SessionConfigOption{
		{ID: "effort", Type: "select", Options: []SessionConfigChoice{{Value: "a"}}},
		{ID: "effortLevel", Category: "thought_level", Type: "select", Options: []SessionConfigChoice{{Value: "b"}}},
	}
	if got := EffortConfigOption(opts); got == nil || got.ID != "effortLevel" {
		t.Fatalf("the thought_level category wins over a known id: %+v", got)
	}
	if got := EffortConfigOption(opts[:1]); got == nil || got.ID != "effort" {
		t.Fatalf("without the category a known id is used: %+v", got)
	}
	boolOpt := []SessionConfigOption{{ID: "thought_level", Type: "boolean", CurrentValue: true}}
	if got := EffortConfigOption(boolOpt); got != nil {
		t.Fatalf("only select options carry levels: %+v", got)
	}
	model, levels, cur, ok := CurrentModelEfforts([]SessionConfigOption{
		{ID: "m", Category: "model", CurrentValue: "x"},
		{ID: "t", Category: "thought_level", CurrentValue: "b", Options: []SessionConfigChoice{{Value: "a"}, {Value: "b"}, {Value: "a"}}},
	})
	if model != "x" || !slices.Equal(levels, []string{"a", "b"}) || cur != "b" || !ok {
		t.Fatalf("CurrentModelEfforts = %q %v %q %v", model, levels, cur, ok)
	}
	if _, _, _, ok := CurrentModelEfforts([]SessionConfigOption{{ID: "model", CurrentValue: "x"}}); ok {
		t.Fatal("no effort option = not reported")
	}
}
