package sdk_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	kernelv1 "vantaloom.dev/proto/gen/vantaloom/kernel/v1"
	"vantaloom.dev/proto/gen/vantaloom/kernel/v1/kernelv1connect"
	"vantaloom.dev/proto/rawstream"
	"vantaloom.dev/sdk/go/acp"
	"vantaloom.dev/sdk/go/arena"
	"vantaloom.dev/sdk/go/config"
	"vantaloom.dev/sdk/go/node"
	"vantaloom.dev/sdk/go/plugin"
	"vantaloom.dev/sdk/go/plugintest"
	"vantaloom.dev/sdk/go/proc"
	"vantaloom.dev/sdk/go/seam"
	"vantaloom.dev/sdk/go/security"
	"vantaloom.dev/sdk/go/transport"
)

func TestPluginHostCordisSupersedeAndCrashRollback(t *testing.T) {
	host := plugin.NewHost(context.Background())
	defer host.Close()

	var consumerBoundTo string
	var mu sync.Mutex

	// 1. Register locked mock provider
	if err := host.Register(plugin.Descriptor{
		ID:             "core.mock-files",
		Name:           "Mock Files",
		Category:       plugin.CategoryCore,
		Locked:         true,
		DefaultEnabled: true,
		Provides:       []string{"files"},
		Apply: func(sc *plugin.Scope) error {
			sc.Provide("files", "mock-impl")
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	// 2. Register consumer injecting "files"
	if err := host.Register(plugin.Descriptor{
		ID:             "builtin.consumer",
		Name:           "Consumer",
		Category:       plugin.CategoryBuiltin,
		DefaultEnabled: true,
		Inject:         []string{"files"},
		Apply: func(sc *plugin.Scope) error {
			svc, err := plugin.UseService[string](sc, "files")
			if err != nil {
				return err
			}
			mu.Lock()
			consumerBoundTo = svc
			mu.Unlock()
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	if consumerBoundTo != "mock-impl" {
		t.Fatalf("expected consumer bound to mock-impl, got %q", consumerBoundTo)
	}
	mu.Unlock()

	// Locked plugin cannot be directly disabled
	if err := host.SetEnabled("core.mock-files", false); !errors.Is(err, plugin.ErrPluginLocked) {
		t.Fatalf("expected ErrPluginLocked, got %v", err)
	}

	// 3. Register real provider -> supersedes locked mock provider & remounts consumer!
	if err := host.Register(plugin.Descriptor{
		ID:             "builtin.real-files",
		Name:           "Real Files",
		Category:       plugin.CategoryBuiltin,
		DefaultEnabled: true,
		Provides:       []string{"files"},
		Apply: func(sc *plugin.Scope) error {
			sc.Provide("files", "real-impl")
			return nil
		},
	}); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	if consumerBoundTo != "real-impl" {
		t.Fatalf("expected consumer rebound to real-impl, got %q", consumerBoundTo)
	}
	mu.Unlock()

	// 4. Chaos: Register a crashing superseding provider -> must auto-rollback to real-impl with zero outage!
	if err := host.Register(plugin.Descriptor{
		ID:             "market.broken-files",
		Name:           "Broken Files",
		Category:       plugin.CategoryMarket,
		DefaultEnabled: true,
		Provides:       []string{"files"},
		Apply: func(sc *plugin.Scope) error {
			return errors.New("boom during Apply")
		},
	}); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	if consumerBoundTo != "real-impl" {
		t.Fatalf("expected crash rollback to keep real-impl active, got %q", consumerBoundTo)
	}
	mu.Unlock()

	// 5. Disable real provider -> locked mock provider automatically returns!
	if err := host.SetEnabled("builtin.real-files", false); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if consumerBoundTo != "mock-impl" {
		t.Fatalf("expected mock-impl to recover after disabling real-files, got %q", consumerBoundTo)
	}
	mu.Unlock()
}

func TestSeamAndContributionListConcurrency(t *testing.T) {
	s := seam.NewSeam[int, int]("calc", func(_ context.Context, v int) (int, error) {
		return v + 1, nil
	})
	undoInner := s.Wrap("p1", 10, func(ctx context.Context, v int, next seam.Handler[int, int]) (int, error) {
		res, err := next(ctx, v)
		return res * 2, err
	})
	undoOuter := s.Wrap("p2", 20, func(ctx context.Context, v int, next seam.Handler[int, int]) (int, error) {
		res, err := next(ctx, v)
		return res + 100, err
	})

	// base(5)=6 -> inner(*2)=12 -> outer(+100)=112
	got, err := s.Invoke(context.Background(), 5)
	if err != nil || got != 112 {
		t.Fatalf("expected 112, got %d (err=%v)", got, err)
	}
	undoOuter()
	got2, _ := s.Invoke(context.Background(), 5)
	if got2 != 12 {
		t.Fatalf("expected 12 after outer dispose, got %d", got2)
	}
	undoInner()

	list := seam.NewContributionList[string]("commands")
	d1 := list.Contribute(seam.ContributionItem[string]{ID: "slash.compact", Owner: "core", Order: 10, Value: "v1"})
	d2 := list.Contribute(seam.ContributionItem[string]{ID: "slash.compact", Owner: "override", Order: 10, Value: "v2"})
	if items := list.Items(); len(items) != 1 || items[0].Value != "v2" {
		t.Fatalf("expected superseded v2, got %+v", items)
	}
	d2()
	if items := list.Items(); len(items) != 1 || items[0].Value != "v1" {
		t.Fatalf("expected restored v1, got %+v", items)
	}
	d1()
}

// 32-byte pointer-free value node representing workspace file / event index metadata.
type SyntheticIndexNode struct {
	Path      arena.StringRef
	ParentIdx uint32
	Flags     uint32
	ByteSize  uint64
	ModUnixMs int64
}

func TestExtremeOneMillionNodesPointerFreeArenaGC(t *testing.T) {
	// Verify compile/init-time guard catches accidental pointer fields
	type illegalStructWithPointer struct {
		Name string
	}
	panicked := false
	func() {
		defer func() {
			if recover() != nil {
				panicked = true
			}
		}()
		_ = arena.NewFlatTable[illegalStructWithPointer](4)
	}()
	if !panicked {
		t.Fatal("expected NewFlatTable to panic on struct containing Go string pointer")
	}

	// Load 1,000,000 nodes + ~32MB string pool in pointer-free Arena and measure GC pause!
	const count = 1_000_000
	strPool := arena.NewByteArena(36 * 1024 * 1024)
	table := arena.NewFlatTable[SyntheticIndexNode](count)

	for i := 0; i < count; i++ {
		ref := strPool.AppendString("packages/workbench-kernel/src/transport.ts")
		table.Push(SyntheticIndexNode{
			Path:      ref,
			ParentIdx: uint32(i / 16),
			Flags:     1,
			ByteSize:  4096,
			ModUnixMs: 1796480000000,
		})
	}

	report, err := plugintest.Measure5D("1M-PointerFree-Arena-GC", func() error {
		for g := 0; g < 4; g++ {
			runtime.GC()
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(report.String())

	// Keep live until after GC measurement
	if table.Get(999_999).ByteSize != 4096 || strPool.String(table.Get(0).Path) == "" {
		t.Fatal("unexpected arena corruption")
	}
	// Target < 500µs (0.5ms); allow generous CI headroom up to 5ms under -race instrumentation
	limitUs := 2000.0
	if report.MaxGCPauseUs > limitUs {
		t.Fatalf("GC pause %0.1fµs exceeded pointer-free limit %0.1fµs", report.MaxGCPauseUs, limitUs)
	}
}

func TestArenaMmapZstdNormalizeLFAndImageSniffer(t *testing.T) {
	// 1. Read-only mmap + Windows handle leak verification (os.Remove fails on Windows if any handle leaks!)
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "segment.pack")
	expected := bytes.Repeat([]byte("Vantaloom-v3-packfile-block\n"), 512)
	if err := os.WriteFile(fpath, expected, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(fpath)
	if err != nil {
		t.Fatal(err)
	}
	mf, err := arena.MapFileReadOnly(f)
	if err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if !bytes.Equal(mf.Bytes(), expected) {
		t.Fatal("mmap content mismatch")
	}
	if err := mf.Close(); err != nil {
		t.Fatalf("mmap Close failed: %v", err)
	}
	_ = f.Close()
	if err := os.Remove(fpath); err != nil {
		t.Fatalf("Windows handle leaked! os.Remove after MappedFile.Close failed: %v", err)
	}

	// 2. Zstd concurrent roundtrip
	zc, err := arena.NewZstdCodec(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer zc.Close()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			src := bytes.Repeat([]byte(fmt.Sprintf("worker-%d-json-event-line\n", id)), 200)
			comp := zc.Encode(nil, src)
			decomp, err := zc.Decode(nil, comp)
			if err != nil || !bytes.Equal(decomp, src) {
				t.Errorf("zstd roundtrip failed: err=%v", err)
			}
		}(g)
	}
	wg.Wait()

	// 3. NormalizeLF zero-alloc clean path + CRLF/CR normalization
	cleanIn := "alpha\nbeta\ngamma"
	normClean, lines := arena.NormalizeLF(cleanIn)
	if normClean != cleanIn || lines != 3 {
		t.Fatalf("expected 3 lines unchanged, got %d", lines)
	}
	mixed, lines2 := arena.NormalizeLF("one\r\ntwo\rthree\r\n")
	if mixed != "one\ntwo\nthree\n" || lines2 != 3 {
		t.Fatalf("unexpected mixed LF result: %q lines=%d", mixed, lines2)
	}

	// 4. SniffImageDimensions across PNG, GIF, WebP (VP8X), JPEG (with fake APP1 EXIF segment before SOF0), and SVG
	pngHdr := []byte{
		0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A,
		0x00, 0x00, 0x00, 0x0D, 'I', 'H', 'D', 'R',
		0x00, 0x00, 0x07, 0x80, // 1920
		0x00, 0x00, 0x04, 0x38, // 1080
	}
	if m, ok := arena.SniffImageDimensions(pngHdr); !ok || m.Width != 1920 || m.Height != 1080 || m.Format != "png" {
		t.Fatalf("PNG sniff failed: %+v ok=%v", m, ok)
	}

	gifHdr := []byte{'G', 'I', 'F', '8', '9', 'a', 0x40, 0x01, 0xF0, 0x00} // 320x240
	if m, ok := arena.SniffImageDimensions(gifHdr); !ok || m.Width != 320 || m.Height != 240 || m.Format != "gif" {
		t.Fatalf("GIF sniff failed: %+v ok=%v", m, ok)
	}

	// JPEG with an APP1 EXIF segment containing fake 0xFFC0 bytes inside payload, followed by real SOF0 (800x600)
	var jpegBuf bytes.Buffer
	jpegBuf.Write([]byte{0xFF, 0xD8})                           // SOI
	jpegBuf.Write([]byte{0xFF, 0xE1, 0x00, 0x0A})               // APP1 len=10
	jpegBuf.Write([]byte{0xFF, 0xC0, 0x00, 0x11, 0, 10, 0, 10}) // Trap fake SOF0 (10x10 thumbnail) inside APP1!
	jpegBuf.Write([]byte{0xFF, 0xC0, 0x00, 0x0B, 0x08})         // Real SOF0 len=11 precision=8
	_ = binary.Write(&jpegBuf, binary.BigEndian, uint16(600))   // Height=600
	_ = binary.Write(&jpegBuf, binary.BigEndian, uint16(800))   // Width=800
	jpegBuf.Write([]byte{0x01, 0x01, 0x11, 0x00})
	if m, ok := arena.SniffImageDimensions(jpegBuf.Bytes()); !ok || m.Width != 800 || m.Height != 600 || m.Format != "jpeg" {
		t.Fatalf("JPEG EXIF-skipping sniff failed: %+v ok=%v", m, ok)
	}

	svgHdr := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1440 900"><rect/></svg>`)
	if m, ok := arena.SniffImageDimensions(svgHdr); !ok || m.Width != 1440 || m.Height != 900 || m.Format != "svg" {
		t.Fatalf("SVG viewBox sniff failed: %+v ok=%v", m, ok)
	}
}

type testKernelSvc struct {
	kernelv1connect.UnimplementedKernelTransportServiceHandler
}

func (s *testKernelSvc) Handshake(ctx context.Context, req *connect.Request[kernelv1.HandshakeRequest]) (*connect.Response[kernelv1.HandshakeResponse], error) {
	return connect.NewResponse(&kernelv1.HandshakeResponse{
		ProtocolVersion: 1,
		KernelVersion:   "3.0.0-sdk-test",
		BootId:          "boot-yamux",
		LocalNodeId:     node.TargetNodeFrom(ctx),
	}), nil
}

func TestTransportDualRailYamuxAndNodeRouter(t *testing.T) {
	pair := plugintest.NewFaultyDuplexPair()
	defer pair.Client.Close()
	defer pair.Server.Close()

	mux := http.NewServeMux()
	path, h := kernelv1connect.NewKernelTransportServiceHandler(&testKernelSvc{}, transport.DefaultHandlerOptions()...)
	mux.Handle(path, h)
	router := node.NewRouter("local", mux)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Serve both ConnectRPC HTTP/2 AND RawStream echo over the same duplex pipe
	go func() {
		_ = transport.ServePlugin(ctx, pair.Server, router, func(ctx context.Context, r io.Reader, sched *rawstream.PriorityScheduler) error {
			for {
				hdr, body, rel, err := rawstream.ReadFramePooled(r, rawstream.DefaultMaxPayloadBytes)
				if err != nil {
					return err
				}
				echoErr := sched.Enqueue(hdr, body)
				rel()
				if echoErr != nil {
					return echoErr
				}
			}
		})
	}()

	clientConn, err := transport.DialPlugin(pair.Client)
	if err != nil {
		t.Fatal(err)
	}
	defer clientConn.Close()

	rpcClient := kernelv1connect.NewKernelTransportServiceClient(
		clientConn.HTTPClient(),
		"http://plugin",
		transport.DefaultConnectOptions()...,
	)

	// 1. Local node call with P0 QoS propagation succeeds
	callCtx := node.WithQos(node.WithTargetNode(ctx, "local"), commonv1.QosTier_QOS_TIER_P0_INTERACTIVE)
	res, err := rpcClient.Handshake(callCtx, connect.NewRequest(&kernelv1.HandshakeRequest{
		ClientName: "sdk-test",
	}))
	if err != nil || res.Msg.BootId != "boot-yamux" {
		t.Fatalf("local Handshake failed: res=%v err=%v", res, err)
	}

	// 2. Remote node call fails with 503 Unavailable when `loomnet` RemoteProvider is unbound
	_, err = rpcClient.Handshake(node.WithTargetNode(ctx, "m-ubuntu-gpu"), connect.NewRequest(&kernelv1.HandshakeRequest{}))
	if err == nil {
		t.Fatal("expected remote node call to fail when RemoteProvider is unbound")
	}

	// 3. Dedicated RawStream fast-lane channel works concurrently over the same Yamux session!
	rawR, rawSched, closeRaw, err := clientConn.OpenRawChannel()
	if err != nil {
		t.Fatal(err)
	}
	defer closeRaw()

	if err := rawSched.Enqueue(rawstream.Header{
		Qos:      rawstream.QosP0Interactive,
		Type:     rawstream.FrameData,
		StreamID: 88,
		SeqOrAck: 1,
	}, []byte("fast-lane-ping")); err != nil {
		t.Fatal(err)
	}
	echoHdr, echoBody, rel, err := rawstream.ReadFramePooled(rawR, rawstream.DefaultMaxPayloadBytes)
	if err != nil {
		t.Fatal(err)
	}
	if echoHdr.StreamID != 88 || string(echoBody) != "fast-lane-ping" {
		rel()
		t.Fatalf("unexpected RawStream echo: hdr=%+v body=%q", echoHdr, string(echoBody))
	}
	rel()
}

func TestSecurityAuditLedgerChainAndTornWriteChaos(t *testing.T) {
	auditPath := filepath.Join(t.TempDir(), "audit.ndjson")
	ledger, err := security.OpenAuditLedger(auditPath)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 25; i++ {
		if _, err := ledger.Append(security.AuditRecord{
			PluginID: "builtin.terminal",
			NodeID:   "local",
			Action:   "exec",
			Risk:     security.RiskSystemExec,
			Decision: security.DecisionAllow,
		}); err != nil {
			t.Fatal(err)
		}
	}
	_ = ledger.Close()

	// Chaos: Inject half-written torn JSON line at end of file (no trailing '\n')
	if err := plugintest.InjectTornTail(auditPath, []byte(`{"seq":26,"pluginId":"torn-crash`)); err != nil {
		t.Fatal(err)
	}

	// Reopening must automatically heal the torn tail and preserve the 25 committed entries!
	healed, err := security.OpenAuditLedger(auditPath)
	if err != nil {
		t.Fatalf("OpenAuditLedger failed to heal torn write: %v", err)
	}
	rec26, err := healed.Append(security.AuditRecord{
		PluginID: "builtin.git",
		NodeID:   "local",
		Action:   "status",
		Risk:     security.RiskReadOnly,
		Decision: security.DecisionAllow,
	})
	if err != nil || rec26.Seq != 26 {
		t.Fatalf("expected seq 26 after healing, got %+v err=%v", rec26, err)
	}
	_ = healed.Close()

	count, err := security.VerifyFile(auditPath)
	if err != nil || count != 26 {
		t.Fatalf("VerifyFile failed: count=%d err=%v", count, err)
	}

	// Tamper 1 byte inside committed history -> must immediately fail SHA-256 chain check!
	raw, _ := os.ReadFile(auditPath)
	tampered := bytes.Replace(raw, []byte("builtin.terminal"), []byte("builtin.tampered"), 1)
	_ = os.WriteFile(auditPath, tampered, 0o600)
	if _, err := security.VerifyFile(auditPath); !errors.Is(err, security.ErrAuditChainTampered) {
		t.Fatalf("expected ErrAuditChainTampered, got %v", err)
	}
}

func TestConfigAtomicCASAndACPConcurrentCancel(t *testing.T) {
	type sampleCfg struct {
		MaxWorkers int              `json:"maxWorkers"`
		APIKeyRef  config.SecretRef `json:"apiKeyRef"`
	}
	ref, err := config.NewSecretRef("openai", "default")
	if err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(t.TempDir(), "settings.json")
	store, err := config.LoadStore(cfgPath, sampleCfg{MaxWorkers: 4, APIKeyRef: ref})
	if err != nil {
		t.Fatal(err)
	}
	_, rev, err := store.Update(0, func(cur sampleCfg) (sampleCfg, error) {
		cur.MaxWorkers = 16
		return cur, nil
	})
	if err != nil || rev != 1 {
		t.Fatalf("expected rev 1, got %d err=%v", rev, err)
	}
	// Stale expectedRevision must be rejected
	if _, _, err := store.Update(99, func(cur sampleCfg) (sampleCfg, error) { return cur, nil }); !errors.Is(err, config.ErrRevisionMismatch) {
		t.Fatalf("expected ErrRevisionMismatch, got %v", err)
	}

	// ACP full-duplex concurrent prompt + $/cancel_request propagation
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	clientPeer := acp.NewPeer(s2cR, c2sW)
	agentPeer := acp.NewPeer(c2sR, s2cW)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	agentCancelled := make(chan struct{}, 1)
	agentPeer.Handle(acp.MethodSessionPrompt, func(reqCtx context.Context, params json.RawMessage) (any, error) {
		var p struct {
			Fast bool `json:"fast"`
		}
		_ = json.Unmarshal(params, &p)
		if p.Fast {
			return map[string]string{"stopReason": "end_turn"}, nil
		}
		<-reqCtx.Done()
		agentCancelled <- struct{}{}
		return nil, reqCtx.Err()
	})

	go func() { _ = clientPeer.Serve(ctx) }()
	go func() { _ = agentPeer.Serve(ctx) }()

	slowCtx, cancelSlow := context.WithCancel(ctx)
	slowErrCh := make(chan error, 1)
	go func() {
		slowErrCh <- clientPeer.Call(slowCtx, acp.MethodSessionPrompt, map[string]bool{"fast": false}, nil)
	}()

	// ACP v2 non-blocking concurrent prompt succeeds while slow prompt is still running!
	var fastRes map[string]string
	if err := clientPeer.Call(ctx, acp.MethodSessionPrompt, map[string]bool{"fast": true}, &fastRes); err != nil || fastRes["stopReason"] != "end_turn" {
		t.Fatalf("concurrent fast prompt failed: res=%v err=%v", fastRes, err)
	}

	// Cancel slow prompt -> emits $/cancel_request -> unblocks agent handler immediately!
	cancelSlow()
	select {
	case <-agentCancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("$/cancel_request did not propagate to agent handler in time")
	}
}

func TestProcJobObjectGrandchildTreeKillChaos(t *testing.T) {
	// Re-invoke current test binary as helper child which itself spawns a long-sleeping grandchild!
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	pr, pw := io.Pipe()
	mp, err := proc.Start(context.Background(), proc.Spec{
		Path:   exe,
		Args:   []string{"-test.run=^TestHelperSpawnGrandchild$"},
		Env:    append(os.Environ(), "VTL_PROC_HELPER_ROLE=parent"),
		Stdout: pw,
		Stderr: os.Stderr,
	})
	if err != nil {
		t.Fatal(err)
	}

	lineBuf := make([]byte, 128)
	n, err := pr.Read(lineBuf)
	if err != nil {
		_ = mp.KillTree()
		t.Fatalf("failed reading grandchild PID from helper: %v", err)
	}
	grandchildPID, err := strconv.Atoi(strings.TrimSpace(string(lineBuf[:n])))
	if err != nil || grandchildPID <= 0 {
		_ = mp.KillTree()
		t.Fatalf("invalid grandchild PID %q: %v", string(lineBuf[:n]), err)
	}

	// Kill parent ManagedProcess -> Windows JobObject / Unix pgid MUST atomically reap grandchild too!
	if err := mp.KillTree(); err != nil {
		t.Fatalf("KillTree failed: %v", err)
	}
	_ = pw.Close()
	_ = pr.Close()

	// Poll briefly up to 500ms for OS process table cleanup and assert grandchild is gone
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if !isPIDAlive(grandchildPID) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("ORPHAN LEAK: grandchild PID %d survived proc.KillTree()!", grandchildPID)
}

func TestHelperSpawnGrandchild(t *testing.T) {
	role := os.Getenv("VTL_PROC_HELPER_ROLE")
	if role == "" {
		return
	}
	if role == "grandchild" {
		time.Sleep(60 * time.Second)
		return
	}
	if role == "parent" {
		exe, _ := os.Executable()
		cmd := exec.Command(exe, "-test.run=^TestHelperSpawnGrandchild$")
		cmd.Env = append(os.Environ(), "VTL_PROC_HELPER_ROLE=grandchild")
		if err := cmd.Start(); err != nil {
			os.Exit(2)
		}
		fmt.Println(cmd.Process.Pid)
		time.Sleep(60 * time.Second)
	}
}
