package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/http2"

	"vantaloom.dev/sdk/go/node"
)

const (
	// CapabilityHeader routes an internal ConnectRPC/HTTP request to the active plugin currently providing that capability.
	CapabilityHeader = "X-Vantaloom-Capability"
	// InternalTokenHeader authenticates trusted plugin <-> kernel control & capability calls.
	InternalTokenHeader = "X-Vantaloom-Internal-Token"
	// CallerPluginHeader identifies the calling plugin scope for Vault namespace isolation and Topic ownership disposal.
	CallerPluginHeader = "X-Vantaloom-Caller-Plugin"
	// CallerGrantsHeader carries what the calling plugin may do beyond the others (pluginapi.Grant…), separated by commas.
	// Only the kernel sets it.
	CallerGrantsHeader = "X-Vantaloom-Caller-Grants"
)

var proxyChunkPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 32*1024)
		return &buf
	},
}

type capabilityRoundTripper struct {
	base          http.RoundTripper
	capability    string
	internalToken string
	callerPlugin  string
}

func (rt *capabilityRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	cloned := req.Clone(req.Context())
	if rt.capability != "" {
		cloned.Header.Set(CapabilityHeader, rt.capability)
	}
	if rt.internalToken != "" && cloned.Header.Get(InternalTokenHeader) == "" {
		cloned.Header.Set(InternalTokenHeader, rt.internalToken)
	}
	if rt.callerPlugin != "" && cloned.Header.Get(CallerPluginHeader) == "" {
		cloned.Header.Set(CallerPluginHeader, rt.callerPlugin)
	}
	node.InjectHeadersIfAbsent(req.Context(), cloned.Header)
	base := rt.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(cloned)
}

// NewPooledLoopbackClient constructs a bounded loopback HTTP/1.1 client that prevents ephemeral port exhaustion.
func NewPooledLoopbackClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        64,
			MaxIdleConnsPerHost: 64,
			IdleConnTimeout:     5 * time.Second,
			DisableCompression:  true,
		},
	}
}

// NewH2CLoopbackClient constructs a full-duplex multiplexed HTTP/2 cleartext (`h2c`) loopback client
// for out-of-process Go plugins communicating with `vantaloom-kernel` (supporting ConnectRPC BidiStream over 1 TCP socket).
func NewH2CLoopbackClient() *http.Client {
	var dialer net.Dialer
	return &http.Client{
		Transport: &http2.Transport{
			AllowHTTP:                  true,
			MaxReadFrameSize:           256 * 1024,
			StrictMaxConcurrentStreams: false,
			ReadIdleTimeout:            30 * time.Second,
			PingTimeout:                10 * time.Second,
			DialTLSContext: func(ctx context.Context, network, addr string, _ *tls.Config) (net.Conn, error) {
				return dialer.DialContext(ctx, network, addr)
			},
		},
	}
}

// CapabilityHTTPClient wraps `base` so every request carries `X-Vantaloom-Capability`, internal auth token, and caller plugin ID.
func CapabilityHTTPClient(base *http.Client, capability string, internalToken string, callerPlugin string) *http.Client {
	var baseRT http.RoundTripper
	var timeout time.Duration
	if base != nil {
		baseRT = base.Transport
		timeout = base.Timeout
	} else {
		baseRT = NewPooledLoopbackClient().Transport
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &capabilityRoundTripper{
			base:          baseRT,
			capability:    capability,
			internalToken: internalToken,
			callerPlugin:  callerPlugin,
		},
	}
}

// IsStreamingContentType detects ConnectRPC streaming, gRPC, and SSE responses that require immediate chunk flushing.
func IsStreamingContentType(ct string) bool {
	ct = strings.ToLower(ct)
	return strings.HasPrefix(ct, "application/connect+") ||
		strings.HasPrefix(ct, "text/event-stream") ||
		strings.HasPrefix(ct, "application/grpc") ||
		strings.HasPrefix(ct, "application/vnd.vantaloom.rawstream")
}

// ForwardResponse answers w with the reply of an upstream. If that breaks off halfway, the request is aborted the way
// httputil.ReverseProxy does it: returning normally would make half a reply look like a whole one.
func ForwardResponse(w http.ResponseWriter, resp *http.Response) {
	if err := CopyResponseStreaming(w, resp, false); err != nil {
		panic(http.ErrAbortHandler)
	}
}

// CopyResponseStreaming copies upstream HTTP status, headers, body, and trailers to `w` using a pooled 32KiB buffer,
// flushing every chunk when streaming or when `alwaysFlush` is true.
func CopyResponseStreaming(w http.ResponseWriter, resp *http.Response, alwaysFlush bool) error {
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

	flusher, canFlush := w.(http.Flusher)
	shouldFlush := canFlush && (alwaysFlush || IsStreamingContentType(resp.Header.Get("Content-Type")))
	if shouldFlush {
		flusher.Flush()
	}

	bufPtr := proxyChunkPool.Get().(*[]byte)
	buf := *bufPtr
	defer proxyChunkPool.Put(bufPtr)

	for {
		n, rErr := resp.Body.Read(buf)
		if n > 0 {
			if _, wErr := w.Write(buf[:n]); wErr != nil {
				return wErr
			}
			if shouldFlush {
				flusher.Flush()
			}
		}
		if rErr != nil {
			if errors.Is(rErr, io.EOF) {
				break
			}
			return rErr
		}
	}
	for k, vals := range resp.Trailer {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	return nil
}
