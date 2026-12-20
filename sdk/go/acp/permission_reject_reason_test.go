package acp

import (
	"encoding/json"
	"testing"
)

// L75: the host's reject reason rides in the answer's _meta and survives the wire; an agent declares it takes it.
func TestRejectReasonRoundTrip(t *testing.T) {
	raw, err := json.Marshal(RejectWithReason("reject_once", "  [REJECTED] 危险反思后认为不应该执行：会删库  "))
	if err != nil {
		t.Fatal(err)
	}
	var back RequestPermissionResult
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back.Outcome.Outcome != "selected" || back.Outcome.OptionID != "reject_once" || back.RejectReason() != "[REJECTED] 危险反思后认为不应该执行：会删库" {
		t.Fatalf("round trip: %s → %+v", raw, back)
	}
	if plain := RejectWithReason("reject_once", " "); plain.Meta != nil || plain.RejectReason() != "" {
		t.Fatalf("no reason: %+v", plain)
	}
	if AgentTakesRejectReason(nil) || AgentTakesRejectReason(&AgentCapabilities{}) ||
		!AgentTakesRejectReason(&AgentCapabilities{Meta: map[string]any{AgentMetaPermissionRejectReason: true}}) {
		t.Fatal("capability")
	}
}
