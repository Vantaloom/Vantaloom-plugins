package node

import (
	"context"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect"

	loomnetv1 "vantaloom.dev/proto/gen/vantaloom/plugins/loomnet/v1"
	"vantaloom.dev/proto/gen/vantaloom/plugins/loomnet/v1/loomnetv1connect"
)

// FindSelfMachine locates this machine's node entry in a LoomNet fleet list, matching `IsSelf`, `CanonicalId`, or `selfNodeID`.
func FindSelfMachine(machines []*loomnetv1.LoomMachineNode, selfNodeID string) *loomnetv1.LoomMachineNode {
	for _, m := range machines {
		if m == nil {
			continue
		}
		if m.GetIsSelf() {
			return m
		}
		if cid := strings.TrimSpace(m.GetCanonicalId()); cid != "" && cid == selfNodeID {
			return m
		}
		if id := strings.TrimSpace(m.GetId()); id != "" && selfNodeID != "" && id == selfNodeID {
			return m
		}
	}
	return nil
}

// IndexFleetByID builds a lookup map from machine ID (indexing both `Id` and `CanonicalId`, plus `selfNodeID` for `IsSelf`)
// to its `LoomMachineNode` entry.
func IndexFleetByID(machines []*loomnetv1.LoomMachineNode, selfNodeID string) map[string]*loomnetv1.LoomMachineNode {
	out := make(map[string]*loomnetv1.LoomMachineNode, len(machines)+1)
	for _, m := range machines {
		if m == nil {
			continue
		}
		if id := NormalizeID(m.GetId()); id != "" {
			out[id] = m
		}
		if cid := strings.TrimSpace(m.GetCanonicalId()); cid != "" {
			out[cid] = m
		}
		if m.GetIsSelf() && selfNodeID != "" {
			out[selfNodeID] = m
		}
	}
	return out
}

// LooksLikeMachineNodeID reports whether s has the canonical `node-<alnum/dash>` shape rather than a human display name.
func LooksLikeMachineNodeID(s string) bool {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "node-") || len(trimmed) < 6 {
		return false
	}
	return isValidNodeID(trimmed)
}

// ResolveFleetMachine resolves `raw` (empty/"local"/selfID, canonical `node-*` ID, or unique display name) to a canonical
// node ID (`selfNodeID` for self, or the peer's `Id`). Fails fast without silent fallback if a non-node-ID display name
// cannot be resolved because `loomClient` failed or returned ambiguous matches.
func ResolveFleetMachine(
	ctx context.Context,
	loomClient loomnetv1connect.LoomNetServiceClient,
	selfNodeID string,
	raw string,
) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || IsLocal(trimmed, selfNodeID) {
		if selfNodeID != "" {
			return selfNodeID, nil
		}
		return LocalID, nil
	}
	if loomClient == nil {
		return NormalizeID(trimmed), nil
	}
	lCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	snap, err := loomClient.GetFleetSnapshot(lCtx, connect.NewRequest(&loomnetv1.GetFleetSnapshotRequest{}))
	if err != nil {
		if LooksLikeMachineNodeID(trimmed) {
			return trimmed, nil
		}
		return "", fmt.Errorf("node: cannot resolve machine name %q (loomnet fleet unavailable: %w)", trimmed, err)
	}
	machines := snap.Msg.GetSnapshot().GetMachines()
	for _, m := range machines {
		if m == nil {
			continue
		}
		if m.GetId() == trimmed || (m.GetCanonicalId() != "" && m.GetCanonicalId() == trimmed) {
			if m.GetIsSelf() || IsLocal(m.GetId(), selfNodeID) {
				if selfNodeID != "" {
					return selfNodeID, nil
				}
				return LocalID, nil
			}
			return m.GetId(), nil
		}
	}
	var matches []*loomnetv1.LoomMachineNode
	for _, m := range machines {
		if m != nil && strings.EqualFold(strings.TrimSpace(m.GetName()), trimmed) && strings.TrimSpace(m.GetId()) != "" {
			matches = append(matches, m)
		}
	}
	if len(matches) == 1 {
		if matches[0].GetIsSelf() || IsLocal(matches[0].GetId(), selfNodeID) {
			if selfNodeID != "" {
				return selfNodeID, nil
			}
			return LocalID, nil
		}
		return matches[0].GetId(), nil
	}
	if len(matches) > 1 {
		return "", fmt.Errorf("node: machine name %q is ambiguous across %d machines; specify explicit machine node_id", trimmed, len(matches))
	}
	return NormalizeID(trimmed), nil
}
