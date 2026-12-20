package llmwire

import (
	"testing"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

func TestModelTraitsMergeIntoLearnedQuirks(t *testing.T) {
	learned := LearnedQuirks{StrippedParams: map[string]bool{"store": true}, ThinkingModeOverride: "enabled"}
	got := learned.WithModelTraits(&mgv1.UpstreamModelTraits{
		RejectsSampling: true, RejectsNativeTools: true, RejectsParallelToolCalls: true, ThinkingStyle: "adaptive",
	})
	for _, p := range []string{"store", "temperature", "top_p", "top_k", "parallel_tool_calls"} {
		if !got.StrippedParams[p] {
			t.Fatalf("%s must be stripped: %v", p, got.StrippedParams)
		}
	}
	if !got.RejectsSampling || !got.RejectsNativeTools {
		t.Fatalf("flags not carried: %+v", got)
	}
	if got.ThinkingModeOverride != "enabled" {
		t.Fatalf("what the upstream itself rejected wins over the catalog: %q", got.ThinkingModeOverride)
	}
	if learned.StrippedParams["temperature"] {
		t.Fatal("the learned snapshot must not be mutated")
	}
	if q := (LearnedQuirks{}).WithModelTraits(&mgv1.UpstreamModelTraits{ThinkingStyle: "adaptive"}); q.ThinkingModeOverride != "adaptive" {
		t.Fatalf("catalog thinking style = %q", q.ThinkingModeOverride)
	}
	if q := (LearnedQuirks{}).WithModelTraits(nil); q.RejectsSampling || len(q.StrippedParams) != 0 {
		t.Fatalf("no traits: %+v", q)
	}
}
