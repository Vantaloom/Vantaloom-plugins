// Package rawstream implements Vantaloom v3's 16-byte fixed-header zero-copy binary fast-lane
// for 100MB/s hot streams (PTY byte floods, hardware-encoded browser frames, large Blob slices)
// with 4-tier QoS preemption and scatter-gather writev emission.
package rawstream

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
)

const (
	// HeaderSize is the fixed 16-byte wire header size.
	HeaderSize = 16

	// MagicByte ('V') identifies a valid Vantaloom RawStream frame.
	MagicByte byte = 0x56

	// ProtocolVersion is the wire format version for RawStream v1.
	ProtocolVersion byte = 0x01

	// DefaultMaxPayloadBytes caps a single frame payload at 4 MiB to defeat length-bomb OOM attacks.
	DefaultMaxPayloadBytes uint32 = 4 * 1024 * 1024
)

// QosPriority encodes the 4-tier preemption priority on the wire (lower numeric value = higher urgency).
type QosPriority uint8

const (
	QosP0Interactive QosPriority = 0 // Keystrokes, mouse input, stop/cancel, urgent revocations
	QosP1Control     QosPriority = 1 // Interactive RPCs, live round text deltas, health heartbeats
	QosP2Throughput  QosPriority = 2 // Terminal bulk output, browser video frames, file reads
	QosP3Bulk        QosPriority = 3 // Multi-GB transfers, background indexing, silent updates
)

// FrameType identifies the control or data semantics of a RawStream frame.
type FrameType uint8

const (
	FrameData  FrameType = 0x01
	FrameOpen  FrameType = 0x02
	FrameAck   FrameType = 0x03
	FrameClose FrameType = 0x04
	FrameReset FrameType = 0x05
	FramePing  FrameType = 0x06
	FramePong  FrameType = 0x07
)

// FrameFlags carries bitmask modifiers in byte 3 of the header.
type FrameFlags uint8

const (
	FlagNone           FrameFlags = 0x00
	FlagFin            FrameFlags = 0x01
	FlagCompressedZstd FrameFlags = 0x02
	FlagUrgent         FrameFlags = 0x04
)

var (
	ErrInvalidMagic      = errors.New("rawstream: invalid frame magic byte")
	ErrUnsupportedVer    = errors.New("rawstream: unsupported protocol version")
	ErrInvalidFrameType  = errors.New("rawstream: invalid frame type")
	ErrPayloadTooLarge   = errors.New("rawstream: payload exceeds maximum allowed frame size")
	ErrQueueClosed       = errors.New("rawstream: priority writer closed")
	ErrBackpressureLimit = errors.New("rawstream: tier queue limit exceeded")
)

// Header represents the decoded 16-byte fixed wire header (value type, zero pointers, zero GC scan).
type Header struct {
	Qos        QosPriority
	Type       FrameType
	Flags      FrameFlags
	StreamID   uint32
	SeqOrAck   uint32
	PayloadLen uint32
}

// EncodeHeader writes h into dst without heap allocations.
func EncodeHeader(dst *[HeaderSize]byte, h Header) {
	dst[0] = MagicByte
	dst[1] = ProtocolVersion
	dst[2] = (byte(h.Qos&0x03) << 6) | byte(h.Type&0x3F)
	dst[3] = byte(h.Flags)
	binary.BigEndian.PutUint32(dst[4:8], h.StreamID)
	binary.BigEndian.PutUint32(dst[8:12], h.SeqOrAck)
	binary.BigEndian.PutUint32(dst[12:16], h.PayloadLen)
}

// DecodeHeader parses raw 16 bytes and validates magic, version, type, and maxPayloadBytes.
func DecodeHeader(src [HeaderSize]byte, maxPayloadBytes uint32) (Header, error) {
	return DecodeHeaderBytes(src[:], maxPayloadBytes)
}

// DecodeHeaderBytes parses the first 16 bytes of src without copying or escaping to heap.
func DecodeHeaderBytes(src []byte, maxPayloadBytes uint32) (Header, error) {
	if len(src) < HeaderSize {
		return Header{}, io.ErrUnexpectedEOF
	}
	if src[0] != MagicByte {
		return Header{}, fmt.Errorf("%w: got 0x%02x", ErrInvalidMagic, src[0])
	}
	if src[1] != ProtocolVersion {
		return Header{}, fmt.Errorf("%w: got %d", ErrUnsupportedVer, src[1])
	}
	qos := QosPriority((src[2] >> 6) & 0x03)
	ft := FrameType(src[2] & 0x3F)
	if ft < FrameData || ft > FramePong {
		return Header{}, fmt.Errorf("%w: got 0x%02x", ErrInvalidFrameType, uint8(ft))
	}
	limit := maxPayloadBytes
	if limit == 0 {
		limit = DefaultMaxPayloadBytes
	}
	length := binary.BigEndian.Uint32(src[12:16])
	if length > limit {
		return Header{}, fmt.Errorf("%w: %d > %d", ErrPayloadTooLarge, length, limit)
	}
	return Header{
		Qos:        qos,
		Type:       ft,
		Flags:      FrameFlags(src[3]),
		StreamID:   binary.BigEndian.Uint32(src[4:8]),
		SeqOrAck:   binary.BigEndian.Uint32(src[8:12]),
		PayloadLen: length,
	}, nil
}

// Tiered slab pools eliminate per-frame byte slice allocations on hot paths.
var (
	slab4K = sync.Pool{New: func() any { b := make([]byte, 4*1024); return &b }}
	slab64K = sync.Pool{New: func() any { b := make([]byte, 64*1024); return &b }}
	slab1M = sync.Pool{New: func() any { b := make([]byte, 1024*1024); return &b }}
	slab4M = sync.Pool{New: func() any { b := make([]byte, int(DefaultMaxPayloadBytes)); return &b }}
)

// AcquireSlab borrows a byte slice of exact length n backed by tiered pools when n <= 4MiB.
func AcquireSlab(n int) (buf []byte, release func()) {
	if n == 0 {
		return nil, noopRelease
	}
	switch {
	case n <= 4*1024:
		p := slab4K.Get().(*[]byte)
		return (*p)[:n], func() { slab4K.Put(p) }
	case n <= 64*1024:
		p := slab64K.Get().(*[]byte)
		return (*p)[:n], func() { slab64K.Put(p) }
	case n <= 1024*1024:
		p := slab1M.Get().(*[]byte)
		return (*p)[:n], func() { slab1M.Put(p) }
	case n <= int(DefaultMaxPayloadBytes):
		p := slab4M.Get().(*[]byte)
		return (*p)[:n], func() { slab4M.Put(p) }
	default:
		b := make([]byte, n)
		return b, noopRelease
	}
}

func noopRelease() {}

// WriteFrame writes a single RawStream header + payload to w.
// If w implements net.Buffers writer (e.g., *net.TCPConn / *net.UnixConn), writev avoids copying payload.
func WriteFrame(w io.Writer, h Header, payload []byte) error {
	h.PayloadLen = uint32(len(payload))
	var hdr [HeaderSize]byte
	EncodeHeader(&hdr, h)
	if len(payload) == 0 {
		_, err := w.Write(hdr[:])
		return err
	}
	if isWritevCapable(w) {
		bufs := net.Buffers{hdr[:], payload}
		_, err := bufs.WriteTo(w)
		return err
	}
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err := w.Write(payload)
	return err
}

func isWritevCapable(w io.Writer) bool {
	switch w.(type) {
	case *net.TCPConn, *net.UnixConn:
		return true
	default:
		return false
	}
}

// ReadFramePooled reads a complete frame from r into a pooled slab buffer.
// Caller MUST invoke release() once done processing payload.
func ReadFramePooled(r io.Reader, maxPayloadBytes uint32) (Header, []byte, func(), error) {
	var rawHdr [HeaderSize]byte
	if _, err := io.ReadFull(r, rawHdr[:]); err != nil {
		return Header{}, nil, noopRelease, err
	}
	hdr, err := DecodeHeader(rawHdr, maxPayloadBytes)
	if err != nil {
		return Header{}, nil, noopRelease, err
	}
	if hdr.PayloadLen == 0 {
		return hdr, nil, noopRelease, nil
	}
	buf, rel := AcquireSlab(int(hdr.PayloadLen))
	if _, err := io.ReadFull(r, buf); err != nil {
		rel()
		return Header{}, nil, noopRelease, err
	}
	return hdr, buf, rel, nil
}

// ReadFrameInto reads a complete frame using caller-supplied scratch buffer (resized only if too small),
// reusing scratch[:HeaderSize] for header wire read to eliminate io.Reader interface escape (0 allocs/op).
func ReadFrameInto(r io.Reader, maxPayloadBytes uint32, scratch []byte) (Header, []byte, error) {
	if cap(scratch) < HeaderSize {
		scratch = make([]byte, HeaderSize)
	}
	hdrBuf := scratch[:HeaderSize]
	if _, err := io.ReadFull(r, hdrBuf); err != nil {
		return Header{}, scratch[:0], err
	}
	hdr, err := DecodeHeaderBytes(hdrBuf, maxPayloadBytes)
	if err != nil {
		return Header{}, scratch[:0], err
	}
	n := int(hdr.PayloadLen)
	if cap(scratch) < n {
		scratch = make([]byte, n)
	} else {
		scratch = scratch[:n]
	}
	if n > 0 {
		if _, err := io.ReadFull(r, scratch); err != nil {
			return Header{}, scratch[:0], err
		}
	}
	return hdr, scratch, nil
}

type queuedFrame struct {
	hdr     Header
	payload []byte
	release func()
}

// PriorityScheduler multiplexes outbound frames across 4 QoS tiers with strict P0 preemption
// and weighted deficit quotas for P1/P2/P3 so P0 interactive actions never stall behind bulk transfers.
type PriorityScheduler struct {
	mu       sync.Mutex
	cond     *sync.Cond
	queues   [4][]queuedFrame
	heads    [4]int
	maxDepth [4]int
	closed   bool
}

// NewPriorityScheduler constructs a 4-tier QoS scheduler.
func NewPriorityScheduler(maxPerTier int) *PriorityScheduler {
	if maxPerTier <= 0 {
		maxPerTier = 4096
	}
	s := &PriorityScheduler{
		maxDepth: [4]int{maxPerTier * 2, maxPerTier, maxPerTier, maxPerTier},
	}
	s.cond = sync.NewCond(&s.mu)
	return s
}

// Enqueue copies payload into a pooled slab and schedules the frame at its QoS tier.
func (s *PriorityScheduler) Enqueue(h Header, payload []byte) error {
	tier := int(h.Qos & 0x03)
	h.PayloadLen = uint32(len(payload))
	buf, rel := AcquireSlab(len(payload))
	copy(buf, payload)

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		rel()
		return ErrQueueClosed
	}
	activeLen := len(s.queues[tier]) - s.heads[tier]
	if activeLen >= s.maxDepth[tier] {
		s.mu.Unlock()
		rel()
		return ErrBackpressureLimit
	}
	s.queues[tier] = append(s.queues[tier], queuedFrame{hdr: h, payload: buf, release: rel})
	s.cond.Signal()
	s.mu.Unlock()
	return nil
}

func (s *PriorityScheduler) popLocked(tier int) queuedFrame {
	idx := s.heads[tier]
	item := s.queues[tier][idx]
	s.queues[tier][idx] = queuedFrame{}
	s.heads[tier] = idx + 1
	if s.heads[tier] >= len(s.queues[tier]) {
		s.queues[tier] = s.queues[tier][:0]
		s.heads[tier] = 0
	} else if s.heads[tier] >= 256 && s.heads[tier]*2 >= len(s.queues[tier]) {
		rem := copy(s.queues[tier], s.queues[tier][s.heads[tier]:])
		clear(s.queues[tier][rem:])
		s.queues[tier] = s.queues[tier][:rem]
		s.heads[tier] = 0
	}
	return item
}

func (s *PriorityScheduler) hasAnyLocked() bool {
	for t := 0; t < 4; t++ {
		if len(s.queues[t]) > s.heads[t] {
			return true
		}
	}
	return false
}

// DrainTo continuously flushes frames to w, always draining P0 immediately before emitting any lower-tier frame,
// and interleaving P1:P2:P3 with 8:4:1 burst weights to guarantee fairness without starving P1/P2.
func (s *PriorityScheduler) DrainTo(w io.Writer) error {
	weights := [4]int{0, 8, 4, 1}
	cursorTier := 1
	burstLeft := weights[cursorTier]

	for {
		s.mu.Lock()
		for !s.hasAnyLocked() && !s.closed {
			s.cond.Wait()
		}
		if !s.hasAnyLocked() && s.closed {
			s.mu.Unlock()
			return nil
		}

		var next queuedFrame
		// Strict priority for P0_INTERACTIVE: always preempt everything else.
		if len(s.queues[QosP0Interactive]) > s.heads[QosP0Interactive] {
			next = s.popLocked(int(QosP0Interactive))
		} else {
			for scanned := 0; scanned < 6; scanned++ {
				if len(s.queues[cursorTier]) > s.heads[cursorTier] && burstLeft > 0 {
					next = s.popLocked(cursorTier)
					burstLeft--
					if burstLeft == 0 {
						cursorTier = (cursorTier % 3) + 1
						burstLeft = weights[cursorTier]
					}
					break
				}
				cursorTier = (cursorTier % 3) + 1
				burstLeft = weights[cursorTier]
			}
		}
		s.mu.Unlock()

		err := WriteFrame(w, next.hdr, next.payload)
		next.release()
		if err != nil {
			return err
		}
	}
}

// Close stops accepting new frames and wakes DrainTo to finish flushing queued items.
func (s *PriorityScheduler) Close() {
	s.mu.Lock()
	s.closed = true
	s.cond.Broadcast()
	s.mu.Unlock()
}
