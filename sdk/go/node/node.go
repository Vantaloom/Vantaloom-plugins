// Package node implements native multi-machine addressing (`nodeId`), QoS metadata propagation,
// and the `RemoteTransport` seam (completing DECISIONS.md D-24 & B-05).
//
// Business plugins write 100% single-machine local logic; when `builtin.loomnet` is disabled,
// only `local` resolves. Enabling `loomnet` binds the RemoteTransport seam to transparently
// forward ConnectRPC and RawStream traffic to remote nodes with zero `/v1/remote/*` glue in plugins.
package node

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
)

const (
	// LocalID is the canonical alias for the current machine when addressed locally.
	LocalID = "local"

	HeaderTargetNode    = "X-Vantaloom-Node-Id"
	HeaderQosTier       = "X-Vantaloom-Qos-Tier"
	HeaderCommandID     = "X-Vantaloom-Command-Id"
	HeaderOriginNode    = "X-Vantaloom-Origin-Node"
	HeaderOriginPlugin  = "X-Vantaloom-Origin-Plugin"
	HeaderAllowedScopes = "X-Vantaloom-Allowed-Scopes"
	HeaderPeerAuth      = "X-Vantaloom-Peer-Auth"
	HeaderHopCount      = "X-Vantaloom-Hop-Count"
	HeaderHarnessStage2 = "X-Vantaloom-Harness-Stage2"

	PeerAuthLoomnetMTLS = "loomnet-mtls-v1"
	MaxRoutingHops      = 2
)

var (
	ErrRemoteDisabled = errors.New("node: remote node routing unavailable (builtin.loomnet is not active)")
	ErrNodeOffline    = errors.New("node: target remote machine is offline")
)

// NormalizeID maps empty or whitespace node IDs to canonical "local".
func NormalizeID(id string) string {
	trimmed := strings.TrimSpace(id)
	if trimmed == "" {
		return LocalID
	}
	return trimmed
}

// IsLocal reports whether id refers to the current machine (empty, "local", or matching selfID).
func IsLocal(id string, selfID string) bool {
	n := NormalizeID(id)
	if n == LocalID {
		return true
	}
	return selfID != "" && n == selfID
}

type ctxKeyTargetNode struct{}
type ctxKeyQos struct{}
type ctxKeyCommandID struct{}
type ctxKeyOriginNode struct{}
type ctxKeyOriginPlugin struct{}
type ctxKeyAllowedScopes struct{}
type ctxKeyHopCount struct{}

func WithTargetNode(ctx context.Context, nodeID string) context.Context {
	return context.WithValue(ctx, ctxKeyTargetNode{}, NormalizeID(nodeID))
}

func hasExplicitTargetNode(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(ctxKeyTargetNode{}).(string)
	return v, ok && v != ""
}

func TargetNodeFrom(ctx context.Context) string {
	if v, ok := hasExplicitTargetNode(ctx); ok {
		return v
	}
	return LocalID
}

func WithQos(ctx context.Context, tier commonv1.QosTier) context.Context {
	return context.WithValue(ctx, ctxKeyQos{}, tier)
}

func QosFrom(ctx context.Context) commonv1.QosTier {
	if v, ok := ctx.Value(ctxKeyQos{}).(commonv1.QosTier); ok && v != commonv1.QosTier_QOS_TIER_UNSPECIFIED {
		return v
	}
	return commonv1.QosTier_QOS_TIER_P1_CONTROL
}

func WithCommandID(ctx context.Context, cmdID string) context.Context {
	return context.WithValue(ctx, ctxKeyCommandID{}, cmdID)
}

func CommandIDFrom(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyCommandID{}).(string); ok {
		return v
	}
	return ""
}

func WithOriginNode(ctx context.Context, originNodeID string) context.Context {
	return context.WithValue(ctx, ctxKeyOriginNode{}, strings.TrimSpace(originNodeID))
}

func OriginNodeFrom(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyOriginNode{}).(string); ok {
		return v
	}
	return ""
}

func WithOriginPlugin(ctx context.Context, pluginID string) context.Context {
	return context.WithValue(ctx, ctxKeyOriginPlugin{}, strings.TrimSpace(pluginID))
}

func OriginPluginFrom(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyOriginPlugin{}).(string); ok {
		return v
	}
	return ""
}

func WithAllowedScopes(ctx context.Context, scopes []string) context.Context {
	clean := make([]string, 0, len(scopes))
	for _, s := range scopes {
		if t := strings.TrimSpace(s); t != "" {
			clean = append(clean, t)
		}
	}
	return context.WithValue(ctx, ctxKeyAllowedScopes{}, clean)
}

func AllowedScopesFrom(ctx context.Context) []string {
	if v, ok := ctx.Value(ctxKeyAllowedScopes{}).([]string); ok {
		return v
	}
	return nil
}

func WithHopCount(ctx context.Context, hops int) context.Context {
	return context.WithValue(ctx, ctxKeyHopCount{}, hops)
}

func HopCountFrom(ctx context.Context) int {
	if v, ok := ctx.Value(ctxKeyHopCount{}).(int); ok {
		return v
	}
	return 0
}

// InjectHeaders writes nodeId, QoS tier, and idempotency commandId onto outbound HTTP/Connect headers.
// An explicit X-Vantaloom-Node-Id already present on hdr is preserved unless ctx carries an explicit WithTargetNode.
func InjectHeaders(ctx context.Context, hdr http.Header) {
	if target, explicit := hasExplicitTargetNode(ctx); explicit {
		hdr.Set(HeaderTargetNode, target)
	} else if hdr.Get(HeaderTargetNode) == "" {
		hdr.Set(HeaderTargetNode, LocalID)
	}
	if hdr.Get(HeaderQosTier) == "" {
		hdr.Set(HeaderQosTier, strconv.Itoa(int(QosFrom(ctx))))
	}
	if cmdID := CommandIDFrom(ctx); cmdID != "" && hdr.Get(HeaderCommandID) == "" {
		hdr.Set(HeaderCommandID, cmdID)
	}
}

// InjectHeadersIfAbsent propagates context routing metadata onto outbound HTTP requests without overwriting caller headers.
func InjectHeadersIfAbsent(ctx context.Context, hdr http.Header) {
	if hdr.Get(HeaderTargetNode) == "" {
		if target, explicit := hasExplicitTargetNode(ctx); explicit {
			hdr.Set(HeaderTargetNode, target)
		}
	}
	if hdr.Get(HeaderQosTier) == "" {
		if v, ok := ctx.Value(ctxKeyQos{}).(commonv1.QosTier); ok && v != commonv1.QosTier_QOS_TIER_UNSPECIFIED {
			hdr.Set(HeaderQosTier, strconv.Itoa(int(v)))
		}
	}
	if cmdID := CommandIDFrom(ctx); cmdID != "" && hdr.Get(HeaderCommandID) == "" {
		hdr.Set(HeaderCommandID, cmdID)
	}
}

// ExtractContext populates context metadata from inbound HTTP/Connect headers.
func ExtractContext(ctx context.Context, hdr http.Header) context.Context {
	if n := hdr.Get(HeaderTargetNode); n != "" {
		ctx = WithTargetNode(ctx, n)
	}
	if q := hdr.Get(HeaderQosTier); q != "" {
		if parsed, err := strconv.Atoi(q); err == nil && parsed >= 1 && parsed <= 4 {
			ctx = WithQos(ctx, commonv1.QosTier(parsed))
		}
	}
	if cmdID := hdr.Get(HeaderCommandID); cmdID != "" {
		ctx = WithCommandID(ctx, cmdID)
	}
	if origin := strings.TrimSpace(hdr.Get(HeaderOriginNode)); origin != "" {
		ctx = WithOriginNode(ctx, origin)
	}
	if originPlugin := strings.TrimSpace(hdr.Get(HeaderOriginPlugin)); originPlugin != "" {
		ctx = WithOriginPlugin(ctx, originPlugin)
	}
	if rawScopes := strings.TrimSpace(hdr.Get(HeaderAllowedScopes)); rawScopes != "" {
		ctx = WithAllowedScopes(ctx, strings.Split(rawScopes, ","))
	}
	if rawHops := strings.TrimSpace(hdr.Get(HeaderHopCount)); rawHops != "" {
		if hops, err := strconv.Atoi(rawHops); err == nil && hops >= 0 {
			ctx = WithHopCount(ctx, hops)
		}
	}
	return ctx
}

// RemoteProvider is implemented by `builtin.loomnet` at M09 to handle cross-machine RPC & RawStream forwarding.
type RemoteProvider interface {
	RoundTripNode(nodeID string, req *http.Request) (*http.Response, error)
	OpenRawStream(ctx context.Context, nodeID string, service string) (io.ReadWriteCloser, error)
}

// Router dispatches local traffic directly and delegates remote `nodeId` traffic to the active RemoteProvider.
type Router struct {
	selfID   atomic.Pointer[string]
	localMux http.Handler
	remote   atomic.Pointer[RemoteProvider]
}

func NewRouter(selfID string, localMux http.Handler) *Router {
	r := &Router{
		localMux: localMux,
	}
	r.SetSelfID(selfID)
	return r
}

// SetSelfID atomically updates the canonical local node ID served by this router.
func (r *Router) SetSelfID(selfID string) {
	clean := strings.TrimSpace(selfID)
	if clean == "" {
		clean = LocalID
	}
	r.selfID.Store(&clean)
}

// SelfID returns the canonical node ID configured on this router.
func (r *Router) SelfID() string {
	if p := r.selfID.Load(); p != nil && *p != "" {
		return *p
	}
	return LocalID
}

// BindRemote attaches a RemoteProvider (e.g. `builtin.loomnet`) and returns an idempotent detach closure.
func (r *Router) BindRemote(p RemoteProvider) func() {
	r.remote.Store(&p)
	return func() {
		r.remote.CompareAndSwap(&p, nil)
	}
}

func writeConnectUnavailable(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = fmt.Fprintf(w, `{"code":"unavailable","message":%q}`, msg)
}

// ServeHTTP routes local requests to localMux and remote `nodeId` requests through RemoteProvider (or returns 503 Unavailable if disabled/unreachable).
func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	ctx := ExtractContext(req.Context(), req.Header)
	target := TargetNodeFrom(ctx)
	if IsLocal(target, r.SelfID()) {
		r.localMux.ServeHTTP(w, req.WithContext(ctx))
		return
	}

	provPtr := r.remote.Load()
	if provPtr == nil || *provPtr == nil {
		writeConnectUnavailable(w, fmt.Sprintf("%s: target=%s", ErrRemoteDisabled.Error(), target))
		return
	}

	resp, err := (*provPtr).RoundTripNode(target, req.WithContext(ctx))
	if err != nil {
		writeConnectUnavailable(w, err.Error())
		return
	}
	defer resp.Body.Close()

	for k, vals := range resp.Header {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	for k := range resp.Trailer {
		w.Header().Add("Trailer", k)
	}
	w.WriteHeader(resp.StatusCode)

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	isStream := strings.HasPrefix(ct, "application/connect+") ||
		strings.HasPrefix(ct, "text/event-stream") ||
		strings.HasPrefix(ct, "application/grpc") ||
		strings.HasPrefix(ct, "application/vnd.vantaloom.rawstream")
	if isStream {
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
			buf := make([]byte, 32*1024)
			for {
				n, rErr := resp.Body.Read(buf)
				if n > 0 {
					_, _ = w.Write(buf[:n])
					flusher.Flush()
				}
				if errors.Is(rErr, io.EOF) {
					break
				}
				if rErr != nil {
					panic(http.ErrAbortHandler) // half a reply must not look like a whole one
				}
			}
		} else if _, err := io.Copy(w, resp.Body); err != nil {
			panic(http.ErrAbortHandler)
		}
	} else if _, err := io.Copy(w, resp.Body); err != nil {
		panic(http.ErrAbortHandler)
	}
	for k, vals := range resp.Trailer {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
}

// OpenRawStream opens a binary fast-lane stream to target nodeID.
func (r *Router) OpenRawStream(ctx context.Context, nodeID, service string, localDial func(context.Context, string) (io.ReadWriteCloser, error)) (io.ReadWriteCloser, error) {
	if IsLocal(nodeID, r.SelfID()) {
		return localDial(ctx, service)
	}
	provPtr := r.remote.Load()
	if provPtr == nil || *provPtr == nil {
		return nil, fmt.Errorf("%w: target=%s", ErrRemoteDisabled, nodeID)
	}
	return (*provPtr).OpenRawStream(ctx, NormalizeID(nodeID), service)
}
