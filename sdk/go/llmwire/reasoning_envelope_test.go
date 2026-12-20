package llmwire

import "testing"

func TestReasoningEnvelopeRoundTrip(t *testing.T) {
	in := ReasoningEnvelope{Thinking: "思考 text", Signature: "sig==", Dialect: "anthropic-v1", Route: "r1"}
	sealed := SealReasoning(in)
	out, ok := OpenReasoning(sealed)
	if !ok || out != in {
		t.Fatalf("round trip: %v %+v", ok, out)
	}
	for _, s := range []string{"gAAAAABopenai", "", "vtl1.!!!", "vtl1." + "e30"} { // e30 = {} (no dialect)
		if _, ok := OpenReasoning(s); ok {
			t.Fatalf("%q must not open as an envelope", s)
		}
	}
	if NeedsReasoningEnvelope("openai-responses", "x", "") || NeedsReasoningEnvelope("openai-v1", "", "") || !NeedsReasoningEnvelope("anthropic-v1", "sig", "") {
		t.Fatal("NeedsReasoningEnvelope")
	}
}
