package loomwire

import (
	"crypto/rand"
	"testing"
	"time"

	loomnetv1 "vantaloom.dev/proto/gen/vantaloom/plugins/loomnet/v1"
)

func mustTestIdentity(t *testing.T, nodeID string) *Identity {
	t.Helper()
	seed := make([]byte, 32)
	if _, err := rand.Read(seed); err != nil {
		t.Fatal(err)
	}
	id, err := IdentityFromSeed(seed, nodeID, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSignedNodeCardAndTopologyAntiSpoofing(t *testing.T) {
	idA := mustTestIdentity(t, "node-a")
	idB := mustTestIdentity(t, "node-b")
	idC := mustTestIdentity(t, "node-c")
	now := time.Now().UnixMilli()

	cardA, err := idA.SignNodeCard("node-a", "Box A", "win", "windows/amd64", now)
	if err != nil {
		t.Fatal(err)
	}
	cardB, err := idB.SignNodeCard("node-b", "Box B", "linux", "linux/amd64", now)
	if err != nil {
		t.Fatal(err)
	}
	cardC, err := idC.SignNodeCard("node-c", "Box C", "mac", "darwin/arm64", now)
	if err != nil {
		t.Fatal(err)
	}

	if err := cardA.Verify(); err != nil {
		t.Fatalf("cardA verify: %v", err)
	}
	// Tampering SPKI or NodeID MUST fail verification!
	forged := cardC
	forged.NodeID = "node-a"
	if err := forged.Verify(); err == nil {
		t.Fatal("expected forged NodeID on SignedNodeCard to fail verification")
	}

	adB, err := idB.SignTopologyAd(cardB, []TopologyNeighbor{
		{NodeID: "node-a", SPKI: idA.SPKIFingerprint, Transport: "lan", RTTMs: 2},
		{NodeID: "node-c", SPKI: idC.SPKIFingerprint, Transport: "p2p", RTTMs: 18},
	}, []SignedNodeCard{cardC}, 1, now)
	if err != nil {
		t.Fatal(err)
	}

	rbA := NewRouteBook()
	if err := rbA.IngestTopologyAd(adB, 60_000, now); err != nil {
		t.Fatalf("IngestTopologyAd: %v", err)
	}

	paths := rbA.ComputeMultiHopPaths("node-a", "Box A", map[string]uint32{"node-b": 3}, nil, 60_000, now)
	cPaths := paths["node-c"]
	if len(cPaths) != 1 {
		t.Fatalf("expected 1 multi-hop path A->B->C, got %d", len(cPaths))
	}
	if cPaths[0].FirstHopID != "node-b" || cPaths[0].TotalRTTMs != 21 {
		t.Fatalf("unexpected multi-hop path: %+v", cPaths[0])
	}
	if cPaths[0].TargetCard.SPKI != idC.SPKIFingerprint {
		t.Fatalf("target SPKI mismatch: got %s, want %s", cPaths[0].TargetCard.SPKI, idC.SPKIFingerprint)
	}

	// Isolating intermediate node B must suppress A->B->C transitive paths immediately.
	isolatedPaths := rbA.ComputeMultiHopPaths("node-a", "Box A", map[string]uint32{"node-b": 3}, map[string]bool{"node-b": true}, 60_000, now)
	if len(isolatedPaths["node-c"]) != 0 {
		t.Fatalf("expected isolated bridge B to block A->B->C path, got %+v", isolatedPaths["node-c"])
	}
}

func TestRouteBookLearnedScoringFailoverAndManualPreference(t *testing.T) {
	rb := NewRouteBook()
	now := time.Now().UnixMilli()

	rb.RecordSample("node-c", "lan", true, 4, 0, 0, now)
	rb.RecordSample("node-c", "p2p", true, 22, 0, 0, now)
	rb.RecordSample("node-c", "via:node-b", true, 35, 0, 0, now)

	candidates := []RouteInput{
		{RouteID: "via:node-b", ProviderPluginID: "builtin.loomnet", Transport: loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_MESH, HopNodeIDs: []string{"node-a", "node-b", "node-c"}, Reachable: true, InstantRTTMs: 35},
		{RouteID: "p2p", ProviderPluginID: "builtin.loomnet-p2p", Transport: loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_P2P, HopNodeIDs: []string{"node-a", "node-c"}, Reachable: true, InstantRTTMs: 22},
		{RouteID: "lan", ProviderPluginID: "builtin.loomnet-lan", Transport: loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_LAN, HopNodeIDs: []string{"node-a", "node-c"}, Reachable: true, InstantRTTMs: 4},
	}

	// 1. Default auto selects lowest cost route ("lan")
	ranked, active := rb.RankRoutes("node-c", candidates, now)
	if active != "lan" || len(ranked) != 3 || !ranked[0].Active {
		t.Fatalf("expected auto winner 'lan', got active=%s ranked=%+v", active, ranked)
	}

	// 2. Manual preference override pins "p2p" first while keeping "lan" and "via:node-b" as ordered fallbacks
	rb.SetPreference("node-c", "p2p")
	rankedPref, activePref := rb.RankRoutes("node-c", candidates, now)
	if activePref != "p2p" || rankedPref[1].RouteId != "lan" {
		t.Fatalf("expected manual preference 'p2p' active, got active=%s second=%s", activePref, rankedPref[1].RouteId)
	}

	// 3. Reset to auto; inject repeated failures on "lan" -> learned penalty automatically fails over to "p2p"!
	rb.SetPreference("node-c", "auto")
	rb.RecordSample("node-c", "lan", false, 0, 0, 0, now+100)
	_, activeAfterFail := rb.RankRoutes("node-c", candidates, now+100)
	if activeAfterFail != "p2p" {
		t.Fatalf("expected failure penalty on 'lan' to fail over to 'p2p', got %s", activeAfterFail)
	}
}
