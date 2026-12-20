package proto_test

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	kernelv1 "vantaloom.dev/proto/gen/vantaloom/kernel/v1"
	"vantaloom.dev/proto/rawstream"
	"vantaloom.dev/proto/vtcodec"

	"google.golang.org/protobuf/proto"
)

func sampleTopicFrame() *kernelv1.SubscribeTopicsResponse {
	return &kernelv1.SubscribeTopicsResponse{
		Kind:         kernelv1.TopicDeliveryKind_TOPIC_DELIVERY_KIND_DELTA,
		Topic:        "conversations.live-round",
		Seq:          987654,
		BootId:       "boot-2026-12-05-node-local",
		ServerUnixMs: 1796480000123,
		Delta: &commonv1.EntityDeltaHeader{
			StreamSeq:        987654,
			Op:               commonv1.DeltaOp_DELTA_OP_PATCH,
			EntityId:         "evt-tool-call-499999",
			EntityRevision:   42,
			OccurredAtUnixMs: 1796480000120,
		},
		ContentType: "application/json",
		Payload:     []byte(`{"status":"completed","durationMs":18,"outputBlobId":"blob-99182","lineCount":128}`),
	}
}

func TestVTCodecWireEquivalence(t *testing.T) {
	codec := &vtcodec.Codec{}
	orig := sampleTopicFrame()

	vtBytes, err := codec.Marshal(orig)
	if err != nil {
		t.Fatalf("vtcodec Marshal failed: %v", err)
	}

	stdDecoded := &kernelv1.SubscribeTopicsResponse{}
	if err := proto.Unmarshal(vtBytes, stdDecoded); err != nil {
		t.Fatalf("standard proto.Unmarshal failed on vtcodec output: %v", err)
	}
	if !orig.EqualVT(stdDecoded) {
		t.Fatalf("roundtrip mismatch between vtcodec and standard proto")
	}

	stdBytes, err := proto.Marshal(orig)
	if err != nil {
		t.Fatalf("standard proto.Marshal failed: %v", err)
	}
	vtDecoded := &kernelv1.SubscribeTopicsResponse{}
	if err := codec.Unmarshal(stdBytes, vtDecoded); err != nil {
		t.Fatalf("vtcodec Unmarshal failed on standard output: %v", err)
	}
	if !orig.EqualVT(vtDecoded) {
		t.Fatalf("vtcodec Unmarshal mismatch")
	}
}

func TestRawStreamSecurityGuardsAndZeroAllocs(t *testing.T) {
	// 1. Reject invalid magic
	var badMagic [rawstream.HeaderSize]byte
	badMagic[0] = 0x00
	badMagic[1] = rawstream.ProtocolVersion
	if _, err := rawstream.DecodeHeader(badMagic, 0); !errors.Is(err, rawstream.ErrInvalidMagic) {
		t.Fatalf("expected ErrInvalidMagic, got %v", err)
	}

	// 2. Reject unsupported version
	var badVer [rawstream.HeaderSize]byte
	rawstream.EncodeHeader(&badVer, rawstream.Header{Type: rawstream.FrameData})
	badVer[1] = 0x99
	if _, err := rawstream.DecodeHeader(badVer, 0); !errors.Is(err, rawstream.ErrUnsupportedVer) {
		t.Fatalf("expected ErrUnsupportedVer, got %v", err)
	}

	// 3. Reject 4GB length-bomb OOM attack at byte 16 without allocating payload slice
	var bomb [rawstream.HeaderSize]byte
	rawstream.EncodeHeader(&bomb, rawstream.Header{
		Qos:        rawstream.QosP3Bulk,
		Type:       rawstream.FrameData,
		StreamID:   7,
		PayloadLen: 0xFFFFFFFF,
	})
	if _, _, _, err := rawstream.ReadFramePooled(bytes.NewReader(bomb[:]), rawstream.DefaultMaxPayloadBytes); !errors.Is(err, rawstream.ErrPayloadTooLarge) {
		t.Fatalf("expected ErrPayloadTooLarge on 4GB bomb frame, got %v", err)
	}

	// 4. Verify zero-allocation steady-state ReadFrameInto path
	payload := bytes.Repeat([]byte("V"), 1024)
	var wire bytes.Buffer
	if err := rawstream.WriteFrame(&wire, rawstream.Header{
		Qos:      rawstream.QosP0Interactive,
		Type:     rawstream.FrameData,
		Flags:    rawstream.FlagUrgent,
		StreamID: 42,
		SeqOrAck: 9,
	}, payload); err != nil {
		t.Fatalf("WriteFrame failed: %v", err)
	}
	frameBytes := wire.Bytes()
	scratch := make([]byte, 2048)
	reader := bytes.NewReader(frameBytes)

	allocs := testing.AllocsPerRun(200, func() {
		reader.Reset(frameBytes)
		hdr, body, err := rawstream.ReadFrameInto(reader, rawstream.DefaultMaxPayloadBytes, scratch)
		if err != nil || hdr.StreamID != 42 || len(body) != 1024 {
			t.Fatalf("unexpected ReadFrameInto result: err=%v hdr=%+v len=%d", err, hdr, len(body))
		}
	})
	if allocs != 0 {
		t.Fatalf("expected 0 allocs/op for steady-state ReadFrameInto, got %v", allocs)
	}
}

func TestExtreme100kFramesAndP0Preemption(t *testing.T) {
	const totalFrames = 100_000
	const p0Frames = 1_000
	sched := rawstream.NewPriorityScheduler(totalFrames + 1024)

	// Pre-load 5,000 P3 bulk frames while reader has not started yet, then enqueue a P0 frame:
	// the very first frame emitted MUST be the P0 interactive frame!
	bulkBody := bytes.Repeat([]byte("B"), 256)
	for i := 0; i < 5000; i++ {
		if err := sched.Enqueue(rawstream.Header{
			Qos:      rawstream.QosP3Bulk,
			Type:     rawstream.FrameData,
			StreamID: 3,
			SeqOrAck: uint32(i),
		}, bulkBody); err != nil {
			t.Fatalf("pre-enqueue P3 failed: %v", err)
		}
	}
	if err := sched.Enqueue(rawstream.Header{
		Qos:      rawstream.QosP0Interactive,
		Type:     rawstream.FrameData,
		Flags:    rawstream.FlagUrgent,
		StreamID: 1,
		SeqOrAck: 777777,
	}, []byte("CTRL_C")); err != nil {
		t.Fatalf("enqueue P0 failed: %v", err)
	}

	pr, pw := io.Pipe()
	var writerErr error
	var writerWG sync.WaitGroup
	writerWG.Add(1)
	go func() {
		defer writerWG.Done()
		writerErr = sched.DrainTo(pw)
		_ = pw.Close()
	}()

	// Concurrent producers push remaining frames up to 100,000 total across P0..P3
	remaining := totalFrames - 5001
	var prodWG sync.WaitGroup
	const workers = 4
	perWorker := remaining / workers
	extra := remaining % workers

	for w := 0; w < workers; w++ {
		count := perWorker
		if w == 0 {
			count += extra
		}
		prodWG.Add(1)
		go func(workerID, n int) {
			defer prodWG.Done()
			p0Quota := (p0Frames - 1) / workers
			if workerID == 0 {
				p0Quota += (p0Frames - 1) % workers
			}
			for i := 0; i < n; i++ {
				qos := rawstream.QosPriority((i % 3) + 1)
				if i < p0Quota {
					qos = rawstream.QosP0Interactive
				}
				if err := sched.Enqueue(rawstream.Header{
					Qos:      qos,
					Type:     rawstream.FrameData,
					StreamID: uint32(workerID + 10),
					SeqOrAck: uint32(i),
				}, bulkBody[:64]); err != nil {
					t.Errorf("worker %d enqueue failed: %v", workerID, err)
					return
				}
			}
		}(w, count)
	}

	go func() {
		prodWG.Wait()
		sched.Close()
	}()

	var received int64
	var receivedP0 int64
	firstChecked := false
	scratch := make([]byte, 1024)

	for {
		hdr, _, err := rawstream.ReadFrameInto(pr, rawstream.DefaultMaxPayloadBytes, scratch)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("ReadFrameInto failed after %d frames: %v", received, err)
		}
		if !firstChecked {
			firstChecked = true
			if hdr.Qos != rawstream.QosP0Interactive || hdr.SeqOrAck != 777777 {
				t.Fatalf("P0 preemption violated: first emitted frame was %+v instead of P0 seq 777777", hdr)
			}
		}
		if hdr.Qos == rawstream.QosP0Interactive {
			atomic.AddInt64(&receivedP0, 1)
		}
		atomic.AddInt64(&received, 1)
	}

	writerWG.Wait()
	if writerErr != nil {
		t.Fatalf("DrainTo returned error: %v", writerErr)
	}
	if received != totalFrames {
		t.Fatalf("expected %d total frames, got %d", totalFrames, received)
	}
	if receivedP0 != p0Frames {
		t.Fatalf("expected %d P0 frames, got %d", p0Frames, receivedP0)
	}
}

func BenchmarkVTCodecMarshalAppend(b *testing.B) {
	codec := &vtcodec.Codec{}
	msg := sampleTopicFrame()
	dst := make([]byte, 0, 512)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := codec.MarshalAppend(dst[:0], msg)
		if err != nil || len(out) == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkReflectProtoMarshal(b *testing.B) {
	msg := sampleTopicFrame()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, err := proto.Marshal(msg)
		if err != nil || len(out) == 0 {
			b.Fatal(err)
		}
	}
}

func BenchmarkRawStreamDecodeInto64KB(b *testing.B) {
	payload := bytes.Repeat([]byte("X"), 64*1024)
	var wire bytes.Buffer
	_ = rawstream.WriteFrame(&wire, rawstream.Header{
		Qos:      rawstream.QosP2Throughput,
		Type:     rawstream.FrameData,
		StreamID: 1,
		SeqOrAck: 1,
	}, payload)
	raw := wire.Bytes()
	reader := bytes.NewReader(raw)
	scratch := make([]byte, 64*1024)

	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		reader.Reset(raw)
		if _, _, err := rawstream.ReadFrameInto(reader, rawstream.DefaultMaxPayloadBytes, scratch); err != nil {
			b.Fatal(err)
		}
	}
}
