package loomwire

import (
	"errors"
	"io"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	loomnetv1 "vantaloom.dev/proto/gen/vantaloom/plugins/loomnet/v1"
)

const (
	trafficRateMinSampleMs = 200
	trafficRateIdleResetMs = 2500
)

// StreamCloseObserver is invoked once when a metered stream closes so `RouteBook` can learn real throughput.
type StreamCloseObserver func(peerID string, bytesTransferred uint64, durationMs uint64, hadErr bool)

type peerTrafficBucket struct {
	txBytes       atomic.Uint64
	rxBytes       atomic.Uint64
	activeStreams atomic.Int32
	totalStreams  atomic.Uint64
	errorCount    atomic.Uint64

	rateMu     sync.Mutex
	lastTickMs int64
	lastTx     uint64
	lastRx     uint64
	ewmaTxBps  float64 // bytes/sec
	ewmaRxBps  float64 // bytes/sec
}

func (b *peerTrafficBucket) snapshot(nowMs int64) *loomnetv1.LoomTrafficStats {
	tx := b.txBytes.Load()
	rx := b.rxBytes.Load()
	act := max(int32(0), b.activeStreams.Load())
	tot := b.totalStreams.Load()
	errs := b.errorCount.Load()

	b.rateMu.Lock()
	if b.lastTickMs == 0 || nowMs < b.lastTickMs {
		b.lastTickMs = nowMs
		b.lastTx = tx
		b.lastRx = rx
	} else if elapsedMs := nowMs - b.lastTickMs; elapsedMs >= trafficRateMinSampleMs {
		dTx := uint64(0)
		if tx > b.lastTx {
			dTx = tx - b.lastTx
		}
		dRx := uint64(0)
		if rx > b.lastRx {
			dRx = rx - b.lastRx
		}
		instTx := float64(dTx*1000) / float64(elapsedMs)
		instRx := float64(dRx*1000) / float64(elapsedMs)

		if dTx == 0 && dRx == 0 && elapsedMs >= trafficRateIdleResetMs && act == 0 {
			b.ewmaTxBps = 0
			b.ewmaRxBps = 0
		} else {
			if b.ewmaTxBps <= 1 {
				b.ewmaTxBps = instTx
			} else {
				b.ewmaTxBps = 0.55*b.ewmaTxBps + 0.45*instTx
			}
			if b.ewmaRxBps <= 1 {
				b.ewmaRxBps = instRx
			} else {
				b.ewmaRxBps = 0.55*b.ewmaRxBps + 0.45*instRx
			}
			if b.ewmaTxBps < 8 {
				b.ewmaTxBps = 0
			}
			if b.ewmaRxBps < 8 {
				b.ewmaRxBps = 0
			}
		}
		b.lastTickMs = nowMs
		b.lastTx = tx
		b.lastRx = rx
	}
	txRate := uint64(math.Round(b.ewmaTxBps))
	rxRate := uint64(math.Round(b.ewmaRxBps))
	b.rateMu.Unlock()

	return &loomnetv1.LoomTrafficStats{
		TxBytes:       tx,
		RxBytes:       rx,
		TxBytesPerSec: txRate,
		RxBytesPerSec: rxRate,
		ActiveStreams: uint32(act),
		TotalStreams:  tot,
		ErrorCount:    errs,
	}
}

// TrafficTracker normalizes stream-level telemetry across `lan`, `p2p`, `direct`, and `mesh` transports
// using lock-free atomic counters on the data path and sliding EWMA byte-rate estimation on snapshot reads.
type TrafficTracker struct {
	mu      sync.RWMutex
	peers   map[string]*peerTrafficBucket
	onClose StreamCloseObserver
}

func NewTrafficTracker(onClose ...StreamCloseObserver) *TrafficTracker {
	var obs StreamCloseObserver
	if len(onClose) > 0 {
		obs = onClose[0]
	}
	return &TrafficTracker{
		peers:   make(map[string]*peerTrafficBucket),
		onClose: obs,
	}
}

func (t *TrafficTracker) bucketFor(peerID string) *peerTrafficBucket {
	key := strings.TrimSpace(peerID)
	if key == "" {
		return nil
	}
	t.mu.RLock()
	b := t.peers[key]
	t.mu.RUnlock()
	if b != nil {
		return b
	}
	t.mu.Lock()
	b = t.peers[key]
	if b == nil {
		b = &peerTrafficBucket{}
		t.peers[key] = b
	}
	t.mu.Unlock()
	return b
}

// RecordError increments the transport/RPC error counter for `peerID`.
func (t *TrafficTracker) RecordError(peerID string) {
	if t == nil {
		return
	}
	if b := t.bucketFor(peerID); b != nil {
		b.errorCount.Add(1)
	}
}

// WrapStream instruments an open bidirectional stream `st` for `peerID`.
func (t *TrafficTracker) WrapStream(peerID string, st StreamReadWriteCloser) StreamReadWriteCloser {
	if t == nil || st == nil {
		return st
	}
	b := t.bucketFor(peerID)
	if b == nil {
		return st
	}
	b.activeStreams.Add(1)
	b.totalStreams.Add(1)
	return &meteredStream{
		inner:     st,
		peerID:    peerID,
		bucket:    b,
		startedAt: time.Now(),
		onClose:   t.onClose,
	}
}

// PeerProto returns a snapshot of current-session cumulative & real-time rate metrics for `peerID`.
func (t *TrafficTracker) PeerProto(peerID string) *loomnetv1.LoomTrafficStats {
	return t.PeerProtoAt(peerID, time.Now().UnixMilli())
}

// PeerProtoAt evaluates traffic stats at an explicit timestamp `nowMs` (deterministic in tests).
func (t *TrafficTracker) PeerProtoAt(peerID string, nowMs int64) *loomnetv1.LoomTrafficStats {
	if t == nil {
		return &loomnetv1.LoomTrafficStats{}
	}
	key := strings.TrimSpace(peerID)
	t.mu.RLock()
	b := t.peers[key]
	t.mu.RUnlock()
	if b == nil {
		return &loomnetv1.LoomTrafficStats{}
	}
	return b.snapshot(nowMs)
}

// SumTrafficStats aggregates multiple `LoomTrafficStats` pointers into one combined summary.
func SumTrafficStats(items ...*loomnetv1.LoomTrafficStats) *loomnetv1.LoomTrafficStats {
	out := &loomnetv1.LoomTrafficStats{}
	for _, it := range items {
		if it == nil {
			continue
		}
		out.TxBytes += it.GetTxBytes()
		out.RxBytes += it.GetRxBytes()
		out.TxBytesPerSec += it.GetTxBytesPerSec()
		out.RxBytesPerSec += it.GetRxBytesPerSec()
		out.ActiveStreams += it.GetActiveStreams()
		out.TotalStreams += it.GetTotalStreams()
		out.ErrorCount += it.GetErrorCount()
	}
	return out
}

type meteredStream struct {
	inner     StreamReadWriteCloser
	peerID    string
	bucket    *peerTrafficBucket
	startedAt time.Time
	onClose   StreamCloseObserver

	streamTx    atomic.Uint64
	streamRx    atomic.Uint64
	errFlag     atomic.Bool
	readClosed  atomic.Bool
	writeClosed atomic.Bool
	closeOnce   sync.Once
}

func (m *meteredStream) markErr(err error) {
	if err == nil || errors.Is(err, io.EOF) {
		return
	}
	if m.errFlag.CompareAndSwap(false, true) {
		m.bucket.errorCount.Add(1)
	}
}

func (m *meteredStream) maybeReleaseActive() {
	if !m.readClosed.Load() || !m.writeClosed.Load() {
		return
	}
	m.closeOnce.Do(func() {
		m.bucket.activeStreams.Add(-1)
		if m.onClose != nil {
			durMs := max(uint64(1), uint64(time.Since(m.startedAt).Milliseconds()))
			m.onClose(m.peerID, m.streamTx.Load()+m.streamRx.Load(), durMs, m.errFlag.Load())
		}
	})
}

func (m *meteredStream) Read(p []byte) (int, error) {
	n, err := m.inner.Read(p)
	if n > 0 {
		un := uint64(n)
		m.bucket.rxBytes.Add(un)
		m.streamRx.Add(un)
	}
	if err != nil {
		if !errors.Is(err, io.EOF) {
			m.markErr(err)
		}
		m.readClosed.Store(true)
		m.maybeReleaseActive()
	}
	return n, err
}

func (m *meteredStream) Write(p []byte) (int, error) {
	n, err := m.inner.Write(p)
	if n > 0 {
		un := uint64(n)
		m.bucket.txBytes.Add(un)
		m.streamTx.Add(un)
	}
	if err != nil {
		m.markErr(err)
	}
	return n, err
}

func (m *meteredStream) CancelReadSide() {
	m.inner.CancelReadSide()
	m.readClosed.Store(true)
	m.maybeReleaseActive()
}

func (m *meteredStream) Close() error {
	err := m.inner.Close()
	m.writeClosed.Store(true)
	m.maybeReleaseActive()
	return err
}
