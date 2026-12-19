// Package runtimectl is the runtime control every Go plugin process carries (L72 task manager): read the Go runtime's
// statistics, set GOGC and the memory limit, and collect garbage and hand the free heap back to the operating system.
//
// sdk/go/plugin mounts it on every plugin's own routes automatically (Mount). The path is in no manifest's routes, so
// the kernel gateway never forwards it; only the kernel calls it, directly over its connection to the plugin. The
// kernel uses the same functions for itself (Stats, Apply, Collect).
package runtimectl

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect"

	runtimev1 "vantaloom.dev/proto/gen/vantaloom/runtime/v1"
	"vantaloom.dev/proto/gen/vantaloom/runtime/v1/runtimev1connect"
	"vantaloom.dev/sdk/go/transport"
)

// Bounds for a GC setting (also what the kernel checks before storing one).
const (
	// GCOff is GOGC=off.
	GCOff = -1
	// MinGCPercent / MaxGCPercent bound GOGC: below 10 the collector runs nearly all the time, above 2000 the heap may
	// grow twentyfold before a collection.
	MinGCPercent = 10
	MaxGCPercent = 2000
	// MinMemoryLimit: a soft limit below 64 MiB makes most plugins collect continuously.
	MinMemoryLimit int64 = 64 << 20
	// defaultGCPercent is the Go runtime's own default.
	defaultGCPercent = 100
)

// Validate checks a GC setting: GOGC is GCOff or MinGCPercent–MaxGCPercent; the memory limit is 0 (none) or at least
// MinMemoryLimit; GCOff needs a memory limit (otherwise the heap is unbounded).
func Validate(gcPercent int32, memoryLimit int64) error {
	if gcPercent != GCOff && (gcPercent < MinGCPercent || gcPercent > MaxGCPercent) {
		return fmt.Errorf("GOGC %d: off or %d–%d", gcPercent, MinGCPercent, MaxGCPercent)
	}
	if memoryLimit != 0 && memoryLimit < MinMemoryLimit {
		return fmt.Errorf("memory limit %d bytes: none or at least %d MiB", memoryLimit, MinMemoryLimit>>20)
	}
	if gcPercent == GCOff && memoryLimit == 0 {
		return errors.New("GOGC off needs a memory limit")
	}
	return nil
}

var (
	mu sync.Mutex
	// gcPercent tracks the current GOGC: the runtime gives no way to read it without changing it, and every change in
	// this process goes through Apply.
	gcPercent = ParseGOGC(os.Getenv("GOGC"))
)

// ParseGOGC reads a GOGC value the way the Go runtime does: "off" is GCOff, a number is itself, anything else (or
// nothing) is the default 100.
func ParseGOGC(v string) int32 {
	v = strings.TrimSpace(v)
	if v == "off" {
		return GCOff
	}
	n, err := strconv.ParseInt(v, 10, 32)
	if err != nil {
		return defaultGCPercent
	}
	if n < 0 {
		return GCOff
	}
	return int32(n)
}

// ParseGOMEMLIMIT reads a GOMEMLIMIT value (a byte count with an optional B / KiB / MiB / GiB / TiB suffix, or "off");
// 0 = no limit (also for anything the runtime would not accept).
func ParseGOMEMLIMIT(v string) int64 {
	v = strings.TrimSpace(v)
	if v == "" || v == "off" {
		return 0
	}
	units := []struct {
		suffix string
		shift  uint
	}{{"TiB", 40}, {"GiB", 30}, {"MiB", 20}, {"KiB", 10}, {"B", 0}}
	shift := uint(0)
	for _, u := range units {
		if rest, ok := strings.CutSuffix(v, u.suffix); ok {
			v, shift = rest, u.shift
			break
		}
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil || n <= 0 || n > math.MaxInt64>>shift {
		return 0
	}
	return n << shift
}

// EnvValues are the GOGC / GOMEMLIMIT environment values that start a process with this setting.
func EnvValues(gcPercent int32, memoryLimit int64) (gogc, gomemlimit string) {
	gogc = strconv.Itoa(int(gcPercent))
	if gcPercent == GCOff {
		gogc = "off"
	}
	gomemlimit = "off"
	if memoryLimit > 0 {
		gomemlimit = strconv.FormatInt(memoryLimit, 10)
	}
	return gogc, gomemlimit
}

// Apply sets GOGC and the memory limit of this process (validated first).
func Apply(gc int32, memoryLimit int64) error {
	if err := Validate(gc, memoryLimit); err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	limit := memoryLimit
	if limit == 0 {
		limit = math.MaxInt64
	}
	debug.SetMemoryLimit(limit)
	debug.SetGCPercent(int(gc))
	gcPercent = gc
	return nil
}

// Stats reads this process's runtime statistics (runtime.ReadMemStats stops the world briefly).
func Stats() *runtimev1.GoRuntimeStats {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	mu.Lock()
	gc := gcPercent
	mu.Unlock()
	limit := debug.SetMemoryLimit(-1)
	if limit == math.MaxInt64 {
		limit = 0
	}
	out := &runtimev1.GoRuntimeStats{
		Pid:               int32(os.Getpid()),
		GcPercent:         gc,
		MemoryLimitBytes:  limit,
		HeapAllocBytes:    ms.HeapAlloc,
		HeapInuseBytes:    ms.HeapInuse,
		HeapIdleBytes:     ms.HeapIdle,
		HeapReleasedBytes: ms.HeapReleased,
		SysBytes:          ms.Sys,
		NextGcBytes:       ms.NextGC,
		NumGc:             ms.NumGC,
		Goroutines:        uint32(runtime.NumGoroutine()),
	}
	if ms.NumGC > 0 {
		out.LastGcPauseNs = ms.PauseNs[(ms.NumGC+255)%256]
		out.LastGcUnixMs = int64(ms.LastGC / uint64(time.Millisecond))
	}
	return out
}

// Collect runs a garbage collection and returns the free heap to the operating system (debug.FreeOSMemory does both),
// with the statistics before and after.
func Collect() (before, after *runtimev1.GoRuntimeStats, took time.Duration) {
	before = Stats()
	began := time.Now()
	debug.FreeOSMemory()
	took = time.Since(began)
	return before, Stats(), took
}

// Handler serves PluginRuntimeService for this process.
type Handler struct {
	runtimev1connect.UnimplementedPluginRuntimeServiceHandler
}

func (Handler) GetRuntimeStats(context.Context, *connect.Request[runtimev1.GetRuntimeStatsRequest]) (*connect.Response[runtimev1.GetRuntimeStatsResponse], error) {
	return connect.NewResponse(&runtimev1.GetRuntimeStatsResponse{Stats: Stats()}), nil
}

func (Handler) SetGcTuning(_ context.Context, req *connect.Request[runtimev1.SetGcTuningRequest]) (*connect.Response[runtimev1.SetGcTuningResponse], error) {
	if err := Apply(req.Msg.GetGcPercent(), req.Msg.GetMemoryLimitBytes()); err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	return connect.NewResponse(&runtimev1.SetGcTuningResponse{Stats: Stats()}), nil
}

func (Handler) CollectGarbage(context.Context, *connect.Request[runtimev1.CollectGarbageRequest]) (*connect.Response[runtimev1.CollectGarbageResponse], error) {
	before, after, took := Collect()
	return connect.NewResponse(&runtimev1.CollectGarbageResponse{Before: before, After: after, TookMs: took.Milliseconds()}), nil
}

// Mount puts PluginRuntimeService on a plugin's mux.
func Mount(mux *http.ServeMux) {
	path, h := runtimev1connect.NewPluginRuntimeServiceHandler(Handler{}, transport.DefaultHandlerOptions()...)
	mux.Handle(path, h)
}
