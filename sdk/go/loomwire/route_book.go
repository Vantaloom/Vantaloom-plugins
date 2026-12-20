package loomwire

import (
	"math"
	"slices"
	"strings"
	"sync"

	loomnetv1 "vantaloom.dev/proto/gen/vantaloom/plugins/loomnet/v1"
)

const (
	RoutePrefAuto   = "auto"
	RoutePrefLAN    = "lan"
	RoutePrefP2P    = "p2p"
	RoutePrefDirect = "direct"
	RoutePrefViaPfx = "via:"

	penaltyHalfLifeMs = 30_000.0
	failureSpikeScore = 120.0
)

// NormalizeRoutePreference validates and normalizes user route preferences.
func NormalizeRoutePreference(raw string) string {
	trimmed := strings.TrimSpace(raw)
	switch strings.ToLower(trimmed) {
	case "", RoutePrefAuto:
		return RoutePrefAuto
	case "public":
		return "public"
	case RoutePrefLAN:
		return RoutePrefLAN
	case RoutePrefP2P:
		return RoutePrefP2P
	case RoutePrefDirect:
		return RoutePrefDirect
	}
	if strings.HasPrefix(strings.ToLower(trimmed), RoutePrefViaPfx) {
		hop := strings.TrimSpace(trimmed[len(RoutePrefViaPfx):])
		if hop != "" {
			return RoutePrefViaPfx + hop
		}
	}
	return RoutePrefAuto
}

type routeStatsKey struct {
	peerID  string
	routeID string
}

type routeStat struct {
	ewmaRTTMs       float64
	failurePenalty  float64
	estBandwidthBps float64
	lastUpdatedMs   int64
}

// RouteInput describes a physical or multi-hop candidate route before learned scoring.
type RouteInput struct {
	RouteID          string
	ProviderPluginID string
	Transport        loomnetv1.LoomTransportKind
	HopNodeIDs       []string
	HopNodeNames     []string
	Endpoint         string
	Reachable        bool
	InstantRTTMs     uint32
	InstantBps       uint64
	Traffic          *loomnetv1.LoomTrafficStats
}

// RouteBook learns EWMA latency, exponential-decay failure penalties, and bandwidth scores across candidate paths,
// and computes loop-free shortest multi-hop paths (`A - B - C`) over Ed25519-verified topology advertisements.
type RouteBook struct {
	mu         sync.RWMutex
	prefs      map[string]string
	stats      map[routeStatsKey]routeStat
	ads        map[string]SignedTopologyAd
	cards      map[string]SignedNodeCard // nodeID -> latest verified SignedNodeCard
	spkis      map[string]string         // spkiLower -> nodeID
	pinnedSPKI map[string]string         // nodeID -> authoritative trusted spkiLower
}

func NewRouteBook() *RouteBook {
	return &RouteBook{
		prefs:      make(map[string]string),
		stats:      make(map[routeStatsKey]routeStat),
		ads:        make(map[string]SignedTopologyAd),
		cards:      make(map[string]SignedNodeCard),
		spkis:      make(map[string]string),
		pinnedSPKI: make(map[string]string),
	}
}

func (rb *RouteBook) SetPreference(peerID, pref string) string {
	norm := NormalizeRoutePreference(pref)
	rb.mu.Lock()
	if norm == RoutePrefAuto {
		delete(rb.prefs, peerID)
	} else {
		rb.prefs[peerID] = norm
	}
	rb.mu.Unlock()
	return norm
}

func (rb *RouteBook) LoadPreferences(prefs map[string]string) {
	rb.mu.Lock()
	defer rb.mu.Unlock()
	for k, v := range prefs {
		norm := NormalizeRoutePreference(v)
		if k != "" && norm != RoutePrefAuto {
			rb.prefs[k] = norm
		}
	}
}

func (rb *RouteBook) SnapshotPreferences() map[string]string {
	rb.mu.RLock()
	defer rb.mu.RUnlock()
	out := make(map[string]string, len(rb.prefs))
	for k, v := range rb.prefs {
		out[k] = v
	}
	return out
}

func (rb *RouteBook) Preference(peerID string) string {
	rb.mu.RLock()
	p := rb.prefs[peerID]
	rb.mu.RUnlock()
	if p == "" {
		return RoutePrefAuto
	}
	return p
}

func decayPenalty(penalty float64, elapsedMs int64) float64 {
	if penalty <= 0.05 {
		return 0
	}
	if elapsedMs <= 0 {
		return penalty
	}
	return penalty * math.Pow(0.5, float64(elapsedMs)/penaltyHalfLifeMs)
}

// RecordSample updates learned EWMA RTT, failure penalty, and bandwidth estimate for `(peerID, routeID)`.
func (rb *RouteBook) RecordSample(peerID, routeID string, success bool, rttMs uint32, bytesTransferred, durationMs uint64, nowMs int64) {
	if peerID == "" || routeID == "" {
		return
	}
	key := routeStatsKey{peerID: peerID, routeID: routeID}
	rb.mu.Lock()
	defer rb.mu.Unlock()

	cur := rb.stats[key]
	if cur.lastUpdatedMs > 0 && nowMs > cur.lastUpdatedMs {
		cur.failurePenalty = decayPenalty(cur.failurePenalty, nowMs-cur.lastUpdatedMs)
	}
	if success {
		if rttMs > 0 {
			if cur.ewmaRTTMs <= 0 {
				cur.ewmaRTTMs = float64(rttMs)
			} else {
				cur.ewmaRTTMs = 0.75*cur.ewmaRTTMs + 0.25*float64(rttMs)
			}
		}
		// Successful transfers accelerate recovery from earlier transient spikes.
		cur.failurePenalty *= 0.65
		if cur.failurePenalty < 0.1 {
			cur.failurePenalty = 0
		}
		if bytesTransferred >= 64*1024 && durationMs > 0 {
			bps := float64(bytesTransferred*8*1000) / float64(durationMs)
			if cur.estBandwidthBps <= 0 {
				cur.estBandwidthBps = bps
			} else {
				cur.estBandwidthBps = 0.7*cur.estBandwidthBps + 0.3*bps
			}
		}
	} else {
		cur.failurePenalty = min(cur.failurePenalty+failureSpikeScore, 600.0)
	}
	cur.lastUpdatedMs = nowMs
	rb.stats[key] = cur
}

func transportBaseCost(kind loomnetv1.LoomTransportKind, hops int) float64 {
	hopCost := 0.0
	if hops > 1 {
		hopCost = 25.0 * float64(hops-1)
	}
	switch kind {
	case loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_LAN:
		return 0 + hopCost
	case loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_DIRECT:
		return 4 + hopCost
	case loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_P2P:
		return 8 + hopCost
	case loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_PUBLIC:
		return 10 + hopCost
	case loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_MESH:
		return 14 + hopCost
	default:
		return 30 + hopCost
	}
}

func matchesPreference(r *loomnetv1.LoomCandidateRoute, pref string) bool {
	switch pref {
	case "public":
		return r.RouteId == "public"
	case RoutePrefLAN:
		return r.RouteId == "lan" || r.Transport == loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_LAN
	case RoutePrefP2P:
		return r.RouteId == "p2p" || r.Transport == loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_P2P
	case RoutePrefDirect:
		return r.RouteId == "direct" || r.Transport == loomnetv1.LoomTransportKind_LOOM_TRANSPORT_KIND_DIRECT
	default:
		if strings.HasPrefix(pref, RoutePrefViaPfx) {
			return r.RouteId == pref
		}
		return false
	}
}

// RankRoutes evaluates and orders all candidate routes for `peerID`, marking the chosen winning route `Active = true`.
func (rb *RouteBook) RankRoutes(peerID string, inputs []RouteInput, nowMs int64) ([]*loomnetv1.LoomCandidateRoute, string) {
	rb.mu.RLock()
	pref := rb.prefs[peerID]
	if pref == "" {
		pref = RoutePrefAuto
	}
	out := make([]*loomnetv1.LoomCandidateRoute, 0, len(inputs))
	for _, in := range inputs {
		st := rb.stats[routeStatsKey{peerID: peerID, routeID: in.RouteID}]
		pen := st.failurePenalty
		if st.lastUpdatedMs > 0 && nowMs > st.lastUpdatedMs {
			pen = decayPenalty(pen, nowMs-st.lastUpdatedMs)
		}
		ewma := uint32(math.Round(st.ewmaRTTMs))
		if ewma == 0 {
			ewma = in.InstantRTTMs
		}
		if ewma == 0 && in.Reachable {
			ewma = 1
		}
		bps := uint64(st.estBandwidthBps)
		if bps == 0 {
			bps = in.InstantBps
		}
		if in.Traffic != nil {
			liveBitRate := (in.Traffic.GetTxBytesPerSec() + in.Traffic.GetRxBytesPerSec()) * 8
			if liveBitRate > bps {
				bps = liveBitRate
			}
		}
		hops := max(1, len(in.HopNodeIDs)-1)
		bwBonus := 0.0
		if bps > 10_000_000 { // up to 6pt bonus for high-throughput links (>10Mbps..1Gbps)
			bwBonus = min(6.0, math.Log10(float64(bps)/10_000_000.0)*3.0)
		}
		score := float64(ewma) + transportBaseCost(in.Transport, hops) + pen - bwBonus
		if !in.Reachable {
			score += 10_000
		}
		out = append(out, &loomnetv1.LoomCandidateRoute{
			RouteId:           in.RouteID,
			ProviderPluginId:  in.ProviderPluginID,
			Transport:         in.Transport,
			HopNodeIds:        append([]string(nil), in.HopNodeIDs...),
			HopNodeNames:      append([]string(nil), in.HopNodeNames...),
			Endpoint:          in.Endpoint,
			Reachable:         in.Reachable,
			EwmaRttMs:         ewma,
			FailurePenalty:    math.Round(pen*100) / 100,
			EstBandwidthBps:   bps,
			EffectiveScore:    math.Round(score*100) / 100,
			LastUpdatedUnixMs: st.lastUpdatedMs,
			Traffic:           in.Traffic,
		})
	}
	rb.mu.RUnlock()

	slices.SortStableFunc(out, func(a, b *loomnetv1.LoomCandidateRoute) int {
		if a.Reachable != b.Reachable {
			if a.Reachable {
				return -1
			}
			return 1
		}
		if pref != RoutePrefAuto && a.Reachable && b.Reachable {
			aPref := matchesPreference(a, pref)
			bPref := matchesPreference(b, pref)
			if aPref != bPref {
				if aPref {
					return -1
				}
				return 1
			}
		}
		if pref == RoutePrefAuto && a.Reachable && b.Reachable && (len(a.HopNodeIds) > 2) != (len(b.HopNodeIds) > 2) {
			return len(a.HopNodeIds) - len(b.HopNodeIds)
		}
		if a.EffectiveScore < b.EffectiveScore {
			return -1
		}
		if a.EffectiveScore > b.EffectiveScore {
			return 1
		}
		return strings.Compare(a.RouteId, b.RouteId)
	})

	activeID := ""
	if len(out) > 0 && out[0].Reachable {
		out[0].Active = true
		activeID = out[0].RouteId
	}
	return out, activeID
}
