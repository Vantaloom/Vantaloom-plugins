package loomwire

import (
	"fmt"
	"slices"
	"strings"
)

const maxFutureClockSkewMs int64 = 30_000

// PinTrustedPeer records an authoritative local `nodeID <-> spki` binding so gossip advertisements
// can never shadow or spoof an existing paired machine's `NodeID` or `SPKI`.
func (rb *RouteBook) PinTrustedPeer(nodeID, spki string) {
	id := strings.TrimSpace(nodeID)
	spkiLower := strings.ToLower(strings.TrimSpace(spki))
	if id == "" || len(spkiLower) != 64 {
		return
	}
	rb.mu.Lock()
	defer rb.mu.Unlock()
	rb.pinnedSPKI[id] = spkiLower
	rb.spkis[spkiLower] = id
	if c, ok := rb.cards[id]; ok && !strings.EqualFold(c.SPKI, spkiLower) {
		delete(rb.spkis, strings.ToLower(c.SPKI))
		delete(rb.cards, id)
	}
}

// UnpinTrustedPeer removes a local `nodeID` pin and purges any cached topology advertisements/cards for `nodeID`.
func (rb *RouteBook) UnpinTrustedPeer(nodeID string) {
	id := strings.TrimSpace(nodeID)
	if id == "" {
		return
	}
	rb.mu.Lock()
	defer rb.mu.Unlock()
	if spki, ok := rb.pinnedSPKI[id]; ok {
		delete(rb.pinnedSPKI, id)
		delete(rb.spkis, spki)
	}
	rb.purgeNodeLocked(id)
}

// PurgeNeighborState evicts cached topology advertisements from `nodeID` (used when a peer is isolated or removed)
// and prunes any unpinned transitive `SignedNodeCard`s no longer referenced by remaining active advertisements.
func (rb *RouteBook) PurgeNeighborState(nodeID string) {
	id := strings.TrimSpace(nodeID)
	if id == "" {
		return
	}
	rb.mu.Lock()
	defer rb.mu.Unlock()
	delete(rb.ads, id)
	rb.pruneOrphanCardsLocked()
}

func (rb *RouteBook) purgeNodeLocked(id string) {
	delete(rb.ads, id)
	if c, ok := rb.cards[id]; ok {
		delete(rb.spkis, strings.ToLower(c.SPKI))
		delete(rb.cards, id)
	}
	rb.pruneOrphanCardsLocked()
}

func (rb *RouteBook) pruneOrphanCardsLocked() {
	referenced := make(map[string]bool, len(rb.pinnedSPKI)+len(rb.ads)*2)
	for id := range rb.pinnedSPKI {
		referenced[id] = true
	}
	for originID, ad := range rb.ads {
		referenced[originID] = true
		for _, nb := range ad.Neighbors {
			referenced[strings.TrimSpace(nb.NodeID)] = true
		}
		for _, kc := range ad.KnownCards {
			referenced[strings.TrimSpace(kc.NodeID)] = true
		}
	}
	for id, c := range rb.cards {
		if !referenced[id] {
			delete(rb.spkis, strings.ToLower(c.SPKI))
			delete(rb.cards, id)
		}
	}
}

// IngestTopologyAd verifies and stores a neighbor's Ed25519-signed link-state advertisement, enforcing SPKI<->NodeID immutability.
func (rb *RouteBook) IngestTopologyAd(ad SignedTopologyAd, maxAgeMs int64, nowMs int64) error {
	if err := ad.Verify(); err != nil {
		return err
	}
	if ad.TimestampUnixMs > nowMs+maxFutureClockSkewMs {
		return fmt.Errorf("loomwire: topology ad timestamp %d skewed in future (now=%d)", ad.TimestampUnixMs, nowMs)
	}
	if maxAgeMs > 0 && nowMs-ad.TimestampUnixMs > maxAgeMs {
		return nil
	}
	rb.mu.Lock()
	defer rb.mu.Unlock()

	if err := rb.upsertVerifiedCardLocked(ad.OriginCard, nowMs, maxAgeMs); err != nil {
		return err
	}
	for _, kc := range ad.KnownCards {
		_ = rb.upsertVerifiedCardLocked(kc, nowMs, maxAgeMs)
	}
	prev, exists := rb.ads[ad.OriginCard.NodeID]
	if !exists || ad.TimestampUnixMs > prev.TimestampUnixMs || (ad.TimestampUnixMs == prev.TimestampUnixMs && ad.Seq > prev.Seq) {
		rb.ads[ad.OriginCard.NodeID] = ad
	}
	return nil
}

func (rb *RouteBook) upsertVerifiedCardLocked(card SignedNodeCard, nowMs, maxAgeMs int64) error {
	if !card.IsFresh(nowMs, maxAgeMs) {
		return fmt.Errorf("loomwire: stale or future-skewed SignedNodeCard for %s", card.NodeID)
	}
	id := strings.TrimSpace(card.NodeID)
	spki := strings.ToLower(strings.TrimSpace(card.SPKI))
	if pinned, ok := rb.pinnedSPKI[id]; ok && !strings.EqualFold(pinned, spki) {
		return fmt.Errorf("loomwire: SPKI conflict against pinned node %s", id)
	}
	if existingID, ok := rb.spkis[spki]; ok && existingID != id {
		return fmt.Errorf("loomwire: SPKI %s already bound to %s", spki, existingID)
	}
	if prevCard, ok := rb.cards[id]; ok && !strings.EqualFold(prevCard.SPKI, spki) {
		return fmt.Errorf("loomwire: SPKI conflict against existing verified card %s", id)
	}
	rb.spkis[spki] = id
	if prev, ok := rb.cards[id]; !ok || card.TimestampUnixMs >= prev.TimestampUnixMs {
		rb.cards[id] = card
	}
	return nil
}

// VerifiedCards returns all freshest self-signed NodeCards known in the mesh.
func (rb *RouteBook) VerifiedCards() []SignedNodeCard {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	out := make([]SignedNodeCard, 0, len(rb.cards))
	for _, c := range rb.cards {
		out = append(out, c)
	}
	return out
}

// VerifiedCardFor returns the cryptographically verified `SignedNodeCard` for `nodeID` (or by `spki`).
func (rb *RouteBook) VerifiedCardFor(nodeIDOrSPKI string) (SignedNodeCard, bool) {
	return rb.VerifiedFreshCardFor(nodeIDOrSPKI, 0, 0)
}

// VerifiedFreshCardFor returns a verified `SignedNodeCard` only if it is within `[nowMs-maxAgeMs, nowMs+30s]` (when `nowMs > 0`).
func (rb *RouteBook) VerifiedFreshCardFor(nodeIDOrSPKI string, nowMs, maxAgeMs int64) (SignedNodeCard, bool) {
	trimmed := strings.TrimSpace(nodeIDOrSPKI)
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	var card SignedNodeCard
	var ok bool
	if c, found := rb.cards[trimmed]; found {
		card, ok = c, true
	} else if id, foundID := rb.spkis[strings.ToLower(trimmed)]; foundID {
		card, ok = rb.cards[id]
	}
	if !ok {
		return SignedNodeCard{}, false
	}
	if nowMs > 0 && !card.IsFresh(nowMs, maxAgeMs) {
		return SignedNodeCard{}, false
	}
	return card, true
}

// MultiHopPath represents a discovered transitive path `Self -> Bridge -> ... -> Target` (`len(HopNodeIDs) >= 3`).
type MultiHopPath struct {
	TargetCard   SignedNodeCard
	FirstHopID   string
	HopNodeIDs   []string
	HopNodeNames []string
	TotalRTTMs   uint32
}

// ComputeMultiHopPaths runs bounded Dijkstra (`<= MaxTunnelHops`) from `selfID` through currently online `directNeighbors`
// (`neighborID -> rttMs`), skipping any isolated node IDs in `isolatedSet`.
func (rb *RouteBook) ComputeMultiHopPaths(
	selfID, selfName string,
	directNeighbors map[string]uint32,
	isolatedSet map[string]bool,
	maxAdAgeMs int64,
	nowMs int64,
) map[string][]MultiHopPath {
	return rb.computeMultiHopPathsInternal(selfID, selfName, directNeighbors, isolatedSet, maxAdAgeMs, nowMs, false)
}

// ComputeMutualMeshPaths restricts multi-hop discovery strictly to undirected mutual ticket-paired mesh links (`!nb.DirectionalOnly`),
// ensuring unidirectional edges (`A -> B`) never synthesize transitive inbound authorization (`C -> A -> B`).
func (rb *RouteBook) ComputeMutualMeshPaths(
	selfID, selfName string,
	directNeighbors map[string]uint32,
	isolatedSet map[string]bool,
	maxAdAgeMs int64,
	nowMs int64,
) map[string][]MultiHopPath {
	return rb.computeMultiHopPathsInternal(selfID, selfName, directNeighbors, isolatedSet, maxAdAgeMs, nowMs, true)
}

func (rb *RouteBook) computeMultiHopPathsInternal(
	selfID, selfName string,
	directNeighbors map[string]uint32,
	isolatedSet map[string]bool,
	maxAdAgeMs int64,
	nowMs int64,
	mutualOnly bool,
) map[string][]MultiHopPath {
	rb.mu.RLock()
	defer rb.mu.RUnlock()

	nameOf := func(id string) string {
		if id == selfID {
			return selfName
		}
		if c, ok := rb.cards[id]; ok && c.Name != "" {
			return c.Name
		}
		return id
	}

	results := make(map[string][]MultiHopPath)
	for firstHop, firstRTT := range directNeighbors {
		if firstHop == "" || firstHop == selfID || isolatedSet[firstHop] {
			continue
		}
		type qItem struct {
			nodeID string
			hops   []string
			rtt    uint32
		}
		bestDist := map[string]uint32{selfID: 0, firstHop: max(1, firstRTT)}
		queue := []qItem{{nodeID: firstHop, hops: []string{selfID, firstHop}, rtt: max(1, firstRTT)}}

		bestPathToTarget := make(map[string]qItem)
		for len(queue) > 0 {
			bestIdx := 0
			for i := 1; i < len(queue); i++ {
				if queue[i].rtt < queue[bestIdx].rtt {
					bestIdx = i
				}
			}
			cur := queue[bestIdx]
			queue = slices.Delete(queue, bestIdx, bestIdx+1)

			if len(cur.hops)-1 >= MaxTunnelHops {
				continue
			}
			ad, ok := rb.ads[cur.nodeID]
			if !ok || ad.TimestampUnixMs > nowMs+maxFutureClockSkewMs || (maxAdAgeMs > 0 && nowMs-ad.TimestampUnixMs > maxAdAgeMs) {
				continue
			}
			for _, nb := range ad.Neighbors {
				if mutualOnly && nb.DirectionalOnly {
					continue
				}
				nextID := strings.TrimSpace(nb.NodeID)
				if nextID == "" || nextID == selfID || isolatedSet[nextID] || slices.Contains(cur.hops, nextID) {
					continue
				}
				if pinned, hasPin := rb.pinnedSPKI[nextID]; hasPin && !strings.EqualFold(pinned, nb.SPKI) {
					continue
				}
				card, hasCard := rb.cards[nextID]
				if !hasCard || !strings.EqualFold(card.SPKI, nb.SPKI) || !card.IsFresh(nowMs, maxAdAgeMs) {
					continue
				}
				edgeRTT := max(uint32(1), nb.RTTMs)
				nextRTT := cur.rtt + edgeRTT
				if prevBest, seen := bestDist[nextID]; seen && nextRTT >= prevBest {
					continue
				}
				nextHops := append(append([]string(nil), cur.hops...), nextID)
				bestDist[nextID] = nextRTT
				item := qItem{nodeID: nextID, hops: nextHops, rtt: nextRTT}
				bestPathToTarget[nextID] = item
				queue = append(queue, item)
			}
		}

		for targetID, item := range bestPathToTarget {
			card := rb.cards[targetID]
			names := make([]string, len(item.hops))
			for i, hid := range item.hops {
				names[i] = nameOf(hid)
			}
			results[targetID] = append(results[targetID], MultiHopPath{
				TargetCard:   card,
				FirstHopID:   firstHop,
				HopNodeIDs:   item.hops,
				HopNodeNames: names,
				TotalRTTMs:   item.rtt,
			})
		}
	}
	return results
}
