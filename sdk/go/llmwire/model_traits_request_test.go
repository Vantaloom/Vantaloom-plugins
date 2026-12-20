package llmwire

import (
	"testing"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

func text(s string) *mgv1.CanonicalContentBlock {
	return &mgv1.CanonicalContentBlock{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TEXT, Text: s}
}

// G3: what the catalog says a model does not accept is reshaped before the first request, without losing content.
func TestAdaptRequestToModelTraits(t *testing.T) {
	in := &mgv1.CanonicalGenerateRequest{
		System: []*mgv1.CanonicalContentBlock{text("be brief")},
		Messages: []*mgv1.CanonicalMessage{
			{Role: mgv1.CanonicalRole_CANONICAL_ROLE_USER, Blocks: []*mgv1.CanonicalContentBlock{text("hi")}},
			{Role: mgv1.CanonicalRole_CANONICAL_ROLE_DEVELOPER, Blocks: []*mgv1.CanonicalContentBlock{text("note")}},
			{Role: mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT, Prefill: true, Blocks: []*mgv1.CanonicalContentBlock{text("{")}},
		},
		ToolChoiceMode: mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_NAMED,
		ToolChoiceName: "search",
	}
	if got := AdaptRequestToModelTraits(in, &mgv1.UpstreamModelTraits{}); got != in {
		t.Fatal("no trait: the request is used as it is")
	}

	out := AdaptRequestToModelTraits(in, &mgv1.UpstreamModelTraits{RejectsSystemMessages: true, RejectsAssistantPrefill: true, RejectsForcedToolUse: true})
	if len(out.GetSystem()) != 0 || len(out.GetMessages()) != 2 {
		t.Fatalf("system folded, prefill dropped: %+v", out)
	}
	first := out.GetMessages()[0]
	if first.GetBlocks()[0].GetText() != "be brief" || first.GetBlocks()[1].GetText() != "hi" {
		t.Fatalf("the system prompt opens the first user message: %+v", first.GetBlocks())
	}
	if out.GetMessages()[1].GetRole() != mgv1.CanonicalRole_CANONICAL_ROLE_USER {
		t.Fatal("a developer message becomes a user message")
	}
	if out.GetToolChoiceMode() != mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_AUTO || out.GetToolChoiceName() != "" {
		t.Fatalf("forced tool use becomes auto: %v %q", out.GetToolChoiceMode(), out.GetToolChoiceName())
	}
	if len(in.GetSystem()) != 1 || len(in.GetMessages()) != 3 {
		t.Fatal("the caller's request is not changed")
	}

	noChoice := AdaptRequestToModelTraits(in, &mgv1.UpstreamModelTraits{RejectsToolChoice: true})
	if noChoice.GetToolChoiceMode() != mgv1.ToolChoiceMode_TOOL_CHOICE_MODE_UNSPECIFIED || noChoice.GetToolChoiceName() != "" {
		t.Fatal("no tool_choice at all")
	}

	toolEnd := &mgv1.CanonicalGenerateRequest{Messages: []*mgv1.CanonicalMessage{
		{Role: mgv1.CanonicalRole_CANONICAL_ROLE_ASSISTANT, Blocks: []*mgv1.CanonicalContentBlock{{Kind: mgv1.CanonicalBlockKind_CANONICAL_BLOCK_KIND_TOOL_USE, ToolName: "x"}}},
	}}
	if got := AdaptRequestToModelTraits(toolEnd, &mgv1.UpstreamModelTraits{RejectsAssistantPrefill: true}); got != toolEnd {
		t.Fatal("an assistant tool call is not a prefill")
	}
}
