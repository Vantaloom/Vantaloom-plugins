package acp

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
)

func (b *MCPBridge) ensureLoopbackHTTP() error {
	b.httpOnce.Do(func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			b.httpErr = err
			return
		}
		b.ln = ln
		b.baseURL = "http://" + ln.Addr().String()
		mux := http.NewServeMux()
		mux.HandleFunc("/mcp/", b.handleStreamableHTTP)
		mux.HandleFunc("/mcp", b.handleStreamableHTTP)
		mux.HandleFunc("/vtl/v1/invoke", b.handleVtlInvoke)
		mux.HandleFunc("/vtl/v1/whoami", b.handleVtlWhoami)
		mux.HandleFunc("/vtl/v1/fs/stat", b.handleVtlFSStat)
		mux.HandleFunc("/vtl/v1/fs/ls", b.handleVtlFSLs)
		mux.HandleFunc("/vtl/v1/fs/read", b.handleVtlFSRead)
		mux.HandleFunc("/vtl/v1/fs/write", b.handleVtlFSWrite)
		b.httpSrv = &http.Server{Handler: mux}
		go func() {
			_ = b.httpSrv.Serve(ln)
		}()
	})
	return b.httpErr
}

// BaseURL returns the loopback HTTP server base URL (once started).
func (b *MCPBridge) BaseURL() string {
	_ = b.ensureLoopbackHTTP()
	return b.baseURL
}

// Close shuts down the loopback HTTP listener if started.
func (b *MCPBridge) Close() error {
	if b.httpSrv != nil {
		return b.httpSrv.Close()
	}
	return nil
}

func (b *MCPBridge) authenticateHTTP(r *http.Request) (mcpBinding, bool) {
	token := extractBearerToken(r)
	pathServerID := strings.TrimPrefix(r.URL.Path, "/mcp/")
	if pathServerID == r.URL.Path {
		pathServerID = ""
	}
	pathServerID = strings.Trim(pathServerID, "/")

	b.mu.RLock()
	defer b.mu.RUnlock()

	if pathServerID != "" {
		binding, ok := b.byServerID[pathServerID]
		if !ok {
			return mcpBinding{}, false
		}
		if len(token) != len(binding.BearerToken) || subtle.ConstantTimeCompare([]byte(token), []byte(binding.BearerToken)) != 1 {
			return mcpBinding{}, false
		}
		return *binding, true
	}
	return b.lookupBindingByTokenLocked(token)
}

func (b *MCPBridge) handleStreamableHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		b.handleStreamableHTTPGetSSE(w, r)
		return
	}
	if r.Method == http.MethodDelete {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "stateless streamable-http endpoint", http.StatusMethodNotAllowed)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	binding, ok := b.authenticateHTTP(r)
	if !ok {
		http.Error(w, "unauthorized mcp caller", http.StatusUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 16*1024*1024))
	if err != nil {
		http.Error(w, "failed reading body", http.StatusBadRequest)
		return
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		http.Error(w, "empty json-rpc payload", http.StatusBadRequest)
		return
	}
	tc := ToolCallContext{
		ServerID:       binding.ServerID,
		ConversationID: binding.ConversationID,
		ACPSessionID:   binding.ACPSessionID,
		NodeID:         binding.NodeID,
	}
	if trimmed[0] == '[' {
		var batch []wireEnvelope
		if err := json.Unmarshal(trimmed, &batch); err != nil {
			http.Error(w, "invalid json-rpc batch", http.StatusBadRequest)
			return
		}
		replies := make([]wireEnvelope, 0, len(batch))
		for _, env := range batch {
			if rep, hasReply := b.evalSingleHTTPJSONRPC(r.Context(), tc, env); hasReply {
				replies = append(replies, rep)
			}
		}
		if len(replies) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_ = json.NewEncoder(w).Encode(replies)
		return
	}
	var env wireEnvelope
	if err := json.Unmarshal(trimmed, &env); err != nil {
		http.Error(w, "invalid json-rpc envelope", http.StatusBadRequest)
		return
	}
	rep, hasReply := b.evalSingleHTTPJSONRPC(r.Context(), tc, env)
	if !hasReply {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(rep)
}

func (b *MCPBridge) evalSingleHTTPJSONRPC(ctx context.Context, tc ToolCallContext, env wireEnvelope) (wireEnvelope, bool) {
	hasID := len(env.ID) > 0 && !bytes.Equal(bytes.TrimSpace(env.ID), []byte("null"))
	if !hasID {
		return wireEnvelope{}, false
	}
	res, rpcErr := b.dispatchMCPMethod(ctx, tc, env.Method, env.Params)
	if rpcErr != nil {
		return wireEnvelope{JSONRPC: JSONRPCVersion, ID: env.ID, Error: rpcErr}, true
	}
	rawRes, err := json.Marshal(res)
	if err != nil {
		return wireEnvelope{JSONRPC: JSONRPCVersion, ID: env.ID, Error: &RPCError{Code: CodeInternalError, Message: err.Error()}}, true
	}
	return wireEnvelope{JSONRPC: JSONRPCVersion, ID: env.ID, Result: rawRes}, true
}
