package procstat

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// Linux GPU use per process comes from DRM fdinfo (Documentation/gpu/drm-usage-stats.rst): every open DRM file
// reports, per engine, either the busy time in ns (`drm-engine-<e>: N ns`, with `drm-engine-capacity-<e>` when the
// engine has several instances) or busy / total cycles (`drm-cycles-<e>`, `drm-total-cycles-<e>`). A client shared by
// several processes (an inherited fd) carries the same `drm-pdev` + `drm-client-id` and is counted once.
// The parsing and the arithmetic live here, free of build tags, so they are tested on every platform.

type drmEngine struct {
	ns, capacity        uint64
	hasNS               bool
	cycles, totalCycles uint64
	hasCycles           bool
}

type drmClient struct {
	key     string // pdev + "/" + client id
	pdev    string
	engines map[string]drmEngine
}

// parseDRMFdinfo reads one fdinfo file; ok is false when it is not a DRM client (no drm-driver line) or carries no
// client id.
func parseDRMFdinfo(text string) (drmClient, bool) {
	c := drmClient{engines: map[string]drmEngine{}}
	var driver, clientID string
	for _, line := range strings.Split(text, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		switch {
		case key == "drm-driver":
			driver = val
		case key == "drm-pdev":
			c.pdev = val
		case key == "drm-client-id":
			clientID = val
		case strings.HasPrefix(key, "drm-engine-capacity-"):
			name := strings.TrimPrefix(key, "drm-engine-capacity-")
			e := c.engines[name]
			e.capacity = parseUint(val)
			c.engines[name] = e
		case strings.HasPrefix(key, "drm-engine-"):
			name := strings.TrimPrefix(key, "drm-engine-")
			e := c.engines[name]
			e.ns, e.hasNS = parseUint(strings.TrimSuffix(val, " ns")), true
			c.engines[name] = e
		case strings.HasPrefix(key, "drm-total-cycles-"):
			name := strings.TrimPrefix(key, "drm-total-cycles-")
			e := c.engines[name]
			e.totalCycles, e.hasCycles = parseUint(val), true
			c.engines[name] = e
		case strings.HasPrefix(key, "drm-cycles-"):
			name := strings.TrimPrefix(key, "drm-cycles-")
			e := c.engines[name]
			e.cycles, e.hasCycles = parseUint(val), true
			c.engines[name] = e
		}
	}
	if driver == "" || clientID == "" {
		return drmClient{}, false
	}
	c.key = c.pdev + "/" + clientID
	// A capacity line alone is not an engine reading.
	for name, e := range c.engines {
		if !e.hasNS && !e.hasCycles {
			delete(c.engines, name)
		}
	}
	return c, true
}

func parseUint(s string) uint64 {
	v, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return v
}

// drmBusy is each engine's busy percent between two readings of one client, wall apart.
func drmBusy(prev, cur drmClient, wall time.Duration) map[string]float64 {
	out := map[string]float64{}
	for name, e := range cur.engines {
		p, ok := prev.engines[name]
		if !ok {
			continue
		}
		var pct float64
		switch {
		case e.hasCycles && p.hasCycles && e.totalCycles > p.totalCycles:
			pct = float64(sub(e.cycles, p.cycles)) / float64(e.totalCycles-p.totalCycles) * 100
		case e.hasNS && p.hasNS && wall > 0:
			capacity := max(e.capacity, 1)
			pct = float64(sub(e.ns, p.ns)) / (float64(wall.Nanoseconds()) * float64(capacity)) * 100
		default:
			continue
		}
		out[cur.pdev+"/"+name] = pct
	}
	return out
}

func sub(a, b uint64) uint64 {
	if a < b {
		return 0
	}
	return a - b
}

// drmTracker keeps the previous reading of every client to turn counters into rates.
type drmTracker struct {
	prev   map[string]drmClient
	prevAt time.Time
}

// update takes this sample's clients per process (and the processes whose GPU use cannot be read) and returns each
// process's busy percent per engine since the previous sample. A client seen for the first time has no rate yet.
func (t *drmTracker) update(at time.Time, byPID map[int][]drmClient, problems map[int]string) (map[int]map[string]float64, map[int]string) {
	busy := map[int]map[string]float64{}
	reasons := map[int]string{}
	for pid, why := range problems {
		reasons[pid] = why
	}
	pids := make([]int, 0, len(byPID))
	for pid := range byPID {
		pids = append(pids, pid)
	}
	sort.Ints(pids)
	next := map[string]drmClient{}
	wall := at.Sub(t.prevAt)
	for _, pid := range pids {
		for _, c := range byPID[pid] {
			if _, dup := next[c.key]; dup {
				continue // the same client through an inherited fd: counted with the first process
			}
			next[c.key] = c
			if len(c.engines) == 0 {
				if reasons[pid] == "" {
					reasons[pid] = ReasonGPUNoEngineData
				}
				continue
			}
			prev, ok := t.prev[c.key]
			if !ok || t.prevAt.IsZero() {
				if reasons[pid] == "" {
					reasons[pid] = ReasonWarmingUp
				}
				continue
			}
			m := busy[pid]
			if m == nil {
				m = map[string]float64{}
				busy[pid] = m
			}
			for eng, v := range drmBusy(prev, c, wall) {
				m[eng] += v
			}
		}
	}
	t.prev, t.prevAt = next, at
	return busy, reasons
}
