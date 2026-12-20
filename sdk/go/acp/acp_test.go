package acp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type mockToolInvoker struct {
	lastCtx ToolCallContext
}

func (m *mockToolInvoker) ListTools(_ context.Context, _ ToolCallContext) ([]ToolSpec, error) {
	return []ToolSpec{
		{
			Name:        "vantaloom_read_file",
			Description: "Read file via Vantaloom Arena",
			InputSchema: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}},"required":["path"]}`),
		},
	}, nil
}

func (m *mockToolInvoker) CallTool(_ context.Context, tc ToolCallContext, name string, args json.RawMessage) (ToolCallResult, error) {
	m.lastCtx = tc
	var p struct {
		Path string `json:"path"`
	}
	_ = json.Unmarshal(args, &p)
	return ToolCallResult{
		Content:   []ContentBlock{TextBlock("read:" + name + ":" + p.Path)},
		Locations: []ToolCallLocation{{Path: p.Path, Line: 12}},
	}, nil
}

func TestPeerStringNumericIDAndOversizedFrameRecovery(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	defer c2sW.Close()
	defer s2cW.Close()

	var malformed atomic.Int32
	var oversized atomic.Int32
	client := NewPeerWithOptions(s2cR, c2sW, PeerOptions{
		MaxFrameBytes: 4096, // small limit to test oversized frame recovery quickly
		OnMalformedLine: func(_ string) {
			malformed.Add(1)
		},
		OnOversizedFrame: func(dropped int) {
			if dropped > 4096 {
				oversized.Add(1)
			}
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = client.Serve(ctx) }()

	// Simulated quirky ACP server: emits non-JSON banner, an oversized frame, and replies with stringified ID `"1"`!
	go func() {
		var buf [4096]byte
		n, err := c2sR.Read(buf[:])
		if err != nil {
			return
		}
		var req wireEnvelope
		_ = json.Unmarshal(bytes.TrimSpace(buf[:n]), &req)

		// 1. Non-JSON startup warning (W-02)
		_, _ = s2cW.Write([]byte("npm WARN deprecated some-pkg@1.0.0\n"))
		// 2. Oversized 16 KiB frame (> 4096 limit)
		big := `{"jsonrpc":"2.0","method":"session/update","params":{"pad":"` + strings.Repeat("A", 16384) + `"}}` + "\n"
		_, _ = s2cW.Write([]byte(big))
		// 3. Reply with stringified numeric ID `"1"` even though client sent numeric `1` (W-01)
		reply := `{"jsonrpc":"2.0","id":"` + string(bytes.TrimSpace(req.ID)) + `","result":{"protocolVersion":"2.0.0-alpha.8","agentInfo":{"name":"mock-v2","version":"1.0.0"}}}` + "\n"
		_, _ = s2cW.Write([]byte(reply))
	}()

	var initRes InitializeResult
	err := client.Call(ctx, MethodInitialize, InitializeParams{
		ProtocolVersion: V2ProtocolVersion("2.0.0-alpha.8"),
		ClientInfo:      PeerInfo{Name: "vantaloom", Version: "3.0.0"},
	}, &initRes)
	if err != nil {
		t.Fatalf("Initialize failed: %v", err)
	}
	if !initRes.ProtocolVersion.IsV2() || initRes.ProtocolVersion.String() != "2.0.0-alpha.8" {
		t.Fatalf("unexpected protocolVersion: %+v", initRes.ProtocolVersion)
	}
	if malformed.Load() != 1 {
		t.Fatalf("expected 1 malformed banner line, got %d", malformed.Load())
	}
	if oversized.Load() != 1 {
		t.Fatalf("expected 1 oversized dropped frame, got %d", oversized.Load())
	}
}

func TestDualTrackMCPBridgeOverACPAndStreamableHTTP(t *testing.T) {
	inv := &mockToolInvoker{}
	bridge := NewMCPBridge("vantaloom-harness", "3.0.0", inv)
	defer bridge.Close()

	acpSpec, httpSpec, setACPSess, unbind, err := bridge.BindSession("conv-101", "local")
	if err != nil {
		t.Fatalf("BindSession: %v", err)
	}
	defer unbind()
	setACPSess("acp-sess-77")

	// Track 1: Stateless MCP-over-ACP (`mcp/message` -> `server/discover` + `tools/call`)
	a2hR, a2hW := io.Pipe()
	h2aR, h2aW := io.Pipe()
	defer a2hW.Close()
	defer h2aW.Close()

	hostPeer := NewPeer(a2hR, h2aW)
	agentPeer := NewPeer(h2aR, a2hW)
	bridge.AttachPeer(hostPeer)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = hostPeer.Serve(ctx) }()
	go func() { _ = agentPeer.Serve(ctx) }()

	var discRes struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
		} `json:"result"`
	}
	if err := agentPeer.Call(ctx, MethodMCPMessage, McpOverAcpParams{
		ServerID: acpSpec.ServerID,
		Method:   "server/discover",
		Params:   json.RawMessage(`{"protocolVersions":["2026-07-28"]}`),
	}, &discRes); err != nil {
		t.Fatalf("server/discover failed: %v", err)
	}
	if discRes.Result.ProtocolVersion != MCPStatelessProtocolVersion {
		t.Fatalf("expected %s, got %s", MCPStatelessProtocolVersion, discRes.Result.ProtocolVersion)
	}

	var callRes struct {
		Result struct {
			Content []ContentBlock `json:"content"`
			Meta    struct {
				Locations []ToolCallLocation `json:"tool_locations"`
			} `json:"_meta"`
		} `json:"result"`
	}
	if err := agentPeer.Call(ctx, MethodMCPMessage, McpOverAcpParams{
		ServerID:   acpSpec.ServerID,
		SessionID:  "child-subagent-1",
		ToolCallID: "toolu_99",
		Method:     "tools/call",
		Params:     json.RawMessage(`{"name":"vantaloom_read_file","arguments":{"path":"src/app.go"}}`),
	}, &callRes); err != nil {
		t.Fatalf("tools/call over ACP failed: %v", err)
	}
	if len(callRes.Result.Content) != 1 || callRes.Result.Content[0].Text != "read:vantaloom_read_file:src/app.go" {
		t.Fatalf("unexpected content: %+v", callRes.Result.Content)
	}
	if inv.lastCtx.ConversationID != "conv-101" || inv.lastCtx.ACPSessionID != "child-subagent-1" || inv.lastCtx.ToolCallID != "toolu_99" {
		t.Fatalf("unexpected ToolCallContext: %+v", inv.lastCtx)
	}
	if len(callRes.Result.Meta.Locations) != 1 || callRes.Result.Meta.Locations[0].Line != 12 {
		t.Fatalf("expected _meta.tool_locations propagation, got %+v", callRes.Result.Meta)
	}

	// Track 2: Loopback Streamable-HTTP MCP (`POST http://127.0.0.1:<port>/mcp/<serverId>`)
	// 2a. GET returns 405 Method Not Allowed (signals stateless Streamable-HTTP)
	getReq, _ := http.NewRequest(http.MethodGet, httpSpec.URL, nil)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil {
		t.Fatalf("HTTP GET failed: %v", err)
	}
	_ = getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 on GET, got %d", getResp.StatusCode)
	}

	// 2b. Unauthorized POST returns 401
	unauthReq, _ := http.NewRequest(http.MethodPost, httpSpec.URL, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	unauthResp, err := http.DefaultClient.Do(unauthReq)
	if err != nil {
		t.Fatalf("HTTP unauth POST failed: %v", err)
	}
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without Bearer token, got %d", unauthResp.StatusCode)
	}

	// 2c. Authorized POST `tools/call` succeeds
	postReq, _ := http.NewRequest(
		http.MethodPost,
		httpSpec.URL,
		strings.NewReader(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"vantaloom_read_file","arguments":{"path":"README.md"}}}`),
	)
	postReq.Header.Set("Content-Type", "application/json")
	postReq.Header.Set(httpSpec.Headers[0].Name, httpSpec.Headers[0].Value)
	postResp, err := http.DefaultClient.Do(postReq)
	if err != nil {
		t.Fatalf("HTTP tools/call POST failed: %v", err)
	}
	defer postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", postResp.StatusCode)
	}
	var rpcReply struct {
		Result struct {
			Content []ContentBlock `json:"content"`
		} `json:"result"`
	}
	if err := json.NewDecoder(postResp.Body).Decode(&rpcReply); err != nil {
		t.Fatalf("decode HTTP reply: %v", err)
	}
	if len(rpcReply.Result.Content) != 1 || rpcReply.Result.Content[0].Text != "read:vantaloom_read_file:README.md" {
		t.Fatalf("unexpected HTTP tool result: %+v", rpcReply.Result.Content)
	}
}

func TestCancelRequestPropagatesRequestCancelledCode(t *testing.T) {
	r1, w1 := io.Pipe()
	r2, w2 := io.Pipe()
	defer w1.Close()
	defer w2.Close()

	caller := NewPeer(r1, w2)
	callee := NewPeer(r2, w1)

	started := make(chan struct{})
	callee.Handle(MethodSessionPrompt, func(ctx context.Context, _ json.RawMessage) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})

	rootCtx, rootCancel := context.WithCancel(context.Background())
	defer rootCancel()
	go func() { _ = caller.Serve(rootCtx) }()
	go func() { _ = callee.Serve(rootCtx) }()

	callCtx, cancelCall := context.WithCancel(rootCtx)
	errCh := make(chan error, 1)
	go func() {
		errCh <- caller.Call(callCtx, MethodSessionPrompt, SessionPromptParams{
			SessionID: "s1",
			Prompt:    []ContentBlock{TextBlock("hi")},
		}, nil)
	}()

	<-started
	cancelCall()

	select {
	case err := <-errCh:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cancelled call")
	}
}

func TestParseSessionUpdateSnakeCaseAndV2Compat(t *testing.T) {
	raw := json.RawMessage(`{
		"session_id": "sess_snake",
		"update": {
			"session_update": "tool_call_update",
			"tool_call_id": "call_42",
			"title": "Edit main.go",
			"kind": "edit",
			"status": "completed",
			"raw_input": {"file_path": "main.go", "old_string": "a", "new_string": "b"},
			"locations": [{"path": "/repo/main.go", "line": 10}]
		}
	}`)
	u, err := ParseSessionUpdate(raw)
	if err != nil {
		t.Fatalf("ParseSessionUpdate: %v", err)
	}
	if u.SessionID != "sess_snake" || u.UpdateKind != "tool_call_update" || u.ToolCallID != "call_42" || u.Status != "completed" {
		t.Fatalf("unexpected parsed update: %+v", u)
	}
	if len(u.Locations) != 1 || u.Locations[0].Line != 10 || len(u.RawInput) == 0 {
		t.Fatalf("missing locations/raw_input: %+v", u)
	}
}
