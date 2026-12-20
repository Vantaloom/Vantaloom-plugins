package loomwire

import (
	"io"
	"net"
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

type syntheticAddr string

func (a syntheticAddr) Network() string { return "loomtunnel" }
func (a syntheticAddr) String() string  { return string(a) }

// StreamNetConn adapts any full-duplex `io.ReadWriteCloser` (such as a spliced QUIC stream or h2c stream)
// into a standard `net.Conn` so `crypto/tls` (TLS 1.3 mTLS) and `yamux` run directly over multi-hop tunnels.
type StreamNetConn struct {
	rwc        io.ReadWriteCloser
	localAddr  net.Addr
	remoteAddr net.Addr

	mu           sync.Mutex
	readDeadline time.Time
}

func NewStreamNetConn(rwc io.ReadWriteCloser, localID, remoteID string) *StreamNetConn {
	if localID == "" {
		localID = "local"
	}
	if remoteID == "" {
		remoteID = "remote"
	}
	return &StreamNetConn{
		rwc:        rwc,
		localAddr:  syntheticAddr(localID),
		remoteAddr: syntheticAddr(remoteID),
	}
}

func (c *StreamNetConn) Read(b []byte) (int, error)  { return c.rwc.Read(b) }
func (c *StreamNetConn) Write(b []byte) (int, error) { return c.rwc.Write(b) }
func (c *StreamNetConn) Close() error {
	if sr, ok := c.rwc.(interface{ CancelReadSide() }); ok {
		sr.CancelReadSide()
	}
	return c.rwc.Close()
}
func (c *StreamNetConn) LocalAddr() net.Addr  { return c.localAddr }
func (c *StreamNetConn) RemoteAddr() net.Addr { return c.remoteAddr }

func (c *StreamNetConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDeadline = t
	c.mu.Unlock()
	if dc, ok := c.rwc.(interface{ SetDeadline(time.Time) error }); ok {
		return dc.SetDeadline(t)
	}
	return nil
}

func (c *StreamNetConn) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.readDeadline = t
	c.mu.Unlock()
	if dc, ok := c.rwc.(interface{ SetReadDeadline(time.Time) error }); ok {
		return dc.SetReadDeadline(t)
	}
	return nil
}

func (c *StreamNetConn) SetWriteDeadline(t time.Time) error {
	if dc, ok := c.rwc.(interface{ SetWriteDeadline(time.Time) error }); ok {
		return dc.SetWriteDeadline(t)
	}
	return nil
}

// DefaultTunnelYamuxConfig returns a high-throughput, low-latency Yamux config for end-to-end TLS 1.3 multi-hop sessions.
func DefaultTunnelYamuxConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.AcceptBacklog = 512
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 15 * time.Second
	cfg.ConnectionWriteTimeout = 20 * time.Second
	cfg.MaxStreamWindowSize = 4 * 1024 * 1024
	cfg.LogOutput = io.Discard
	return cfg
}

// SpliceBidirectional pipes two streams concurrently in both directions and tears down both cleanly when either side finishes.
func SpliceBidirectional(a, b io.ReadWriteCloser) {
	cancelRead := func(rwc io.ReadWriteCloser) {
		if sr, ok := rwc.(StreamReadWriteCloser); ok {
			sr.CancelReadSide()
		}
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		buf := make([]byte, 32*1024)
		_, _ = io.CopyBuffer(b, a, buf)
		_ = b.Close()
		cancelRead(a)
	}()
	go func() {
		defer wg.Done()
		buf := make([]byte, 32*1024)
		_, _ = io.CopyBuffer(a, b, buf)
		_ = a.Close()
		cancelRead(b)
	}()
	wg.Wait()
}
