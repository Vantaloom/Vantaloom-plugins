package plugintest

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

var (
	// ErrDiskFull simulates ENOSPC / ERROR_DISK_FULL mid-write during Chaos Monkey testing.
	ErrDiskFull = errors.New("chaos: simulated ENOSPC no space left on device")
)

// ProfileReport summarizes 5D runtime metrics captured around a benchmark or stress scenario.
type ProfileReport struct {
	Label         string        `json:"label"`
	WallDuration  time.Duration `json:"wallDuration"`
	HeapInUseMB   float64       `json:"heapInUseMB"`
	HeapObjects   uint64        `json:"heapObjects"`
	AllocDeltaMB  float64       `json:"allocDeltaMB"`
	GCCyclesDelta uint32        `json:"gcCyclesDelta"`
	MaxGCPauseUs  float64       `json:"maxGcPauseUs"`
}

func (p ProfileReport) String() string {
	return fmt.Sprintf(
		"%s: wall=%v heap=%.2fMB objs=%d allocDelta=%.2fMB gcCycles=%d maxGCPause=%.1fµs",
		p.Label, p.WallDuration, p.HeapInUseMB, p.HeapObjects, p.AllocDeltaMB, p.GCCyclesDelta, p.MaxGCPauseUs,
	)
}

// Measure5D executes fn, forces a GC cycle to measure actual pause cost over the live heap,
// and returns a structured ProfileReport.
func Measure5D(label string, fn func() error) (ProfileReport, error) {
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	t0 := time.Now()
	err := fn()
	wall := time.Since(t0)

	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)

	var maxPauseNs uint64
	if after.NumGC > before.NumGC {
		count := after.NumGC - before.NumGC
		if count > 256 {
			count = 256
		}
		for i := uint32(0); i < count; i++ {
			idx := (after.NumGC - i + 255) % 256
			if p := after.PauseNs[idx]; p > maxPauseNs {
				maxPauseNs = p
			}
		}
	}

	return ProfileReport{
		Label:         label,
		WallDuration:  wall,
		HeapInUseMB:   float64(after.HeapAlloc) / (1024 * 1024),
		HeapObjects:   after.HeapObjects,
		AllocDeltaMB:  float64(after.TotalAlloc-before.TotalAlloc) / (1024 * 1024),
		GCCyclesDelta: after.NumGC - before.NumGC,
		MaxGCPauseUs:  float64(maxPauseNs) / 1000.0,
	}, err
}

// QuotaWriter wraps an io.Writer and fails with ErrDiskFull once byteQuota bytes have been written.
type QuotaWriter struct {
	w         io.Writer
	remaining atomic.Int64
}

func NewQuotaWriter(w io.Writer, byteQuota int64) *QuotaWriter {
	qw := &QuotaWriter{w: w}
	qw.remaining.Store(byteQuota)
	return qw
}

func (q *QuotaWriter) Write(p []byte) (int, error) {
	rem := q.remaining.Load()
	if rem <= 0 {
		return 0, ErrDiskFull
	}
	if int64(len(p)) > rem {
		n, err := q.w.Write(p[:rem])
		q.remaining.Add(-int64(n))
		if err != nil {
			return n, err
		}
		return n, ErrDiskFull
	}
	n, err := q.w.Write(p)
	q.remaining.Add(-int64(n))
	return n, err
}

// InjectTornTail appends trailing garbage without a terminating newline (or truncates chopBytes)
// to simulate an abrupt power failure / SIGKILL mid-write.
func InjectTornTail(path string, trailingBytes []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, wErr := f.Write(trailingBytes)
	cErr := f.Close()
	return errors.Join(wErr, cErr)
}

// FaultyDuplexPair creates two bidirectional io.ReadWriteCloser endpoints supporting runtime injection of
// TCP half-open blackholes (writes succeed/block while reads hang without EOF) and abrupt resets.
type FaultyDuplexPair struct {
	Client *FaultyEndpoint
	Server *FaultyEndpoint
}

type FaultyEndpoint struct {
	r         *io.PipeReader
	w         *io.PipeWriter
	blackhole atomic.Bool
	unblockCh chan struct{}
	closeOnce sync.Once
}

func NewFaultyDuplexPair() FaultyDuplexPair {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	return FaultyDuplexPair{
		Client: &FaultyEndpoint{r: s2cR, w: c2sW, unblockCh: make(chan struct{})},
		Server: &FaultyEndpoint{r: c2sR, w: s2cW, unblockCh: make(chan struct{})},
	}
}

func (e *FaultyEndpoint) SetBlackhole(active bool) {
	e.blackhole.Store(active)
}

func (e *FaultyEndpoint) Read(p []byte) (int, error) {
	if e.blackhole.Load() {
		<-e.unblockCh
		return 0, io.ErrClosedPipe
	}
	return e.r.Read(p)
}

func (e *FaultyEndpoint) Write(p []byte) (int, error) {
	if e.blackhole.Load() {
		// Swallow bytes silently just like a dead NAT/firewall blackhole!
		return len(p), nil
	}
	return e.w.Write(p)
}

func (e *FaultyEndpoint) Close() error {
	e.closeOnce.Do(func() {
		close(e.unblockCh)
		_ = e.r.Close()
		_ = e.w.Close()
	})
	return nil
}
