package loomwire

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

type fakeDuplexStream struct {
	rxBuf       bytes.Buffer
	txBuf       bytes.Buffer
	readErr     error
	writeErr    error
	canceled    bool
	writeClosed bool
}

func (f *fakeDuplexStream) Read(p []byte) (int, error) {
	if f.rxBuf.Len() > 0 {
		return f.rxBuf.Read(p)
	}
	if f.readErr != nil {
		return 0, f.readErr
	}
	return 0, io.EOF
}

func (f *fakeDuplexStream) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.txBuf.Write(p)
}

func (f *fakeDuplexStream) CancelReadSide() {
	f.canceled = true
}

func (f *fakeDuplexStream) Close() error {
	f.writeClosed = true
	return nil
}

func TestTrafficTrackerHalfDuplexStreamLifecycleAndRates(t *testing.T) {
	var closedBytes uint64
	var closedErr bool
	tracker := NewTrafficTracker(func(peerID string, bytesTransferred, _ uint64, hadErr bool) {
		if peerID == "node-peer-b" {
			closedBytes = bytesTransferred
			closedErr = hadErr
		}
	})

	raw := &fakeDuplexStream{}
	raw.rxBuf.Write(bytes.Repeat([]byte("R"), 40_000))
	st := tracker.WrapStream("node-peer-b", raw)

	t0 := int64(1_000_000)
	snapOpen := tracker.PeerProtoAt("node-peer-b", t0)
	if snapOpen.GetActiveStreams() != 1 || snapOpen.GetTotalStreams() != 1 {
		t.Fatalf("expected 1 active & 1 total stream on wrap, got active=%d total=%d", snapOpen.GetActiveStreams(), snapOpen.GetTotalStreams())
	}

	// Outbound half-close (`Close()` closes send side while receive side is still streaming)
	if _, err := st.Write(bytes.Repeat([]byte("T"), 20_000)); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	_ = st.Close()
	snapHalf := tracker.PeerProtoAt("node-peer-b", t0+100)
	if snapHalf.GetActiveStreams() != 1 {
		t.Fatalf("half-closed stream must remain active until read side finishes, got active=%d", snapHalf.GetActiveStreams())
	}

	// Read full response until EOF -> releases active stream
	got, err := io.ReadAll(st)
	if err != nil || len(got) != 40_000 {
		t.Fatalf("read failed: len=%d err=%v", len(got), err)
	}

	snapDone := tracker.PeerProtoAt("node-peer-b", t0+500)
	if snapDone.GetActiveStreams() != 0 {
		t.Fatalf("expected 0 active streams after read EOF + write Close, got %d", snapDone.GetActiveStreams())
	}
	if snapDone.GetTxBytes() != 20_000 || snapDone.GetRxBytes() != 40_000 {
		t.Fatalf("unexpected cumulative bytes tx=%d rx=%d", snapDone.GetTxBytes(), snapDone.GetRxBytes())
	}
	if snapDone.GetTxBytesPerSec() == 0 || snapDone.GetRxBytesPerSec() == 0 {
		t.Fatalf("expected non-zero EWMA rates after 500ms transfer window, got tx/s=%d rx/s=%d", snapDone.GetTxBytesPerSec(), snapDone.GetRxBytesPerSec())
	}
	if closedBytes != 60_000 || closedErr {
		t.Fatalf("unexpected close observer bytes=%d hadErr=%v", closedBytes, closedErr)
	}

	// After >=2.5s idle with 0 active streams, live rate decays cleanly to 0 while preserving cumulative bytes.
	snapIdle := tracker.PeerProtoAt("node-peer-b", t0+3500)
	if snapIdle.GetTxBytesPerSec() != 0 || snapIdle.GetRxBytesPerSec() != 0 {
		t.Fatalf("expected 0 B/s after idle window, got tx/s=%d rx/s=%d", snapIdle.GetTxBytesPerSec(), snapIdle.GetRxBytesPerSec())
	}
	if snapIdle.GetTxBytes() != 20_000 || snapIdle.GetRxBytes() != 40_000 {
		t.Fatalf("cumulative bytes must persist across idle decay")
	}
}

func TestTrafficTrackerSingleErrorPerStreamAndSum(t *testing.T) {
	tracker := NewTrafficTracker()
	boom := errors.New("broken pipe")
	raw := &fakeDuplexStream{readErr: boom, writeErr: boom}
	st := tracker.WrapStream("node-err", raw)

	_, _ = st.Write([]byte("hello"))
	buf := make([]byte, 16)
	_, _ = st.Read(buf)
	st.CancelReadSide()
	_ = st.Close()

	s1 := tracker.PeerProto("node-err")
	if s1.GetErrorCount() != 1 || s1.GetActiveStreams() != 0 {
		t.Fatalf("expected 1 deduplicated stream error and 0 active streams, got errs=%d active=%d", s1.GetErrorCount(), s1.GetActiveStreams())
	}
	tracker.RecordError("node-err")
	s2 := tracker.PeerProto("node-err")
	if s2.GetErrorCount() != 2 {
		t.Fatalf("expected RecordError to bump error_count to 2, got %d", s2.GetErrorCount())
	}
	sum := SumTrafficStats(s1, s2)
	if sum.GetErrorCount() != 3 || sum.GetTotalStreams() != 2 {
		t.Fatalf("unexpected SumTrafficStats: %+v", sum)
	}
}

func TestTrafficTrackerLengthFramedAndStreamNetConnReleaseActiveStreams(t *testing.T) {
	tracker := NewTrafficTracker()

	// 1. Length-framed stream (e.g. topology gossip) where peer still has unread buffered bytes / no EOF read yet:
	// CancelReadSide() + Close() must immediately drop ActiveStreams back to 0.
	rawGossip := &fakeDuplexStream{}
	rawGossip.rxBuf.Write([]byte("framed-payload-plus-trailing"))
	gossipSt := tracker.WrapStream("node-gossip", rawGossip)
	oneByte := make([]byte, 6)
	if _, err := gossipSt.Read(oneByte); err != nil {
		t.Fatalf("partial framed read: %v", err)
	}
	gossipSt.CancelReadSide()
	_ = gossipSt.Close()
	if got := tracker.PeerProto("node-gossip").GetActiveStreams(); got != 0 {
		t.Fatalf("expected 0 active streams after CancelReadSide+Close without EOF, got %d", got)
	}

	// 2. StreamNetConn full-duplex net.Conn.Close() must release both read & write sides of metered stream.
	rawTunnel := &fakeDuplexStream{}
	rawTunnel.rxBuf.Write([]byte("encrypted-tls-bytes"))
	netConn := NewStreamNetConn(tracker.WrapStream("node-tunnel", rawTunnel), "local", "node-tunnel")
	if _, err := netConn.Write([]byte("client-hello")); err != nil {
		t.Fatalf("netConn write: %v", err)
	}
	_ = netConn.Close()
	if got := tracker.PeerProto("node-tunnel").GetActiveStreams(); got != 0 {
		t.Fatalf("expected 0 active streams after StreamNetConn.Close(), got %d", got)
	}
}
