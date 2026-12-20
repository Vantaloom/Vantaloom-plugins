package loomwire

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	"vantaloom.dev/sdk/go/node"
	"vantaloom.dev/sdk/go/transport"
)

const (
	StreamKindRPC           byte = 0x01
	StreamKindProbe         byte = 0x02
	StreamKindPair          byte = 0x03
	StreamKindTunnel        byte = 0x04
	StreamKindTopology      byte = 0x05
	StreamKindAccessRequest byte = 0x06

	MaxFrameHeaderBytes = 256 * 1024
	MaxTunnelHops       = 4
)

// TunnelHeader precedes a `StreamKindTunnel` raw encrypted multi-hop stream (`A -> B -> C`).
type TunnelHeader struct {
	OriginNodeID string   `json:"originId"`
	OriginSPKI   string   `json:"originSpki"`
	TargetNodeID string   `json:"targetId"`
	TargetSPKI   string   `json:"targetSpki"`
	Visited      []string `json:"visited"`
}

type TunnelAck struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type RPCWireRequest struct {
	Method        string              `json:"m"`
	URI           string              `json:"u"`
	ContentLength int64               `json:"cl"`
	Headers       map[string][]string `json:"h"`
}

type RPCWireResponse struct {
	Status  int                 `json:"s"`
	Headers map[string][]string `json:"h"`
	Error   string              `json:"e,omitempty"`
}

func WriteLenJSON(w io.Writer, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(raw) > MaxFrameHeaderBytes {
		return fmt.Errorf("loomwire: frame header %d bytes exceeds limit %d", len(raw), MaxFrameHeaderBytes)
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(raw)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func ReadLenJSON(r io.Reader, dst any) error {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return err
	}
	sz := binary.BigEndian.Uint32(hdr[:])
	if sz == 0 || sz > MaxFrameHeaderBytes {
		return fmt.Errorf("loomwire: invalid frame header length %d", sz)
	}
	buf := make([]byte, sz)
	if _, err := io.ReadFull(r, buf); err != nil {
		return err
	}
	return json.Unmarshal(buf, dst)
}

func BuildSafeLocalKernelRequest(ctx context.Context, method, kernelURL, wireURI string, body io.Reader) (*http.Request, error) {
	if !strings.HasPrefix(wireURI, "/") || strings.HasPrefix(wireURI, "//") || strings.ContainsAny(wireURI, "\r\n") {
		return nil, errors.New("invalid request URI")
	}
	baseURL, err := url.Parse(strings.TrimRight(kernelURL, "/"))
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		return nil, errors.New("invalid local kernel URL")
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(kernelURL, "/")+wireURI, body)
	if err != nil {
		return nil, err
	}
	if httpReq.URL == nil || httpReq.URL.Scheme != baseURL.Scheme || httpReq.URL.Host != baseURL.Host || httpReq.URL.User != nil {
		return nil, errors.New("request URI escaped local kernel authority")
	}
	return httpReq, nil
}

func ShouldForwardCrossNodeHeader(kl string) bool {
	switch kl {
	case "origin", "referer", "host", "content-length", "transfer-encoding", "connection", "keep-alive", "te", "trailer", "upgrade":
		return false
	}
	if strings.HasPrefix(kl, "sec-") {
		return false
	}
	if strings.HasPrefix(kl, "x-vantaloom-") {
		switch kl {
		case "x-vantaloom-origin-plugin", "x-vantaloom-hop-count", "x-vantaloom-harness-stage2",
			"x-vantaloom-capability", "x-vantaloom-qos-tier", "x-vantaloom-command-id":
			return true
		default:
			return false
		}
	}
	return true
}

func SanitizeOutboundPeerHeaders(in http.Header) map[string][]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]string, len(in))
	for k, vals := range in {
		if !ShouldForwardCrossNodeHeader(strings.ToLower(k)) {
			continue
		}
		cp := make([]string, len(vals))
		copy(cp, vals)
		out[k] = cp
	}
	return out
}

// InboundStream includes optional HalfClose/Abort hooks (implemented by both `*quic.Stream` and `*yamux.Stream` wrappers).
type StreamReadWriteCloser interface {
	io.ReadWriteCloser
	CancelReadSide()
}

type simpleStreamAdapter struct {
	io.ReadWriteCloser
}

func (s simpleStreamAdapter) CancelReadSide() {}

func WrapStream(rwc io.ReadWriteCloser) StreamReadWriteCloser {
	if s, ok := rwc.(StreamReadWriteCloser); ok {
		return s
	}
	return simpleStreamAdapter{ReadWriteCloser: rwc}
}

type InboundRPCConfig struct {
	RootCtx        context.Context
	StreamDone     <-chan struct{}
	LocalHTTP      *http.Client
	Pacer          *QosPacer
	KernelURL      string
	InternalToken  string
	CallerPluginID string
	PeerID         string
	AllowedScopes  []string
}

// ServeInboundRPC proxies a single framed RPC stream (`StreamKindRPC` byte already consumed) into the local Kernel.
func ServeInboundRPC(st StreamReadWriteCloser, cfg InboundRPCConfig) {
	streamCtx, cancel := context.WithCancel(cfg.RootCtx)
	defer cancel()
	if cfg.StreamDone != nil {
		go func() {
			select {
			case <-cfg.StreamDone:
				cancel()
			case <-streamCtx.Done():
			}
		}()
	}

	var qosByte [1]byte
	if _, err := io.ReadFull(st, qosByte[:]); err != nil {
		st.CancelReadSide()
		_ = st.Close()
		return
	}
	qos := commonv1.QosTier(qosByte[0])
	if cfg.Pacer != nil && IsUrgentQos(qos) {
		cfg.Pacer.BeginUrgent()
		defer cfg.Pacer.EndUrgent()
	}

	var wireReq RPCWireRequest
	if err := ReadLenJSON(st, &wireReq); err != nil {
		st.CancelReadSide()
		_ = st.Close()
		return
	}
	if cfg.KernelURL == "" {
		_ = WriteLenJSON(st, RPCWireResponse{Status: http.StatusServiceUnavailable, Error: "local kernel URL unset"})
		st.CancelReadSide()
		_ = st.Close()
		return
	}

	var reqBody io.Reader
	if wireReq.ContentLength != 0 {
		reqBody = io.NopCloser(struct{ io.Reader }{st})
	}
	httpReq, err := BuildSafeLocalKernelRequest(streamCtx, wireReq.Method, cfg.KernelURL, wireReq.URI, reqBody)
	if err != nil {
		_ = WriteLenJSON(st, RPCWireResponse{Status: http.StatusBadRequest, Error: err.Error()})
		st.CancelReadSide()
		_ = st.Close()
		return
	}
	httpReq.ContentLength = wireReq.ContentLength
	for k, vals := range wireReq.Headers {
		if !ShouldForwardCrossNodeHeader(strings.ToLower(k)) {
			continue
		}
		for _, v := range vals {
			httpReq.Header.Add(k, v)
		}
	}
	httpReq.Header.Set(node.HeaderTargetNode, node.LocalID)
	httpReq.Header.Set(node.HeaderOriginNode, cfg.PeerID)
	scopesCSV := "*"
	if len(cfg.AllowedScopes) > 0 {
		scopesCSV = strings.Join(cfg.AllowedScopes, ",")
	}
	httpReq.Header.Set(node.HeaderAllowedScopes, scopesCSV)
	httpReq.Header.Set(node.HeaderPeerAuth, node.PeerAuthLoomnetMTLS)
	if cfg.InternalToken != "" {
		httpReq.Header.Set(transport.InternalTokenHeader, cfg.InternalToken)
	}
	callerPlugin := strings.TrimSpace(cfg.CallerPluginID)
	if callerPlugin == "" {
		callerPlugin = "builtin.loomnet"
	}
	httpReq.Header.Set(transport.CallerPluginHeader, callerPlugin)

	resp, err := cfg.LocalHTTP.Do(httpReq)
	if err != nil {
		if streamCtx.Err() == nil {
			_ = WriteLenJSON(st, RPCWireResponse{Status: http.StatusBadGateway, Error: err.Error()})
		}
		st.CancelReadSide()
		_ = st.Close()
		return
	}
	defer resp.Body.Close()

	if err := WriteLenJSON(st, RPCWireResponse{
		Status:  resp.StatusCode,
		Headers: resp.Header,
	}); err != nil {
		st.CancelReadSide()
		_ = st.Close()
		return
	}

	var dst io.Writer = st
	if cfg.Pacer != nil {
		dst = cfg.Pacer.WrapWriter(st, qos)
	}
	buf := make([]byte, 32*1024)
	_, _ = io.CopyBuffer(dst, resp.Body, buf)
	st.CancelReadSide()
	_ = st.Close()
}

// RoundTripOverStream executes an HTTP/ConnectRPC request over an already-opened bidirectional stream `st`
// (works identically over a 1-hop `*quic.Stream` or an N-hop end-to-end TLS 1.3 `*yamux.Stream`).
func RoundTripOverStream(ctx context.Context, st StreamReadWriteCloser, pacer *QosPacer, qos commonv1.QosTier, req *http.Request) (*http.Response, error) {
	urgent := IsUrgentQos(qos)
	if pacer != nil && urgent {
		pacer.BeginUrgent()
	}
	releaseUrgent := sync.OnceFunc(func() {
		if pacer != nil && urgent {
			pacer.EndUrgent()
		}
	})

	if _, err := st.Write([]byte{StreamKindRPC, byte(qos)}); err != nil {
		releaseUrgent()
		st.CancelReadSide()
		_ = st.Close()
		return nil, err
	}
	if err := WriteLenJSON(st, RPCWireRequest{
		Method:        req.Method,
		URI:           req.URL.RequestURI(),
		ContentLength: req.ContentLength,
		Headers:       SanitizeOutboundPeerHeaders(req.Header),
	}); err != nil {
		releaseUrgent()
		st.CancelReadSide()
		_ = st.Close()
		return nil, err
	}

	wrapOut := func(w io.Writer) io.Writer {
		if pacer == nil {
			return w
		}
		return pacer.WrapWriter(w, qos)
	}

	if req.Body == nil || req.Body == http.NoBody || req.ContentLength == 0 {
		_ = st.Close()
	} else if req.ContentLength > 0 && req.ContentLength <= 256*1024 {
		_, copyErr := io.Copy(wrapOut(st), req.Body)
		_ = st.Close()
		if copyErr != nil {
			releaseUrgent()
			st.CancelReadSide()
			return nil, copyErr
		}
	} else {
		go func() {
			buf := make([]byte, 32*1024)
			_, _ = io.CopyBuffer(wrapOut(st), req.Body, buf)
			_ = st.Close()
		}()
	}

	var wireResp RPCWireResponse
	if err := ReadLenJSON(st, &wireResp); err != nil {
		releaseUrgent()
		st.CancelReadSide()
		return nil, err
	}
	if wireResp.Error != "" && wireResp.Status >= 500 {
		releaseUrgent()
		st.CancelReadSide()
		return nil, fmt.Errorf("loomwire remote %d: %s", wireResp.Status, wireResp.Error)
	}

	hdr := make(http.Header, len(wireResp.Headers))
	for k, vals := range wireResp.Headers {
		cp := make([]string, len(vals))
		copy(cp, vals)
		hdr[k] = cp
	}

	bodyDone := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			st.CancelReadSide()
			_ = st.Close()
		case <-bodyDone:
		}
	}()

	return &http.Response{
		StatusCode:    wireResp.Status,
		Status:        fmt.Sprintf("%d %s", wireResp.Status, http.StatusText(wireResp.Status)),
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        hdr,
		Body:          &streamBodyReader{st: st, done: bodyDone, onClose: releaseUrgent},
		ContentLength: -1,
		Request:       req,
	}, nil
}

type streamBodyReader struct {
	st        StreamReadWriteCloser
	done      chan struct{}
	onClose   func()
	closeOnce sync.Once
}

func (r *streamBodyReader) Read(p []byte) (int, error) {
	n, err := r.st.Read(p)
	if errors.Is(err, io.EOF) {
		r.closeDone()
	}
	return n, err
}

func (r *streamBodyReader) closeDone() {
	r.closeOnce.Do(func() {
		close(r.done)
		if r.onClose != nil {
			r.onClose()
		}
	})
}

func (r *streamBodyReader) Close() error {
	r.closeDone()
	r.st.CancelReadSide()
	return r.st.Close()
}
