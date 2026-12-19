package acp

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const toolsListChangedJSONRPC = `{"jsonrpc":"2.0","method":"notifications/tools/list_changed"}`

func (b *MCPBridge) addSSESubscriber(serverID string) (chan string, func()) {
	b.mu.Lock()
	if b.byServerID[serverID] == nil {
		b.mu.Unlock()
		closed := make(chan string)
		close(closed)
		return closed, func() {}
	}
	ch := make(chan string, 16)
	if b.sseSubs == nil {
		b.sseSubs = make(map[string]map[chan string]struct{})
	}
	bucket := b.sseSubs[serverID]
	if bucket == nil {
		bucket = make(map[chan string]struct{})
		b.sseSubs[serverID] = bucket
	}
	bucket[ch] = struct{}{}
	b.mu.Unlock()

	remove := func() {
		b.mu.Lock()
		if cur := b.sseSubs[serverID]; cur != nil {
			delete(cur, ch)
			if len(cur) == 0 {
				delete(b.sseSubs, serverID)
			}
		}
		b.mu.Unlock()
	}
	return ch, remove
}

func (b *MCPBridge) dropSSESubscribersLocked(serverID string) {
	if b.sseSubs == nil {
		return
	}
	if bucket := b.sseSubs[serverID]; bucket != nil {
		for ch := range bucket {
			close(ch)
		}
		delete(b.sseSubs, serverID)
	}
}

// NotifyToolsListChanged pushes an MCP `notifications/tools/list_changed` JSON-RPC event to all active Streamable-HTTP
// SSE (`GET /mcp/<serverId>`) streams bound to `serverID`.
func (b *MCPBridge) NotifyToolsListChanged(serverID string) int {
	if strings.TrimSpace(serverID) == "" {
		return 0
	}
	b.mu.RLock()
	defer b.mu.RUnlock()

	delivered := 0
	if b.sseSubs != nil {
		for ch := range b.sseSubs[serverID] {
			select {
			case ch <- toolsListChangedJSONRPC:
				delivered++
			default:
			}
		}
	}
	return delivered
}

func acceptsEventStream(r *http.Request) bool {
	accept := strings.ToLower(strings.TrimSpace(r.Header.Get("Accept")))
	return strings.Contains(accept, "text/event-stream")
}

func (b *MCPBridge) handleStreamableHTTPGetSSE(w http.ResponseWriter, r *http.Request) {
	if !acceptsEventStream(r) {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	binding, ok := b.authenticateHTTP(r)
	if !ok {
		http.Error(w, "unauthorized mcp caller", http.StatusUnauthorized)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	ch, remove := b.addSSESubscriber(binding.ServerID)
	defer remove()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()

	heartbeat := time.NewTicker(25 * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "event: message\ndata: %s\n\n", msg); err != nil {
				return
			}
			flusher.Flush()
		case <-heartbeat.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
