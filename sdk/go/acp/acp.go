// Package acp provides a pure standard 2026-12 Agent Client Protocol (ACP v1 Stable/Unstable + v2 Preview)
// JSON-RPC 2.0 bidirectional peer with zero proprietary `_vantaloom/*` dialect assumptions (aligned with B-06).
//
// Supported wire capabilities & battle-tested production hardening:
//   - Newline-delimited JSON-RPC 2.0 framing over stdio / WebSocket / HTTP streams
//   - Bounded streaming line reader (`MaxFrameBytes`, default 32 MiB): oversized frames are drained & rejected
//     without crashing the connection loop (Chaos Gate)
//   - W-01 numeric/string JSON-RPC `id` canonicalization (`1` <-> `"1"`) while preserving exact raw `ID` bytes on reply
//   - W-02 non-JSON startup banner / warning line bypass with optional diagnostic hook
//   - Non-blocking concurrent request dispatch (supports ACP v2 non-blocking `session/prompt`, Auggie W-08
//     pre-prompt `session/request_permission`, and concurrent `mcp/message` calls)
//   - Standard `$/cancel_request` propagation (accepting both ACP `requestId` and LSP `id`) directly cancelling
//     the active Go `context.Context` on the peer and returning `-32800 RequestCancelled`
package acp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"sync"
	"sync/atomic"
)

const (
	JSONRPCVersion       = "2.0"
	DefaultMaxFrameBytes = 32 * 1024 * 1024 // 32 MiB default frame ceiling
)

// Standard JSON-RPC 2.0 & 2026-12 ACP error codes.
const (
	CodeParseError             = -32700
	CodeInvalidRequest         = -32600
	CodeMethodNotFound         = -32601
	CodeInvalidParams          = -32602
	CodeInternalError          = -32603
	CodeRequestCancelled       = -32800
	CodeAuthRequired           = -32000
	CodeResourceNotFound         = -32002
	CodeUrlElicitationRequired   = -32042
	CodeEffortDeferredToNextTurn = -32049
)

// Standard 2026-12 ACP v1 & v2 method and notification names.
const (
	// Handshake & Auth
	MethodInitialize       = "initialize"
	MethodAuthenticate     = "authenticate"
	MethodAuthLogin        = "auth/login"
	MethodLogout           = "logout"
	MethodAuthLogout       = "auth/logout"
	MethodAuthStatus       = "auth/status"
	MethodAuthStatusUpdate = "auth/status_update"

	// Custom LLM Endpoint / Gateway Injection (v1 Unstable & v2)
	MethodProvidersList    = "providers/list"
	MethodProvidersSet     = "providers/set"
	MethodProvidersDisable = "providers/disable"

	// Session Lifecycle & Configuration
	MethodSessionOptions   = "session/options"
	MethodSessionNew       = "session/new"
	MethodSessionList      = "session/list"
	MethodSessionLoad      = "session/load"
	MethodSessionResume    = "session/resume"
	MethodSessionClose     = "session/close"
	MethodSessionFork      = "session/fork"
	MethodSessionDelete    = "session/delete"
	MethodSessionArchive   = "session/archive"
	MethodSessionUnarchive = "session/unarchive"
	MethodSessionStatus    = "session/status"
	MethodSessionSetTitle  = "session/set_title"
	MethodSessionSetMode   = "session/set_mode"
	MethodSessionSetConfig = "session/set_config_option"
	MethodSessionPrompt    = "session/prompt"
	MethodSessionSteer     = "session/steer"
	MethodSessionCancel    = "session/cancel"
	MethodSessionCompact   = "session/compact"
	MethodSessionRollback  = "session/rollback"
	MethodSessionQuota     = "session/quota"
	MethodSessionUpdate    = "session/update"

	// Agent -> Client Permissions & Elicitations
	MethodSessionRequestPermission = "session/request_permission"
	MethodElicitationCreate        = "elicitation/create"
	MethodElicitationComplete      = "elicitation/complete"

	// MethodVantaloomInboxTake (Agent -> Client, Vantaloom extension): between two steps of a turn the agent asks
	// the host for what arrived meanwhile — user interjections, background notices, scheduled sends that fired.
	// The host hands them over once (they become flow events) and returns them as ready-to-append text.
	// Offered only when the client advertises `_meta["vantaloom/inbox"] = true` at initialize.
	MethodVantaloomInboxTake = "_vantaloom/inbox/take"

	// MethodVantaloomInboxReturn (Agent -> Client, Vantaloom extension): what a take handed over could not be given
	// to the model after all (Codex refused the `turn/steer` — the turn had just ended). The host puts those items
	// back into the inbox (they show as unread again, not as read) and stops handing anything to this turn; they go
	// with the next turn.
	MethodVantaloomInboxReturn = "_vantaloom/inbox/return"

	// MethodVantaloomSubagentRun (Agent -> Client, Vantaloom extension): a tool call of the agent dispatches a
	// sub-agent. The host opens a child conversation under the caller's (same agent, same launch snapshot), runs
	// the prompt there and answers when the sub-agent ends (finish_subagent, its turn ending with nothing left to
	// wait for, an error, or a stop) — or right away for a background dispatch, the caller being notified later.
	// The child is an ordinary conversation: the user can enter it, message it and stop it. Offered only when the
	// client advertises `_meta["vantaloom/subagents"] = true` at initialize (never to a sub-agent itself).
	MethodVantaloomSubagentRun = "_vantaloom/subagent/run"

	// Sub-agent lifecycle and agent mail (Agent -> Client, Vantaloom extension; see agent_mail.go).
	MethodVantaloomAgentMessage   = "_vantaloom/agent/message"
	MethodVantaloomSubagentFinish = "_vantaloom/subagent/finish"
	MethodVantaloomSubagentStop   = "_vantaloom/subagent/stop"
	MethodVantaloomWaitExpect     = "_vantaloom/wait/expect"

	// Stateless MCP-over-ACP (2026-12 standard) + legacy aliases
	MethodMCPMessage    = "mcp/message"
	MethodMCPConnect    = "mcp/connect"
	MethodMCPDisconnect = "mcp/disconnect"

	// ACP v1 Client Filesystem & Terminal Delegation (deprecated/removed in v2, retained for v1 compat)
	MethodFsReadTextFile      = "fs/read_text_file"
	MethodFsWriteTextFile     = "fs/write_text_file"
	MethodTerminalCreate      = "terminal/create"
	MethodTerminalOutput      = "terminal/output"
	MethodTerminalWaitForExit = "terminal/wait_for_exit"
	MethodTerminalKill        = "terminal/kill"
	MethodTerminalRelease     = "terminal/release"

	// ACP v2 Fine-Grained Cancellation
	MethodTerminalCancel = "terminal/cancel"
	MethodToolCallCancel = "tool_call/cancel"

	// Protocol-level Request Cancellation
	MethodCancelRequest = "$/cancel_request"
)

// RPCError represents a structured JSON-RPC 2.0 error object.
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("acp rpc error %d: %s", e.Code, e.Message)
}

type wireEnvelope struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

type cancelParams struct {
	ID        json.RawMessage `json:"id,omitempty"`
	RequestID json.RawMessage `json:"requestId,omitempty"`
}

// RequestHandler processes an inbound JSON-RPC call. Returning an *RPCError preserves its exact code.
type RequestHandler func(ctx context.Context, params json.RawMessage) (any, error)

// NotificationHandler processes an inbound one-way JSON-RPC notification.
type NotificationHandler func(ctx context.Context, params json.RawMessage)

type pendingCall struct {
	resCh chan wireEnvelope
}

// PeerOptions configures framing limits and diagnostic hooks for Peer.
type PeerOptions struct {
	MaxFrameBytes    int
	OnMalformedLine  func(line string)
	OnOversizedFrame func(droppedBytes int)
}

// Peer is a concurrency-safe, full-duplex JSON-RPC 2.0 ACP endpoint over NDJSON streams.
type Peer struct {
	reader io.Reader
	writer io.Writer
	opts   PeerOptions

	writeMu sync.Mutex
	nextID  atomic.Uint64

	routeMu  sync.RWMutex
	methods  map[string]RequestHandler
	notifies map[string]NotificationHandler

	pendMu  sync.Mutex
	pending map[string]*pendingCall

	activeMu      sync.Mutex
	activeCancels map[string]context.CancelFunc

	closedCh  chan struct{}
	closeOnce sync.Once
}

// NewPeer constructs a bidirectional ACP JSON-RPC 2.0 peer over r and w with default options.
func NewPeer(r io.Reader, w io.Writer) *Peer {
	return NewPeerWithOptions(r, w, PeerOptions{})
}

// NewPeerWithOptions constructs a bidirectional ACP JSON-RPC 2.0 peer with custom framing/diagnostic options.
func NewPeerWithOptions(r io.Reader, w io.Writer, opts PeerOptions) *Peer {
	if opts.MaxFrameBytes <= 0 {
		opts.MaxFrameBytes = DefaultMaxFrameBytes
	}
	p := &Peer{
		reader:        r,
		writer:        w,
		opts:          opts,
		methods:       make(map[string]RequestHandler),
		notifies:      make(map[string]NotificationHandler),
		pending:       make(map[string]*pendingCall),
		activeCancels: make(map[string]context.CancelFunc),
		closedCh:      make(chan struct{}),
	}
	p.OnNotify(MethodCancelRequest, func(_ context.Context, params json.RawMessage) {
		var cp cancelParams
		if err := json.Unmarshal(params, &cp); err == nil {
			target := cp.RequestID
			if len(target) == 0 {
				target = cp.ID
			}
			if len(target) > 0 {
				key := canonicalIDKey(target)
				p.activeMu.Lock()
				cancel := p.activeCancels[key]
				p.activeMu.Unlock()
				if cancel != nil {
					cancel()
				}
			}
		}
	})
	return p
}

// canonicalIDKey normalizes JSON-RPC IDs so agents that stringify numeric IDs (`"1"` vs `1`, W-01)
// still match pending requests without colliding with non-numeric string IDs.
func canonicalIDKey(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) >= 3 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		inner := trimmed[1 : len(trimmed)-1]
		allDigits := len(inner) > 0 && (inner[0] != '0' || len(inner) == 1)
		for _, b := range inner {
			if b < '0' || b > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return "n:" + string(inner)
		}
		return "s:" + string(inner)
	}
	if len(trimmed) > 0 && trimmed[0] >= '0' && trimmed[0] <= '9' {
		return "n:" + string(trimmed)
	}
	return string(trimmed)
}

// Handle registers a concurrent request handler for method.
func (p *Peer) Handle(method string, h RequestHandler) {
	p.routeMu.Lock()
	p.methods[method] = h
	p.routeMu.Unlock()
}

// OnNotify registers a notification handler for method.
func (p *Peer) OnNotify(method string, h NotificationHandler) {
	p.routeMu.Lock()
	p.notifies[method] = h
	p.routeMu.Unlock()
}

// Done returns a channel closed when Serve exits.
func (p *Peer) Done() <-chan struct{} {
	return p.closedCh
}

// Serve reads NDJSON frames from reader until EOF or ctx cancellation.
// Uses a bounded streaming line reader so a single oversized frame (> MaxFrameBytes) is drained and
// discarded cleanly rather than wedging or crashing the connection.
func (p *Peer) Serve(ctx context.Context) error {
	defer p.closeOnce.Do(func() {
		close(p.closedCh)
		p.failAllPending(errors.New("acp: peer connection closed"))
	})

	br := bufio.NewReaderSize(p.reader, 64*1024)
	maxBytes := p.opts.MaxFrameBytes
	var accum []byte
	oversizedBytes := 0

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		frag, isPrefix, readErr := br.ReadLine()
		if len(frag) > 0 {
			if oversizedBytes > 0 {
				oversizedBytes += len(frag)
			} else if len(accum)+len(frag) > maxBytes {
				oversizedBytes = len(accum) + len(frag)
				accum = accum[:0]
			} else if isPrefix || len(accum) > 0 {
				accum = append(accum, frag...)
			} else {
				p.processLine(ctx, frag)
			}
		}

		if !isPrefix {
			if oversizedBytes > 0 {
				if p.opts.OnOversizedFrame != nil {
					p.opts.OnOversizedFrame(oversizedBytes)
				}
				oversizedBytes = 0
			} else if len(accum) > 0 {
				p.processLine(ctx, accum)
				accum = accum[:0]
			}
		}

		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

func (p *Peer) processLine(ctx context.Context, rawLine []byte) {
	line := bytes.TrimSpace(rawLine)
	if len(line) == 0 {
		return
	}
	if line[0] != '{' {
		if p.opts.OnMalformedLine != nil {
			p.opts.OnMalformedLine(string(line))
		}
		return
	}

	var env wireEnvelope
	if err := json.Unmarshal(line, &env); err != nil {
		if p.opts.OnMalformedLine != nil {
			p.opts.OnMalformedLine(string(line))
		}
		return
	}

	hasID := len(env.ID) > 0 && !bytes.Equal(bytes.TrimSpace(env.ID), []byte("null"))
	if env.Method != "" {
		if hasID {
			go p.dispatchRequest(ctx, env)
		} else {
			// Dispatch notifications synchronously in strict wire FIFO order so streaming token chunks
			// (`session/update`) are NEVER reordered and ALWAYS complete before a subsequent `session/prompt` response!
			p.dispatchNotify(ctx, env)
		}
	} else if hasID {
		p.resolvePending(env)
	}
}

// Call invokes a remote JSON-RPC method and unmarshals the response into resultDst (if non-nil).
// If ctx is cancelled while awaiting response, Call automatically emits `$/cancel_request` to the remote peer!
func (p *Peer) Call(ctx context.Context, method string, params any, resultDst any) error {
	idNum := p.nextID.Add(1)
	rawID := json.RawMessage(strconv.FormatUint(idNum, 10))
	key := canonicalIDKey(rawID)

	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		rawParams = b
	}

	pc := &pendingCall{resCh: make(chan wireEnvelope, 1)}
	p.pendMu.Lock()
	select {
	case <-p.closedCh:
		p.pendMu.Unlock()
		return errors.New("acp: peer closed")
	default:
	}
	p.pending[key] = pc
	p.pendMu.Unlock()

	if err := p.writeEnvelope(wireEnvelope{
		JSONRPC: JSONRPCVersion,
		ID:      rawID,
		Method:  method,
		Params:  rawParams,
	}); err != nil {
		p.pendMu.Lock()
		delete(p.pending, key)
		p.pendMu.Unlock()
		return err
	}

	select {
	case <-ctx.Done():
		p.pendMu.Lock()
		delete(p.pending, key)
		p.pendMu.Unlock()
		// Emit both `requestId` (ACP spec) and `id` (LSP convention) for universal cancellation compatibility
		_ = p.Notify(MethodCancelRequest, cancelParams{ID: rawID, RequestID: rawID})
		return ctx.Err()
	case <-p.closedCh:
		return errors.New("acp: peer closed while awaiting response")
	case resp := <-pc.resCh:
		if resp.Error != nil {
			return resp.Error
		}
		if resultDst != nil && len(resp.Result) > 0 {
			return json.Unmarshal(resp.Result, resultDst)
		}
		return nil
	}
}

// Notify sends a one-way JSON-RPC notification.
func (p *Peer) Notify(method string, params any) error {
	var rawParams json.RawMessage
	if params != nil {
		b, err := json.Marshal(params)
		if err != nil {
			return err
		}
		rawParams = b
	}
	return p.writeEnvelope(wireEnvelope{
		JSONRPC: JSONRPCVersion,
		Method:  method,
		Params:  rawParams,
	})
}

func (p *Peer) dispatchRequest(parentCtx context.Context, env wireEnvelope) {
	p.routeMu.RLock()
	h, ok := p.methods[env.Method]
	p.routeMu.RUnlock()

	if !ok {
		_ = p.writeEnvelope(wireEnvelope{
			JSONRPC: JSONRPCVersion,
			ID:      env.ID,
			Error: &RPCError{
				Code:    CodeMethodNotFound,
				Message: fmt.Sprintf("method not found: %s", env.Method),
			},
		})
		return
	}

	key := canonicalIDKey(env.ID)
	reqCtx, cancel := context.WithCancel(parentCtx)
	p.activeMu.Lock()
	p.activeCancels[key] = cancel
	p.activeMu.Unlock()

	defer func() {
		cancel()
		p.activeMu.Lock()
		delete(p.activeCancels, key)
		p.activeMu.Unlock()
	}()

	res, err := h(reqCtx, env.Params)
	if err != nil {
		var rpcErr *RPCError
		if !errors.As(err, &rpcErr) {
			code := CodeInternalError
			if errors.Is(err, context.Canceled) {
				code = CodeRequestCancelled
			}
			rpcErr = &RPCError{Code: code, Message: err.Error()}
		}
		_ = p.writeEnvelope(wireEnvelope{
			JSONRPC: JSONRPCVersion,
			ID:      env.ID,
			Error:   rpcErr,
		})
		return
	}

	if res == nil {
		res = map[string]any{}
	}
	rawRes, mErr := json.Marshal(res)
	if mErr != nil {
		_ = p.writeEnvelope(wireEnvelope{
			JSONRPC: JSONRPCVersion,
			ID:      env.ID,
			Error:   &RPCError{Code: CodeInternalError, Message: mErr.Error()},
		})
		return
	}
	_ = p.writeEnvelope(wireEnvelope{
		JSONRPC: JSONRPCVersion,
		ID:      env.ID,
		Result:  rawRes,
	})
}

func (p *Peer) dispatchNotify(ctx context.Context, env wireEnvelope) {
	p.routeMu.RLock()
	h, ok := p.notifies[env.Method]
	p.routeMu.RUnlock()
	if ok {
		h(ctx, env.Params)
	}
}

func (p *Peer) resolvePending(env wireEnvelope) {
	key := canonicalIDKey(env.ID)
	p.pendMu.Lock()
	pc, ok := p.pending[key]
	if ok {
		delete(p.pending, key)
	}
	p.pendMu.Unlock()
	if ok {
		pc.resCh <- env
	}
}

func (p *Peer) failAllPending(err error) {
	p.pendMu.Lock()
	all := p.pending
	p.pending = make(map[string]*pendingCall)
	p.pendMu.Unlock()

	rpcErr := &RPCError{Code: CodeInternalError, Message: err.Error()}
	for _, pc := range all {
		pc.resCh <- wireEnvelope{Error: rpcErr}
	}
}

func (p *Peer) writeEnvelope(env wireEnvelope) error {
	b, err := json.Marshal(env)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	_, err = p.writer.Write(b)
	return err
}
