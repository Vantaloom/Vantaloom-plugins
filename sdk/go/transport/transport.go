// Package transport implements Vantaloom v3's dual-mode, dual-rail IPC bus between the Kernel and Go plugins:
//  1. Cold/Standard Rail: Reflection-free `vtcodec` ConnectRPC over HTTP/2 (`h2c`) multiplexed on Yamux streams
//     (or zero-socket in-process memory dispatch during single-binary/test execution).
//  2. Hot Fast-Lane Rail: Dedicated Yamux streams speaking 16-byte fixed-header `RawStream` frames with
//     4-tier QoS preemption (`P0_INTERACTIVE`..`P3_BULK`) for 100MB/s byte streams without HTTP framing overhead.
package transport

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"connectrpc.com/connect"
	"github.com/hashicorp/yamux"
	"golang.org/x/net/http2"
	"golang.org/x/net/http2/h2c"

	"vantaloom.dev/proto/rawstream"
	"vantaloom.dev/proto/vtcodec"
	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	"vantaloom.dev/sdk/go/node"
)

const (
	streamPrefaceHTTP byte = 0x48 // 'H' -> ConnectRPC HTTP/2 stream
	streamPrefaceRaw  byte = 0x56 // 'V' -> Dedicated RawStream fast-lane channel
)

// RawChannelHandler handles a dedicated bidirectional RawStream channel opened on a plugin session.
type RawChannelHandler func(ctx context.Context, r io.Reader, sched *rawstream.PriorityScheduler) error

type protoTargetCarrier interface {
	GetTarget() *commonv1.NodeTarget
}

type protoMetaCarrier interface {
	GetMeta() *commonv1.CommandMeta
}

func extractTargetFromMsg(msg any) string {
	if msg == nil {
		return ""
	}
	if tc, ok := msg.(protoTargetCarrier); ok && tc.GetTarget() != nil {
		if id := tc.GetTarget().GetNodeId(); id != "" && id != node.LocalID {
			return id
		}
	}
	if mc, ok := msg.(protoMetaCarrier); ok && mc.GetMeta() != nil {
		if id := mc.GetMeta().GetTargetNodeId(); id != "" && id != node.LocalID {
			return id
		}
	}
	return ""
}

type nodeRoutingInterceptor struct{}

func (nodeRoutingInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		if req.Header().Get(node.HeaderTargetNode) == "" {
			if msgTarget := extractTargetFromMsg(req.Any()); msgTarget != "" && node.TargetNodeFrom(ctx) == node.LocalID {
				req.Header().Set(node.HeaderTargetNode, msgTarget)
			}
		}
		node.InjectHeaders(ctx, req.Header())
		return next(ctx, req)
	}
}

func (nodeRoutingInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return func(ctx context.Context, spec connect.Spec) connect.StreamingClientConn {
		conn := next(ctx, spec)
		// Do NOT write default `X-Vantaloom-Node-Id: local` here before `connect-go` merges `req.Header()`
		// (which uses append semantics and would otherwise leave `"local"` at index 0 ahead of `req.Header()`'s peer ID).
		node.InjectHeadersIfAbsent(ctx, conn.RequestHeader())
		return &nodeStreamingClientConn{StreamingClientConn: conn, ctx: ctx}
	}
}

func (nodeRoutingInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

type nodeStreamingClientConn struct {
	connect.StreamingClientConn
	ctx      context.Context
	sentOnce bool
}

func (c *nodeStreamingClientConn) Send(msg any) error {
	if !c.sentOnce {
		c.sentOnce = true
		hdr := c.RequestHeader()
		if vals := hdr.Values(node.HeaderTargetNode); len(vals) > 1 {
			chosen := vals[len(vals)-1]
			for i := len(vals) - 1; i >= 0; i-- {
				if vals[i] != "" && vals[i] != node.LocalID {
					chosen = vals[i]
					break
				}
			}
			hdr.Set(node.HeaderTargetNode, chosen)
		}
		cur := hdr.Get(node.HeaderTargetNode)
		if (cur == "" || cur == node.LocalID) && node.TargetNodeFrom(c.ctx) == node.LocalID {
			if msgTarget := extractTargetFromMsg(msg); msgTarget != "" {
				hdr.Set(node.HeaderTargetNode, msgTarget)
			}
		}
		node.InjectHeaders(c.ctx, hdr)
	}
	return c.StreamingClientConn.Send(msg)
}

// DefaultConnectOptions returns Connect client/handler options pre-configured with zero-reflection `vtcodec`
// and automatic `nodeId` / QoS header propagation across both unary and streaming RPCs.
func DefaultConnectOptions() []connect.ClientOption {
	return []connect.ClientOption{
		vtcodec.NewOption(),
		connect.WithInterceptors(nodeRoutingInterceptor{}),
	}
}

// DefaultHandlerOptions returns Connect handler options pre-configured with zero-reflection `vtcodec`.
func DefaultHandlerOptions() []connect.HandlerOption {
	return []connect.HandlerOption{
		vtcodec.NewOption(),
	}
}

func defaultYamuxConfig() *yamux.Config {
	cfg := yamux.DefaultConfig()
	cfg.AcceptBacklog = 4096
	cfg.MaxStreamWindowSize = 16 * 1024 * 1024 // 16 MiB per-stream window so 500x 512 KiB responses never stall
	cfg.EnableKeepAlive = true
	cfg.KeepAliveInterval = 15 * time.Second
	cfg.LogOutput = io.Discard
	return cfg
}

type prefacedConn struct {
	net.Conn
	first [1]byte
	read0 bool
}

func (c *prefacedConn) Read(p []byte) (int, error) {
	if !c.read0 {
		if len(p) == 0 {
			return 0, nil
		}
		c.read0 = true
		p[0] = c.first[0]
		if len(p) == 1 {
			return 1, nil
		}
		n, err := c.Conn.Read(p[1:])
		return n + 1, err
	}
	return c.Conn.Read(p)
}

type chanListener struct {
	ctx   context.Context
	conns chan net.Conn
	once  sync.Once
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case <-l.ctx.Done():
		return nil, net.ErrClosed
	case c, ok := <-l.conns:
		if !ok {
			return nil, net.ErrClosed
		}
		return c, nil
	}
}

func (l *chanListener) Close() error {
	l.once.Do(func() { close(l.conns) })
	return nil
}

func (l *chanListener) Addr() net.Addr {
	return dummyAddr("plugin-yamux")
}

type dummyAddr string

func (a dummyAddr) Network() string { return string(a) }
func (a dummyAddr) String() string  { return string(a) }

// ServePlugin runs a multiplexed ConnectRPC (`h2c`) + `RawStream` server over rwc until ctx is cancelled or rwc closes.
func ServePlugin(ctx context.Context, rwc io.ReadWriteCloser, handler http.Handler, rawHandler RawChannelHandler) error {
	session, err := yamux.Server(rwc, defaultYamuxConfig())
	if err != nil {
		return err
	}
	subCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		<-subCtx.Done()
		_ = session.Close()
	}()

	httpLn := &chanListener{ctx: subCtx, conns: make(chan net.Conn, 512)}
	defer httpLn.Close()

	h2s := &http2.Server{
		MaxConcurrentStreams:         8192,
		MaxReadFrameSize:             256 * 1024,
		MaxUploadBufferPerConnection: 64 * 1024 * 1024,
		MaxUploadBufferPerStream:     16 * 1024 * 1024,
	}
	httpSrv := &http.Server{
		Handler: h2c.NewHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handler.ServeHTTP(w, r.WithContext(node.ExtractContext(r.Context(), r.Header)))
		}), h2s),
	}
	go func() {
		_ = httpSrv.Serve(httpLn)
	}()
	defer httpSrv.Close()

	for {
		stream, err := session.AcceptStream()
		if err != nil {
			if subCtx.Err() != nil || errors.Is(err, io.EOF) || errors.Is(err, yamux.ErrSessionShutdown) {
				return nil
			}
			return err
		}

		go func(st net.Conn) {
			var tag [1]byte
			if _, err := io.ReadFull(st, tag[:]); err != nil {
				_ = st.Close()
				return
			}
			switch tag[0] {
			case streamPrefaceHTTP:
				select {
				case httpLn.conns <- st:
				case <-subCtx.Done():
					_ = st.Close()
				}
			case streamPrefaceRaw:
				if rawHandler == nil {
					_ = st.Close()
					return
				}
				sched := rawstream.NewPriorityScheduler(4096)
				var wg sync.WaitGroup
				wg.Add(1)
				go func() {
					defer wg.Done()
					_ = sched.DrainTo(st)
				}()
				_ = rawHandler(subCtx, st, sched)
				sched.Close()
				wg.Wait()
				_ = st.Close()
			default:
				// Unknown preface -> might be raw HTTP without tag; push back first byte
				select {
				case httpLn.conns <- &prefacedConn{Conn: st, first: tag}:
				case <-subCtx.Done():
					_ = st.Close()
				}
			}
		}(stream)
	}
}

// ClientConn wraps a client connection to an out-of-process plugin (stdio-yamux or loopback-http).
type ClientConn struct {
	session      *yamux.Session
	loopbackAddr string
	httpClient   *http.Client
	closeFn      func() error
}

// DialPlugin establishes a multiplexed ConnectRPC (`h2c`) + `RawStream` client over rwc.
func DialPlugin(rwc io.ReadWriteCloser) (*ClientConn, error) {
	session, err := yamux.Client(rwc, defaultYamuxConfig())
	if err != nil {
		return nil, err
	}

	h2Transport := &http2.Transport{
		AllowHTTP:                  true,
		MaxReadFrameSize:           256 * 1024,
		StrictMaxConcurrentStreams: false,
		DialTLSContext: func(ctx context.Context, _, _ string, _ *tls.Config) (net.Conn, error) {
			st, err := session.OpenStream()
			if err != nil {
				return nil, err
			}
			if _, err := st.Write([]byte{streamPrefaceHTTP}); err != nil {
				_ = st.Close()
				return nil, err
			}
			return st, nil
		},
	}

	return &ClientConn{
		session: session,
		httpClient: &http.Client{
			Transport: h2Transport,
		},
	}, nil
}

// HTTPClient returns the multiplexed HTTP/2 client suitable for `connect.New*Client(conn.HTTPClient(), "http://plugin", DefaultConnectOptions()...)`.
func (c *ClientConn) HTTPClient() connect.HTTPClient {
	return c.httpClient
}

// OpenRawTCPStream opens a raw stream for HTTP/1.1 WebSocket upgrade splicing.
func (c *ClientConn) OpenRawTCPStream() (net.Conn, error) {
	if c.session != nil {
		return c.session.OpenStream()
	}
	if c.loopbackAddr != "" {
		return net.DialTimeout("tcp", c.loopbackAddr, 5*time.Second)
	}
	return nil, net.ErrClosed
}

// OpenRawChannel opens a dedicated 16-byte `RawStream` fast-lane channel with its own 4-tier QoS outbound scheduler.
func (c *ClientConn) OpenRawChannel() (reader io.ReadCloser, sched *rawstream.PriorityScheduler, closeFn func() error, err error) {
	if c.session == nil {
		return nil, nil, nil, errRawChannelRequiresYamux
	}
	st, err := c.session.OpenStream()
	if err != nil {
		return nil, nil, nil, err
	}
	if _, err := st.Write([]byte{streamPrefaceRaw}); err != nil {
		_ = st.Close()
		return nil, nil, nil, err
	}

	sched = rawstream.NewPriorityScheduler(4096)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = sched.DrainTo(st)
	}()

	var once sync.Once
	closeFn = func() error {
		var cerr error
		once.Do(func() {
			sched.Close()
			<-done
			cerr = st.Close()
		})
		return cerr
	}
	return st, sched, closeFn, nil
}

func (c *ClientConn) Close() error {
	if c.closeFn != nil {
		return c.closeFn()
	}
	if c.session != nil {
		return c.session.Close()
	}
	return nil
}

// InProcessHTTPClient dispatches unary & streaming ConnectRPC calls directly to handler in memory without OS sockets.
type InProcessHTTPClient struct {
	handler http.Handler
}

func NewInProcessHTTPClient(handler http.Handler) *InProcessHTTPClient {
	return &InProcessHTTPClient{handler: handler}
}

type streamingPipeResponseWriter struct {
	header     http.Header
	pw         *io.PipeWriter
	statusCh   chan int
	wroteOnce  sync.Once
	statusCode int
}

func (w *streamingPipeResponseWriter) Header() http.Header {
	return w.header
}

func (w *streamingPipeResponseWriter) WriteHeader(code int) {
	w.wroteOnce.Do(func() {
		w.statusCode = code
		w.statusCh <- code
	})
}

func (w *streamingPipeResponseWriter) Write(p []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.pw.Write(p)
}

func (w *streamingPipeResponseWriter) Flush() {
	w.WriteHeader(http.StatusOK)
}

func (c *InProcessHTTPClient) Do(req *http.Request) (*http.Response, error) {
	pr, pw := io.Pipe()
	rw := &streamingPipeResponseWriter{
		header:   make(http.Header),
		pw:       pw,
		statusCh: make(chan int, 1),
	}

	if req.Body == nil {
		req.Body = io.NopCloser(bytes.NewReader(nil))
	}

	go func() {
		defer pw.Close()
		c.handler.ServeHTTP(rw, req.WithContext(node.ExtractContext(req.Context(), req.Header)))
		rw.WriteHeader(http.StatusOK)
	}()

	select {
	case <-req.Context().Done():
		_ = pr.Close()
		return nil, req.Context().Err()
	case code := <-rw.statusCh:
		return &http.Response{
			StatusCode: code,
			Proto:      "HTTP/2.0",
			ProtoMajor: 2,
			Header:     rw.header.Clone(),
			Body:       pr,
			Request:    req,
		}, nil
	}
}
