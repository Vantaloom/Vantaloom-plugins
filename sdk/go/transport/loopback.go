package transport

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

type loopbackRewriteTransport struct {
	addr          string
	internalToken string
	base          *http.Transport
}

func (t *loopbackRewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = t.addr
	clone.Host = t.addr
	if t.internalToken != "" && clone.Header.Get(InternalTokenHeader) == "" {
		clone.Header.Set(InternalTokenHeader, t.internalToken)
	}
	return t.base.RoundTrip(clone)
}

// DialLoopbackHTTP connects to a language-agnostic plugin serving plain HTTP/1.1 or h2c on a
// loopback address (127.0.0.1 / [::1]). Any language (Rust, Node.js, Python, Go, C++, Zig) can
// implement a Vantaloom plugin with its standard HTTP server without needing Yamux.
func DialLoopbackHTTP(addr, internalToken string) (*ClientConn, error) {
	trimmed := strings.TrimSpace(addr)
	host, port, err := net.SplitHostPort(trimmed)
	if err != nil || port == "" {
		return nil, fmt.Errorf("transport: invalid loopback-http addr %q", addr)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return nil, fmt.Errorf("transport: loopback-http addr %q must be a loopback IP (127.0.0.1 or ::1)", addr)
	}
	base := &http.Transport{
		Proxy:               nil,
		MaxIdleConns:        64,
		MaxIdleConnsPerHost: 64,
		IdleConnTimeout:     90 * time.Second,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
	}
	return &ClientConn{
		loopbackAddr: trimmed,
		httpClient: &http.Client{
			Transport: &loopbackRewriteTransport{
				addr:          trimmed,
				internalToken: internalToken,
				base:          base,
			},
		},
		closeFn: func() error {
			base.CloseIdleConnections()
			return nil
		},
	}, nil
}

var errRawChannelRequiresYamux = errors.New("transport: rawstream channel requires stdio-yamux transport")
