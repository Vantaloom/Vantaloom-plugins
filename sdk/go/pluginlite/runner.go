// Package pluginlite provides a zero-dependency (Go stdlib only) plugin runner speaking
// Vantaloom's `loopback-http` transport. Plugins using pluginlite avoid linking yamux,
// golang.org/x/net/http2, h2c, kernelv1connect, and vtprotobuf, cutting binary size and
// package closure significantly compared to the full sdk/go/plugin runner.
package pluginlite

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const (
	InternalTokenHeader = "X-Vantaloom-Internal-Token"
	CapabilityHeader    = "X-Vantaloom-Capability"
	CallerPluginHeader  = "X-Vantaloom-Caller-Plugin"
)

// Env carries the kernel-injected environment for a lightweight plugin.
type Env struct {
	PluginID      string
	NodeID        string
	DataDir       string
	KernelURL     string
	InternalToken string
}

func (e Env) EffectiveNodeID() string {
	if id := strings.TrimSpace(e.NodeID); id != "" {
		return id
	}
	return "local"
}

type capTransport struct {
	base       http.RoundTripper
	capability string
	token      string
	caller     string
}

func (t *capTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if t.capability != "" {
		clone.Header.Set(CapabilityHeader, t.capability)
	}
	if t.token != "" {
		clone.Header.Set(InternalTokenHeader, t.token)
	}
	if t.caller != "" {
		clone.Header.Set(CallerPluginHeader, t.caller)
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(clone)
}

// CapabilityClient returns a stdlib *http.Client that routes calls through the Kernel Gateway.
func (e Env) CapabilityClient(capability string) *http.Client {
	return &http.Client{
		Transport: &capTransport{
			capability: capability,
			token:      e.InternalToken,
			caller:     e.PluginID,
		},
	}
}

// PublishTopic publishes a JSON snapshot onto the Kernel TopicBus owned by this plugin.
func (e Env) PublishTopic(ctx context.Context, topic string, payload any) error {
	if e.KernelURL == "" || e.InternalToken == "" {
		return nil
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	body, err := json.Marshal(map[string]any{
		"topic":       topic,
		"ownerPlugin": e.PluginID,
		"contentType": "application/json",
		"payloadJson": json.RawMessage(raw),
	})
	if err != nil {
		return err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, strings.TrimRight(e.KernelURL, "/")+"/internal/kernel/publish-topic", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(InternalTokenHeader, e.InternalToken)
	req.Header.Set(CallerPluginHeader, e.PluginID)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("pluginlite: publish topic %q HTTP %d", topic, resp.StatusCode)
	}
	return nil
}

// Run binds 127.0.0.1:0, enforces VTL_INTERNAL_TOKEN on every request, emits the Vantaloom
// loopback-http ready JSON line on stdout, and serves until SIGINT/SIGTERM or stdin EOF.
func Run(pluginID string, initFn func(env Env, mux *http.ServeMux) error) {
	env := Env{
		PluginID:      firstNonEmpty(os.Getenv("VTL_PLUGIN_ID"), pluginID),
		NodeID:        os.Getenv("VTL_NODE_ID"),
		DataDir:       os.Getenv("VTL_DATA_DIR"),
		KernelURL:     os.Getenv("VTL_KERNEL_URL"),
		InternalToken: os.Getenv("VTL_INTERNAL_TOKEN"),
	}
	mux := http.NewServeMux()
	if err := initFn(env, mux); err != nil {
		fmt.Fprintf(os.Stderr, "[%s] init failed: %v\n", env.PluginID, err)
		os.Exit(1)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Fprintf(os.Stderr, "[%s] listen loopback failed: %v\n", env.PluginID, err)
		os.Exit(1)
	}
	defer ln.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Exit promptly if the supervisor closes stdin pipe.
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		stop()
	}()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if env.InternalToken != "" && r.Header.Get(InternalTokenHeader) != env.InternalToken {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			mux.ServeHTTP(w, r)
		}),
	}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shCtx)
	}()

	ready, _ := json.Marshal(map[string]any{
		"vtl_ready": true,
		"addr":      ln.Addr().String(),
	})
	_, _ = fmt.Fprintln(os.Stdout, string(ready))

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "[%s] serve failed: %v\n", env.PluginID, err)
		os.Exit(1)
	}
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return strings.TrimSpace(a)
	}
	return b
}
