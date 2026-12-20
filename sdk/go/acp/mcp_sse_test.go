package acp

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"
)

type noopSSEInvoker struct{}

func (noopSSEInvoker) ListTools(_ context.Context, _ ToolCallContext) ([]ToolSpec, error) {
	return nil, nil
}

func (noopSSEInvoker) CallTool(_ context.Context, _ ToolCallContext, _ string, _ json.RawMessage) (ToolCallResult, error) {
	return ToolCallResult{}, nil
}

func TestMCPBridgeSSEConcurrentNotifyAndUnbindRaceFree(t *testing.T) {
	bridge := NewMCPBridge("vantaloom-test", "3.0.0", noopSSEInvoker{})
	defer bridge.Close()

	cli := &http.Client{Timeout: 2 * time.Second}

	for round := range 24 {
		acpSpec, httpSpec, _, unbind, err := bridge.BindSession("conv-race", "local")
		if err != nil {
			t.Fatalf("round %d BindSession: %v", round, err)
		}

		var wg sync.WaitGroup
		stopProducers := make(chan struct{})

		// Concurrent NotifyToolsListChanged callers pounding the serverID while SSE streams connect and unbind() fires.
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					select {
					case <-stopProducers:
						return
					default:
						bridge.NotifyToolsListChanged(acpSpec.ServerID)
					}
				}
			}()
		}

		// Concurrent GET /mcp/<serverId> SSE clients connecting and disconnecting around unbind().
		for range 4 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
				defer cancel()
				req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, httpSpec.URL, nil)
				if reqErr != nil {
					return
				}
				req.Header.Set("Accept", "text/event-stream")
				for _, h := range httpSpec.Headers {
					req.Header.Set(h.Name, h.Value)
				}
				resp, doErr := cli.Do(req)
				if doErr == nil {
					var buf [256]byte
					_, _ = resp.Body.Read(buf[:])
					_ = resp.Body.Close()
				}
			}()
		}

		time.Sleep(8 * time.Millisecond)
		unbind()
		// Notify after unbind must be a safe no-op.
		if got := bridge.NotifyToolsListChanged(acpSpec.ServerID); got != 0 {
			t.Fatalf("expected 0 deliveries after unbind, got %d", got)
		}
		// addSSESubscriber after unbind must return an immediately-closed channel and not leak sseSubs.
		ch, cleanup := bridge.addSSESubscriber(acpSpec.ServerID)
		if _, open := <-ch; open {
			t.Fatal("expected addSSESubscriber on unbound serverID to return closed channel")
		}
		cleanup()

		close(stopProducers)
		wg.Wait()

		bridge.mu.RLock()
		leaked := len(bridge.sseSubs[acpSpec.ServerID])
		_, bucketExists := bridge.sseSubs[acpSpec.ServerID]
		bridge.mu.RUnlock()
		if leaked != 0 || bucketExists {
			t.Fatalf("leaked SSE subscriber bucket after unbind: len=%d exists=%v", leaked, bucketExists)
		}
	}
}
