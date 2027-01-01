package plugin

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"vantaloom.dev/proto/gen/vantaloom/kernel/v1/kernelv1connect"
	"vantaloom.dev/sdk/go/node"
	"vantaloom.dev/sdk/go/runtimectl"
	"vantaloom.dev/sdk/go/transport"
)

type stdioDuplex struct {
	r io.ReadCloser
	w io.WriteCloser
}

func (s stdioDuplex) Read(p []byte) (int, error)  { return s.r.Read(p) }
func (s stdioDuplex) Write(p []byte) (int, error) { return s.w.Write(p) }
func (s stdioDuplex) Close() error {
	_ = s.w.Close()
	return s.r.Close()
}

// RuntimeEnv provides every out-of-process Go plugin with a unified Cordis runtime handle:
// data directory, capability-routed ConnectRPC HTTP clients, Kernel Vault access, topic publishing
// with automatic plugin-disposal rollback, and Supervisor Activity Leases.
type RuntimeEnv struct {
	PluginID      string
	NodeID        string
	DataDir       string
	KernelURL     string
	InternalToken string
	BaseClient    *http.Client
	errors        *errorReporter
}

// EffectiveNodeID returns this machine's canonical NodeID if configured, falling back to "local".
func (e RuntimeEnv) EffectiveNodeID() string {
	if id := strings.TrimSpace(e.NodeID); id != "" {
		return id
	}
	return node.LocalID
}

// CapabilityClient returns an `*http.Client` that routes RPCs via `X-Vantaloom-Capability` through the Kernel Gateway.
func (e RuntimeEnv) CapabilityClient(capability string) *http.Client {
	return transport.CapabilityHTTPClient(e.BaseClient, capability, e.InternalToken, e.PluginID)
}

// IsCapabilityUnavailable reports whether a Connect/HTTP RPC failed specifically because the target
// capability has no active provider plugin in the Kernel right now.
func IsCapabilityUnavailable(err error) bool {
	return err != nil && strings.Contains(err.Error(), "capability provider unavailable")
}

// KernelTransportClient returns an authenticated client to `KernelTransportService`.
func (e RuntimeEnv) KernelTransportClient() kernelv1connect.KernelTransportServiceClient {
	hc := transport.CapabilityHTTPClient(e.BaseClient, "", e.InternalToken, e.PluginID)
	return kernelv1connect.NewKernelTransportServiceClient(hc, e.KernelURL, transport.DefaultConnectOptions()...)
}

// KernelProcessClient returns an authenticated client to `KernelProcessService` (plugin processes, their Go runtimes,
// GC settings and memory release; L72). The kernel accepts it from plugins only.
func (e RuntimeEnv) KernelProcessClient() kernelv1connect.KernelProcessServiceClient {
	hc := transport.CapabilityHTTPClient(e.BaseClient, "", e.InternalToken, e.PluginID)
	return kernelv1connect.NewKernelProcessServiceClient(hc, e.KernelURL, transport.DefaultConnectOptions()...)
}

// VaultClient returns an authenticated client to the Kernel's single AES-256-GCM `KernelVaultService`,
// automatically scoped to this plugin's `CallerPluginHeader`.
func (e RuntimeEnv) VaultClient() kernelv1connect.KernelVaultServiceClient {
	hc := transport.CapabilityHTTPClient(e.BaseClient, "", e.InternalToken, e.PluginID)
	return kernelv1connect.NewKernelVaultServiceClient(hc, e.KernelURL, transport.DefaultConnectOptions()...)
}

// PublishTopic publishes a JSON snapshot/delta onto the Kernel TopicBus tagged with `PluginID` ownership
// so the Kernel automatically retracts/disposes the topic when this plugin disables or unloads.
func (e RuntimeEnv) PublishTopic(ctx context.Context, topic string, payload any) error {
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
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, e.KernelURL+"/internal/kernel/publish-topic", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(transport.InternalTokenHeader, e.InternalToken)
	req.Header.Set(transport.CallerPluginHeader, e.PluginID)
	client := e.BaseClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_, _ = io.Copy(io.Discard, resp.Body)
		return fmt.Errorf("plugin: publish topic %q failed with HTTP %d: %s", topic, resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// AcquireLease says that work is under way that stopping the plugin would cut off: a turn, a command, an approval. The
// kernel does not put the plugin to sleep meanwhile, and an update of it waits. Calling the returned release drops the
// lease (idempotent and goroutine-safe). For a plugin that only has to stay awake use StayAwake: with this one it could
// never be updated.
func (e RuntimeEnv) AcquireLease(reason string) func() {
	return e.AcquireLeaseContext(context.Background(), reason)
}

// StayAwake keeps the plugin from being put to sleep while it stands by: a listener, a tray icon, armed timers. It has
// nothing to lose when it is replaced by a new version, which takes up the same post when it starts.
func (e RuntimeEnv) StayAwake(reason string) func() {
	return e.StayAwakeContext(context.Background(), reason)
}

// StayAwakeContext is like StayAwake and ends with ctx.
func (e RuntimeEnv) StayAwakeContext(ctx context.Context, reason string) func() {
	return e.holdLease(ctx, reason, true)
}

func (e RuntimeEnv) postLease(parentCtx context.Context, leaseID, op, reason string, resident bool) error {
	payload, err := json.Marshal(map[string]any{
		"pluginId": e.PluginID,
		"leaseId":  leaseID,
		"op":       op,
		"reason":   reason,
		"resident": resident,
	})
	if err != nil {
		return err
	}
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithTimeout(parentCtx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.KernelURL+"/internal/kernel/lease", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(transport.InternalTokenHeader, e.InternalToken)
	req.Header.Set(transport.CallerPluginHeader, e.PluginID)
	client := e.BaseClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_, _ = io.Copy(io.Discard, resp.Body)
		return fmt.Errorf("plugin: lease %s (%s) failed with HTTP %d: %s", op, leaseID, resp.StatusCode, strings.TrimSpace(string(errBody)))
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// AcquireLeaseContext is like `AcquireLease`, and also terminates the renewal ticker automatically when `parentCtx` cancels.
func (e RuntimeEnv) AcquireLeaseContext(parentCtx context.Context, reason string) func() {
	return e.holdLease(parentCtx, reason, false)
}

func (e RuntimeEnv) holdLease(parentCtx context.Context, reason string, resident bool) func() {
	if e.KernelURL == "" || e.InternalToken == "" || e.PluginID == "" {
		return func() {}
	}
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	leaseID := fmt.Sprintf("%s-%s", e.PluginID, hex.EncodeToString(b[:]))

	sendOp := func(op string) {
		if err := e.postLease(context.Background(), leaseID, op, reason, resident); err != nil {
			e.ReportError("lease."+op, err)
			fmt.Fprintf(os.Stderr, "[%s] kernel lease %s failed\n", e.PluginID, op)
		}
	}

	var opMu sync.Mutex
	closed := false
	sendOp("acquire")

	stopCh := make(chan struct{})
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-parentCtx.Done():
				return
			case <-ticker.C:
				opMu.Lock()
				if !closed {
					sendOp("renew")
				}
				opMu.Unlock()
			}
		}
	}()

	var once sync.Once
	return func() {
		once.Do(func() {
			opMu.Lock()
			closed = true
			close(stopCh)
			sendOp("release")
			opMu.Unlock()
		})
	}
}

// MountFunc wires a plugin's HTTP/ConnectRPC handlers and scoped background effects onto `scope` and `mux`.
type MountFunc func(env RuntimeEnv, scope *Scope, mux *http.ServeMux) error

// Run boots an out-of-process Go plugin over Yamux stdio using a real Cordis `*Host` & `*Scope`,
// guaranteeing deterministic LIFO cleanup of all effects and goroutines on shutdown.
func Run(pluginID string, mount MountFunc) {
	RunWithRawStream(pluginID, nil, mount)
}

// RunSuite boots the plugin of a suite that this process was started as. Each plugin runs in a process of its own, also
// when they share the program.
func RunSuite(plugins map[string]MountFunc) {
	id := os.Getenv("VTL_PLUGIN_ID")
	mount := plugins[id]
	if mount == nil {
		fmt.Fprintf(os.Stderr, "[plugin] this program has no plugin %q\n", id)
		os.Exit(1)
	}
	Run(id, mount)
}

// RunWithRawStream boots a Go plugin with an optional 16B RawStream binary handler.
func RunWithRawStream(pluginID string, rawHandler transport.RawChannelHandler, mount MountFunc) {
	dataDirFlag := flag.String("data-dir", "", "Vantaloom data directory")
	flag.Parse()

	dataDir := strings.TrimSpace(*dataDirFlag)
	if dataDir == "" {
		dataDir = strings.TrimSpace(os.Getenv("VTL_DATA_DIR"))
	}
	if dataDir == "" {
		dataDir = os.TempDir()
	}
	_ = os.MkdirAll(dataDir, 0o755)

	if envID := strings.TrimSpace(os.Getenv("VTL_PLUGIN_ID")); envID != "" {
		pluginID = envID
	}
	kURL := strings.TrimRight(strings.TrimSpace(os.Getenv("VTL_KERNEL_URL")), "/")
	resolvedNodeID := strings.TrimSpace(os.Getenv("VTL_NODE_ID"))
	if resolvedNodeID == "" {
		if loaded, err := node.LoadOrInitNodeID(dataDir); err == nil && loaded != "" {
			resolvedNodeID = loaded
		} else {
			resolvedNodeID = node.LocalID
		}
	}
	env := RuntimeEnv{
		PluginID:      pluginID,
		NodeID:        resolvedNodeID,
		DataDir:       dataDir,
		KernelURL:     kURL,
		InternalToken: strings.TrimSpace(os.Getenv("VTL_INTERNAL_TOKEN")),
		BaseClient:    transport.NewH2CLoopbackClient(),
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	env.startErrorReporter(ctx)

	mux := http.NewServeMux()
	// Every Go plugin answers the kernel's runtime control (GC statistics and settings, release memory; L72). Its path is
	// in no manifest's routes: only the kernel reaches it, over this plugin's own connection.
	runtimectl.Mount(mux)
	host := NewHost(ctx)
	if err := host.Register(Descriptor{
		ID:             pluginID,
		Name:           pluginID,
		Category:       CategoryBuiltin,
		DefaultEnabled: true,
		Apply: func(scope *Scope) error {
			return mount(env, scope, mux)
		},
	}); err != nil {
		fmt.Fprintf(os.Stderr, "[%s] plugin host register failed: %v\n", pluginID, err)
		os.Exit(1)
	}

	_ = transport.ServePlugin(ctx, stdioDuplex{r: os.Stdin, w: os.Stdout}, mux, rawHandler)
	host.Close()
}
