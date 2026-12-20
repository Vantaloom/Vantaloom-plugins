package adapterkit

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
	"vantaloom.dev/sdk/go/llmwire"
)

// B1: the direct endpoint's display value is the user's URL in the shape the adapter declares (no vendor names in
// the host or the SDK).
func TestDescribeShowsTheDirectURLInTheAdaptersShape(t *testing.T) {
	for _, c := range []struct {
		shape llmwire.CLIURLShape
		want  string
	}{
		{llmwire.CLIURLVersioned, "https://relay.example.com/v1"},
		{llmwire.CLIURLHostRoot, "https://relay.example.com"},
	} {
		h := NewHandler(Spec{
			RuntimeID:      "x",
			DirectURLShape: c.shape,
			CandidateBins:  []string{"vantaloom-test-no-such-program"},
		})
		res, err := h.DescribeAdapter(context.Background(), connect.NewRequest(&acphostv1.DescribeAdapterRequest{
			UserOverride: &acphostv1.RuntimeOverrideConfig{RuntimeId: "x", DirectBaseUrl: "https://relay.example.com/v1/"},
		}))
		if err != nil || res.Msg.GetRuntime().GetDirectNormalizedUrl() != c.want {
			t.Fatalf("shape %d: %q %v", c.shape, res.Msg.GetRuntime().GetDirectNormalizedUrl(), err)
		}
	}
}
