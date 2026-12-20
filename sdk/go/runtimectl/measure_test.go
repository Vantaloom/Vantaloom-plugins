package runtimectl

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"testing"
	"time"

	"vantaloom.dev/sdk/go/procstat"
)

// Measurements for the L72 spec (run on demand: VTL_MEASURE=1 go test -run Measure -v ./runtimectl/). Small on purpose
// (one core, a few hundred MiB): the laptop this runs on bluescreened under all-core load.

func measuring(t *testing.T) {
	t.Helper()
	if os.Getenv("VTL_MEASURE") != "1" {
		t.Skip("set VTL_MEASURE=1 to measure")
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("no collector on " + runtime.GOOS)
	}
}

// privateBytes is this process's private memory as the task manager shows it (procstat: Windows private working set,
// Linux Private_Clean + Private_Dirty, macOS phys_footprint).
func privateBytes(t *testing.T, s *procstat.Sampler) float64 {
	t.Helper()
	res, err := s.Sample(procstat.Request{Groups: []procstat.GroupSpec{{Key: "self", RootPID: os.Getpid()}}})
	if err != nil {
		t.Fatal(err)
	}
	m := res.Processes[os.Getpid()].Memory
	if !m.OK {
		t.Fatalf("own memory not readable: %s", m.Reason)
	}
	return m.Value
}

func mib(v float64) string { return fmt.Sprintf("%.1f MiB", v/(1<<20)) }

var sink [][]byte

// Release memory: 256 MiB that was live and is now garbage. Compares waiting 2 s (the runtime's own background
// scavenger) with Collect (GC + FreeOSMemory) right away.
func TestMeasureReleaseMemory(t *testing.T) {
	measuring(t)
	s := procstat.New()
	fill := func() {
		sink = nil
		for i := 0; i < 64; i++ {
			b := make([]byte, 4<<20)
			for j := 0; j < len(b); j += 4096 {
				b[j] = 1
			}
			sink = append(sink, b)
		}
	}
	runtime.GC()
	debug.FreeOSMemory()
	baseline := privateBytes(t, s)

	fill()
	live := privateBytes(t, s)
	sink = nil
	runtime.GC() // the next GC would happen anyway; what is left is what the runtime keeps
	time.Sleep(2 * time.Second)
	waited := privateBytes(t, s)

	fill()
	sink = nil
	before := privateBytes(t, s)
	gb, ga, took := Collect()
	after := privateBytes(t, s)

	t.Logf("baseline %s · 256 MiB live %s · garbage after GC + 2 s of background scavenging %s", mib(baseline), mib(live), mib(waited))
	held := func(st interface {
		GetHeapInuseBytes() uint64
		GetHeapIdleBytes() uint64
		GetHeapReleasedBytes() uint64
	}) float64 {
		return float64(st.GetHeapInuseBytes() + st.GetHeapIdleBytes() - st.GetHeapReleasedBytes())
	}
	t.Logf("release memory: before %s → after %s (−%s) in %v; Go heap held from the OS %s → %s",
		mib(before), mib(after), mib(before-after), took, mib(held(gb)), mib(held(ga)))
	if after >= before {
		t.Fatalf("release memory freed nothing: %s → %s", mib(before), mib(after))
	}
}

// GOGC: the same churn (a 32 MiB live set, 512 MiB allocated in 256 KiB pieces) at different settings — how often the
// collector runs and how high the heap gets.
func TestMeasureGCPercent(t *testing.T) {
	measuring(t)
	orig := Stats()
	t.Cleanup(func() { _ = Apply(orig.GetGcPercent(), orig.GetMemoryLimitBytes()) })
	s := procstat.New()

	run := func(gc int32, limit int64) (gcs uint32, peakHeap uint64, peakPrivate float64, took time.Duration) {
		if err := Apply(gc, limit); err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		debug.FreeOSMemory()
		live := make([][]byte, 32)
		for i := range live {
			live[i] = make([]byte, 1<<20)
		}
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		startGC := ms.NumGC
		began := time.Now()
		for i := 0; i < 2048; i++ {
			b := make([]byte, 256<<10)
			b[0] = byte(i)
			sink = append(sink[:0], b)
			if i%64 == 0 {
				runtime.ReadMemStats(&ms)
				peakHeap = max(peakHeap, ms.HeapInuse)
				peakPrivate = max(peakPrivate, privateBytes(t, s))
			}
		}
		took = time.Since(began)
		runtime.ReadMemStats(&ms)
		runtime.KeepAlive(live)
		sink = nil
		return ms.NumGC - startGC, peakHeap, peakPrivate, took
	}
	for _, c := range []struct {
		gc    int32
		limit int64
	}{{50, 0}, {100, 0}, {200, 0}, {400, 0}, {200, 64 << 20}} {
		gcs, heap, private, took := run(c.gc, c.limit)
		limit := "none"
		if c.limit > 0 {
			limit = mib(float64(c.limit))
		}
		t.Logf("GOGC %d, limit %s: %d collections, peak heap in use %s, peak private %s, %v", c.gc, limit, gcs, mib(float64(heap)), mib(private), took)
	}
}
