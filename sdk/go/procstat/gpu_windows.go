//go:build windows

package procstat

import (
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows GPU: the `GPU Engine` performance counters (WDDM 2.0+), one instance per process and engine, read through
// PDH as "Utilization Percentage" — what Task Manager shows. PDH computes each value between its last two
// collections, which happen once per sample, so the values cover the same interval as the CPU rates.

var (
	pdh                              = windows.NewLazySystemDLL("pdh.dll")
	procPdhOpenQueryW                = pdh.NewProc("PdhOpenQueryW")
	procPdhAddEnglishCounterW        = pdh.NewProc("PdhAddEnglishCounterW")
	procPdhCollectQueryData          = pdh.NewProc("PdhCollectQueryData")
	procPdhGetFormattedCounterArrayW = pdh.NewProc("PdhGetFormattedCounterArrayW")
)

const (
	pdhFmtDouble   = 0x00000200
	pdhFmtNoCap100 = 0x00008000
	pdhMoreData    = 0x800007D2
	// The first formatted read after a single collection has no rate yet.
	pdhInvalidData       = 0xC0000BC6
	pdhCStatusInvalidDat = 0xC0000BBA
	pdhNoData            = 0x800007D5
)

// pdhFmtCounterValueItemDouble is PDH_FMT_COUNTERVALUE_ITEM_W read as a double.
type pdhFmtCounterValueItemDouble struct {
	Name  *uint16
	Value struct {
		CStatus uint32
		Double  float64
	}
}

type pdhGPU struct {
	query   uintptr
	counter uintptr
	// collected counts collections: a rate needs two.
	collected int
	buf       []byte
	// lastTotals is every process's busy percent summed per engine, from the last successful sample.
	lastTotals map[string]float64
}

func (g *pdhGPU) totals() map[string]float64 { return g.lastTotals }

func newGPUSource() (gpuSource, error) {
	if err := procPdhOpenQueryW.Find(); err != nil {
		return nil, fmt.Errorf("%s: %v", ReasonGPUCounters, err)
	}
	g := &pdhGPU{}
	if r, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&g.query))); r != 0 {
		return nil, fmt.Errorf("%s: PdhOpenQuery 0x%x", ReasonGPUCounters, r)
	}
	path, _ := windows.UTF16PtrFromString(`\GPU Engine(*)\Utilization Percentage`)
	if r, _, _ := procPdhAddEnglishCounterW.Call(g.query, uintptr(unsafe.Pointer(path)), 0, uintptr(unsafe.Pointer(&g.counter))); r != 0 {
		return nil, fmt.Errorf("%s: PdhAddEnglishCounter 0x%x", ReasonGPUCounters, r)
	}
	return g, nil
}

func (g *pdhGPU) sample(pids []int, _ time.Time) (map[int]map[string]float64, map[int]string, error) {
	g.lastTotals = nil
	if r, _, _ := procPdhCollectQueryData.Call(g.query); r != 0 && r != pdhNoData {
		return nil, nil, fmt.Errorf("%s: PdhCollectQueryData 0x%x", ReasonGPUCounters, r)
	}
	g.collected++
	if g.collected < 2 {
		return nil, nil, fmt.Errorf("%s", ReasonWarmingUp)
	}
	want := make(map[int]bool, len(pids))
	for _, pid := range pids {
		want[pid] = true
	}
	busy := map[int]map[string]float64{}
	totals := map[string]float64{}
	var size, count uint32
	for attempt := 0; attempt < 4; attempt++ {
		var first uintptr
		if len(g.buf) > 0 {
			first = uintptr(unsafe.Pointer(&g.buf[0]))
		}
		size = uint32(len(g.buf))
		r, _, _ := procPdhGetFormattedCounterArrayW.Call(g.counter, pdhFmtDouble|pdhFmtNoCap100,
			uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&count)), first)
		switch r {
		case 0:
			items := unsafe.Slice((*pdhFmtCounterValueItemDouble)(unsafe.Pointer(&g.buf[0])), count)
			for _, it := range items {
				if it.Value.CStatus > 1 { // PDH_CSTATUS_VALID_DATA / PDH_CSTATUS_NEW_DATA
					continue
				}
				pid, engine, ok := parseGPUEngineInstance(windows.UTF16PtrToString(it.Name))
				if !ok {
					continue
				}
				totals[engine] += it.Value.Double
				if !want[pid] {
					continue
				}
				m := busy[pid]
				if m == nil {
					m = map[string]float64{}
					busy[pid] = m
				}
				m[engine] += it.Value.Double
			}
			g.lastTotals = totals
			return busy, nil, nil
		case pdhMoreData:
			g.buf = make([]byte, size+4096)
		case pdhInvalidData, pdhCStatusInvalidDat, pdhNoData:
			// No engine has run anything since the last collection (or no GPU process exists): all idle.
			g.lastTotals = totals
			return busy, nil, nil
		default:
			return nil, nil, fmt.Errorf("%s: PdhGetFormattedCounterArray 0x%x", ReasonGPUCounters, r)
		}
	}
	return nil, nil, fmt.Errorf("%s: the counter array kept growing", ReasonGPUCounters)
}
