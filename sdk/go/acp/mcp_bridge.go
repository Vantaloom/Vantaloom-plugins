package acp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
)

const (
	MCPStatelessProtocolVersion = "2026-07-28"
	MCPClassicProtocolVersion   = "2025-03-26"
)

// ToolSpec defines a deterministic MCP-compatible tool schema exposed by Vantaloom's Harness.
type ToolSpec struct {
	Name        string           `json:"name"`
	Title       string           `json:"title,omitempty"`
	Description string           `json:"description"`
	InputSchema json.RawMessage  `json:"inputSchema"`
	Annotations *ToolAnnotations `json:"annotations,omitempty"`
	Meta        map[string]any   `json:"_meta,omitempty"`
}

// ToolAnnotations: MCP tool hints. Both are always given — MCP's default for destructiveHint is true.
type ToolAnnotations struct {
	ReadOnlyHint    bool `json:"readOnlyHint"`
	DestructiveHint bool `json:"destructiveHint"`
}

// MetaAlwaysLoad is the `_meta` key with which MCP clients list a tool up front (not deferred behind ToolSearch).
const MetaAlwaysLoad = "anthropic/alwaysLoad"

// metaToolUseID is the `_meta` key of a tools/call in which Claude Code gives its own id for the call.
const metaToolUseID = "claudecode/toolUseId"

// ToolCallContext carries correlation metadata from ACP (`MCP-over-ACP`, Loopback HTTP MCP, or `vtl` CLI) into Vantaloom's Harness.
type ToolCallContext struct {
	ServerID       string
	ConversationID string
	ACPSessionID   string
	ToolCallID     string
	NodeID         string
}

// ToolCallResult represents the outcome of invoking a tool on Vantaloom's Capability Bus.
type ToolCallResult struct {
	Content   []ContentBlock     `json:"content"`
	IsError   bool               `json:"isError,omitempty"`
	Locations []ToolCallLocation `json:"-"`
}

// ToolInvoker abstracts Vantaloom's equal-rights Capability Bus so `sdk/go/acp` stays independent of `sdk/go/harness`.
type ToolInvoker interface {
	ListTools(ctx context.Context, tc ToolCallContext) ([]ToolSpec, error)
	CallTool(ctx context.Context, tc ToolCallContext, name string, args json.RawMessage) (ToolCallResult, error)
}

// MCPInstructionsProvider optionally supplies dynamic per-session MCP server `instructions`
// during `initialize` / `server/discover` (e.g. authorized remote machine roster without modifying user prompts).
type MCPInstructionsProvider interface {
	ServerInstructions(ctx context.Context, tc ToolCallContext) string
}

// McpOverAcpParams matches `agent-client-protocol-schema/src/v1/mcp.rs` (`mcp/message`).
type McpOverAcpParams struct {
	ServerID   string          `json:"serverId"`
	SessionID  string          `json:"sessionId,omitempty"`
	ToolCallID string          `json:"toolCallId,omitempty"`
	RequestID  json.RawMessage `json:"requestId,omitempty"`
	Method     string          `json:"method"`
	Params     json.RawMessage `json:"params,omitempty"`
}

// McpOverAcpResponse wraps the inner MCP JSON-RPC `result` or `error` inside the outer ACP `mcp/message` result.
type McpOverAcpResponse struct {
	Result any       `json:"result,omitempty"`
	Error  *RPCError `json:"error,omitempty"`
}

type mcpBinding struct {
	ServerID       string
	ConversationID string
	ACPSessionID   string
	NodeID         string
	BearerToken    string
}

// MCPBridge exposes Vantaloom's Capability Bus simultaneously over:
//  1. Stateless `MCP-over-ACP` (`mcp/message` supporting MCP `2026-07-28` `server/discover` + classic `initialize`);
//  2. Loopback Streamable-HTTP (`http://127.0.0.1:<port>/mcp/<serverId>` with Bearer token auth);
//  3. Per-session revocable `vtl` CLI Loopback Gate (`POST /vtl/v1/invoke` & `POST /vtl/v1/whoami`).
type MCPBridge struct {
	serverName    string
	serverVersion string
	invoker       ToolInvoker
	vtlHandler    VtlHandler

	mu          sync.RWMutex
	byServerID  map[string]*mcpBinding
	byTokenHash map[string]*mcpBinding
	sseSubs     map[string]map[chan string]struct{}

	httpOnce sync.Once
	httpErr  error
	ln       net.Listener
	httpSrv  *http.Server
	baseURL  string
}

// NewMCPBridge creates a dual-track MCP capability bridge backed by invoker.
func NewMCPBridge(serverName, serverVersion string, invoker ToolInvoker) *MCPBridge {
	if strings.TrimSpace(serverName) == "" {
		serverName = "vantaloom-harness"
	}
	if strings.TrimSpace(serverVersion) == "" {
		serverVersion = "3.0.0"
	}
	return &MCPBridge{
		serverName:    serverName,
		serverVersion: serverVersion,
		invoker:       invoker,
		byServerID:    make(map[string]*mcpBinding),
		byTokenHash:   make(map[string]*mcpBinding),
	}
}

// SetVtlHandler registers the per-session `/vtl/v1/*` loopback handler.
func (b *MCPBridge) SetVtlHandler(v VtlHandler) {
	b.mu.Lock()
	b.vtlHandler = v
	b.mu.Unlock()
}

func randomHexToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// BindSession registers a session-scoped capability endpoint and returns an idempotent unbind closure,
// an `MCP-over-ACP` server spec (`type: "acp"`), and a Loopback Streamable-HTTP server spec (`type: "http"`).
func (b *MCPBridge) BindSession(conversationID, nodeID string) (acpSpec McpServerSpec, httpSpec McpServerSpec, updateACPSession func(acpSessionID string), unbind func(), err error) {
	if err := b.ensureLoopbackHTTP(); err != nil {
		return McpServerSpec{}, McpServerSpec{}, nil, nil, err
	}
	serverID := "vantaloom:" + conversationID + ":" + randomHexToken(6)
	token := randomHexToken(24)

	entry := &mcpBinding{
		ServerID:       serverID,
		ConversationID: conversationID,
		NodeID:         nodeID,
		BearerToken:    token,
	}

	b.mu.Lock()
	b.byServerID[serverID] = entry
	b.byTokenHash[token] = entry
	b.mu.Unlock()

	acpSpec = McpServerSpec{
		Type:     "acp",
		Name:     "vantaloom",
		ServerID: serverID,
	}
	httpSpec = McpServerSpec{
		Type: "http",
		Name: "vantaloom",
		URL:  fmt.Sprintf("%s/mcp/%s", b.baseURL, serverID),
		Headers: []HttpHeaderKV{
			{Name: "Authorization", Value: "Bearer " + token},
		},
	}

	updateACPSession = func(acpSessionID string) {
		b.mu.Lock()
		if cur, ok := b.byServerID[serverID]; ok {
			cur.ACPSessionID = acpSessionID
		}
		b.mu.Unlock()
	}

	var once sync.Once
	unbind = func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.byServerID, serverID)
			delete(b.byTokenHash, token)
			b.dropSSESubscribersLocked(serverID)
			b.mu.Unlock()
		})
	}
	return acpSpec, httpSpec, updateACPSession, unbind, nil
}

// SessionToken returns the per-session revocable Bearer token (`VTL_SESSION_TOKEN`) for `serverID`.
func (b *MCPBridge) SessionToken(serverID string) string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if binding, ok := b.byServerID[serverID]; ok && binding != nil {
		return binding.BearerToken
	}
	return ""
}

// AttachPeer wires stateless `MCP-over-ACP` (`mcp/message` Request & Notification) onto an ACP Peer.
func (b *MCPBridge) AttachPeer(peer *Peer) {
	peer.Handle(MethodMCPMessage, func(ctx context.Context, raw json.RawMessage) (any, error) {
		var p McpOverAcpParams
		if err := json.Unmarshal(raw, &p); err != nil {
			return nil, &RPCError{Code: CodeInvalidParams, Message: "invalid mcp/message params: " + err.Error()}
		}
		b.mu.RLock()
		binding, ok := b.byServerID[p.ServerID]
		var snap mcpBinding
		if ok {
			snap = *binding
		}
		b.mu.RUnlock()
		if !ok {
			return McpOverAcpResponse{
				Error: &RPCError{Code: CodeResourceNotFound, Message: "unknown mcp serverId: " + p.ServerID},
			}, nil
		}

		tc := ToolCallContext{
			ServerID:       snap.ServerID,
			ConversationID: snap.ConversationID,
			ACPSessionID:   firstNonEmpty(p.SessionID, snap.ACPSessionID),
			ToolCallID:     p.ToolCallID,
			NodeID:         snap.NodeID,
		}
		res, rpcErr := b.dispatchMCPMethod(ctx, tc, p.Method, p.Params)
		if rpcErr != nil {
			return McpOverAcpResponse{Error: rpcErr}, nil
		}
		return McpOverAcpResponse{Result: res}, nil
	})

	peer.OnNotify(MethodMCPMessage, func(_ context.Context, _ json.RawMessage) {})
}

func (b *MCPBridge) dispatchMCPMethod(ctx context.Context, tc ToolCallContext, method string, rawParams json.RawMessage) (any, *RPCError) {
	switch method {
	case "server/discover":
		out := map[string]any{
			"protocolVersion": MCPStatelessProtocolVersion,
			"serverInfo":      map[string]any{"name": b.serverName, "version": b.serverVersion},
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": true}},
			"ttlMs":           0,
			"cacheScope":      "private",
		}
		if ip, ok := b.invoker.(MCPInstructionsProvider); ok {
			if inst := strings.TrimSpace(ip.ServerInstructions(ctx, tc)); inst != "" {
				out["instructions"] = inst
			}
		}
		return out, nil

	case "initialize":
		reqProto := MCPClassicProtocolVersion
		var initReq struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(rawParams) > 0 && json.Unmarshal(rawParams, &initReq) == nil && initReq.ProtocolVersion != "" {
			reqProto = initReq.ProtocolVersion
		}
		out := map[string]any{
			"protocolVersion": reqProto,
			"serverInfo":      map[string]any{"name": b.serverName, "version": b.serverVersion},
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": true}},
		}
		if ip, ok := b.invoker.(MCPInstructionsProvider); ok {
			if inst := strings.TrimSpace(ip.ServerInstructions(ctx, tc)); inst != "" {
				out["instructions"] = inst
			}
		}
		return out, nil

	case "ping", "notifications/initialized":
		return map[string]any{}, nil

	case "tools/list":
		if b.invoker == nil {
			return map[string]any{"tools": []ToolSpec{}}, nil
		}
		specs, err := b.invoker.ListTools(ctx, tc)
		if err != nil {
			return nil, &RPCError{Code: CodeInternalError, Message: err.Error()}
		}
		if specs == nil {
			specs = []ToolSpec{}
		}
		return map[string]any{"tools": specs}, nil

	case "tools/call":
		if b.invoker == nil {
			return nil, &RPCError{Code: CodeMethodNotFound, Message: "no tool invoker bound"}
		}
		var callParams struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
			Meta      map[string]any  `json:"_meta"`
		}
		if err := json.Unmarshal(rawParams, &callParams); err != nil || strings.TrimSpace(callParams.Name) == "" {
			return nil, &RPCError{Code: CodeInvalidParams, Message: "tools/call requires tool name"}
		}
		if tc.ToolCallID == "" {
			tc.ToolCallID, _ = callParams.Meta[metaToolUseID].(string)
		}
		res, err := b.invoker.CallTool(ctx, tc, callParams.Name, callParams.Arguments)
		if err != nil {
			if errors.Is(err, context.Canceled) {
				return nil, &RPCError{Code: CodeRequestCancelled, Message: err.Error()}
			}
			return map[string]any{
				"content": []ContentBlock{TextBlock(err.Error())},
				"isError": true,
			}, nil
		}
		content := res.Content
		if len(content) == 0 {
			content = []ContentBlock{TextBlock("")}
		}
		payload := map[string]any{"content": content}
		if res.IsError {
			payload["isError"] = true
		}
		if len(res.Locations) > 0 {
			payload["_meta"] = map[string]any{"tool_locations": res.Locations}
		}
		return payload, nil

	case "resources/list":
		return map[string]any{"resources": []any{}}, nil

	case "prompts/list":
		return map[string]any{"prompts": []any{}}, nil

	default:
		return nil, &RPCError{Code: CodeMethodNotFound, Message: "unsupported mcp method: " + method}
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
