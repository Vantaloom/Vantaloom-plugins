package loomwire

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"

	commonv1 "vantaloom.dev/proto/gen/vantaloom/common/v1"
	"vantaloom.dev/sdk/go/node"
	"vantaloom.dev/sdk/go/transport"
)

const (
	InternalTransportRoundTripPath = "/internal/loomnet-transport/v1/roundtrip"
	InternalTransportStreamPath    = "/internal/loomnet-transport/v1/stream"

	HeaderTransportPeerID   = "X-Vantaloom-Transport-Peer"
	HeaderTransportPeerSPKI = "X-Vantaloom-Transport-Spki"
	HeaderTransportKind     = "X-Vantaloom-Transport-Stream-Kind"
	HeaderTransportMethod   = "X-Vantaloom-Transport-Method"
	HeaderTransportURI      = "X-Vantaloom-Transport-Uri"
	HeaderTransportQos      = "X-Vantaloom-Transport-Qos"
	HeaderTransportOrigLen  = "X-Vantaloom-Transport-Content-Length"
	HeaderTransportOrigCap  = "X-Vantaloom-Transport-Orig-Capability"
)

// FullDuplexHTTPStream wraps a bidirectional HTTP/2 (`h2c`) request/response stream into an `io.ReadWriteCloser`.
func OpenInternalTransportStream(
	ctx context.Context,
	capHTTP *http.Client,
	baseKernelURL string,
	peerID, expectedSPKI string,
	streamKind byte,
) (io.ReadWriteCloser, error) {
	pr, pw := io.Pipe()
	streamCtx, cancel := context.WithCancel(ctx)

	targetURL := strings.TrimRight(baseKernelURL, "/") + InternalTransportStreamPath
	req, err := http.NewRequestWithContext(streamCtx, http.MethodPost, targetURL, pr)
	if err != nil {
		cancel()
		_ = pr.Close()
		_ = pw.Close()
		return nil, err
	}
	req.Header.Set("Content-Type", "application/vnd.vantaloom.rawstream")
	req.Header.Set(node.HeaderTargetNode, node.LocalID)
	req.Header.Set(HeaderTransportPeerID, peerID)
	if expectedSPKI != "" {
		req.Header.Set(HeaderTransportPeerSPKI, expectedSPKI)
	}
	req.Header.Set(HeaderTransportKind, strconv.Itoa(int(streamKind)))
	req.ContentLength = -1

	resp, err := capHTTP.Do(req)
	if err != nil {
		cancel()
		_ = pr.Close()
		_ = pw.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		cancel()
		_ = pr.Close()
		_ = pw.Close()
		return nil, fmt.Errorf("transport stream rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return &h2cClientDuplexStream{
		r:      resp.Body,
		w:      pw,
		cancel: cancel,
	}, nil
}

type h2cClientDuplexStream struct {
	r         io.ReadCloser
	w         *io.PipeWriter
	cancel    context.CancelFunc
	closeOnce sync.Once
}

func (s *h2cClientDuplexStream) Read(p []byte) (int, error) {
	return s.r.Read(p)
}

func (s *h2cClientDuplexStream) Write(p []byte) (int, error) {
	return s.w.Write(p)
}

func (s *h2cClientDuplexStream) Close() error {
	var err error
	s.closeOnce.Do(func() {
		_ = s.w.Close()
		err = s.r.Close()
		s.cancel()
	})
	return err
}

// ForwardRoundTripViaTransportPlugin dispatches an outbound peer HTTP request through a local `loomnet.transport.<kind>` plugin.
func ForwardRoundTripViaTransportPlugin(
	ctx context.Context,
	capHTTP *http.Client,
	baseKernelURL string,
	peerID string,
	qos commonv1.QosTier,
	origReq *http.Request,
) (*http.Response, error) {
	targetURL := strings.TrimRight(baseKernelURL, "/") + InternalTransportRoundTripPath
	outReq, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, origReq.Body)
	if err != nil {
		return nil, err
	}
	outReq.ContentLength = origReq.ContentLength
	for k, vals := range SanitizeOutboundPeerHeaders(origReq.Header) {
		for _, v := range vals {
			outReq.Header.Add(k, v)
		}
	}
	outReq.Header.Set(node.HeaderTargetNode, node.LocalID)
	outReq.Header.Set(HeaderTransportPeerID, peerID)
	outReq.Header.Set(HeaderTransportMethod, origReq.Method)
	outReq.Header.Set(HeaderTransportURI, origReq.URL.RequestURI())
	outReq.Header.Set(HeaderTransportQos, strconv.Itoa(int(qos)))
	outReq.Header.Set(HeaderTransportOrigLen, strconv.FormatInt(origReq.ContentLength, 10))
	if origCap := strings.TrimSpace(origReq.Header.Get(transport.CapabilityHeader)); origCap != "" {
		outReq.Header.Set(HeaderTransportOrigCap, origCap)
	}
	return capHTTP.Do(outReq)
}

// ServeInternalTransportRoundTrip reconstructs a forwarded peer request inside a `loomnet.transport.*` plugin
// and streams back the remote HTTP/ConnectRPC response without buffering.
func ServeInternalTransportRoundTrip(
	w http.ResponseWriter,
	r *http.Request,
	roundTrip func(ctx context.Context, peerID string, qos commonv1.QosTier, req *http.Request) (*http.Response, error),
) {
	peerID := strings.TrimSpace(r.Header.Get(HeaderTransportPeerID))
	method := strings.TrimSpace(r.Header.Get(HeaderTransportMethod))
	uri := strings.TrimSpace(r.Header.Get(HeaderTransportURI))
	if peerID == "" || method == "" || !strings.HasPrefix(uri, "/") {
		http.Error(w, "invalid transport roundtrip headers", http.StatusBadRequest)
		return
	}
	qosInt, _ := strconv.Atoi(strings.TrimSpace(r.Header.Get(HeaderTransportQos)))
	origLen, _ := strconv.ParseInt(strings.TrimSpace(r.Header.Get(HeaderTransportOrigLen)), 10, 64)

	peerReq, err := http.NewRequestWithContext(r.Context(), method, "http://peer"+uri, r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	peerReq.ContentLength = origLen
	for k, vals := range SanitizeOutboundPeerHeaders(r.Header) {
		if strings.EqualFold(k, transport.CapabilityHeader) {
			continue
		}
		for _, v := range vals {
			peerReq.Header.Add(k, v)
		}
	}
	if origCap := strings.TrimSpace(r.Header.Get(HeaderTransportOrigCap)); origCap != "" {
		peerReq.Header.Set(transport.CapabilityHeader, origCap)
	}

	resp, err := roundTrip(r.Context(), peerID, commonv1.QosTier(qosInt), peerReq)
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = fmt.Fprintf(w, `{"code":"unavailable","message":%q}`, err.Error())
		return
	}
	_ = transport.CopyResponseStreaming(w, resp, false)
}

// ServeInternalTransportStream bridges an incoming `InternalTransportStreamPath` HTTP/2 stream onto an opened peer stream.
func ServeInternalTransportStream(
	w http.ResponseWriter,
	r *http.Request,
	openPeerStream func(ctx context.Context, peerID, expectedSPKI string, streamKind byte) (StreamReadWriteCloser, error),
) {
	peerID := strings.TrimSpace(r.Header.Get(HeaderTransportPeerID))
	expectedSPKI := strings.TrimSpace(r.Header.Get(HeaderTransportPeerSPKI))
	kindInt, err := strconv.Atoi(strings.TrimSpace(r.Header.Get(HeaderTransportKind)))
	if err != nil || peerID == "" || kindInt <= 0 || kindInt > 255 {
		http.Error(w, "invalid transport stream headers", http.StatusBadRequest)
		return
	}
	rc := http.NewResponseController(w)
	_ = rc.EnableFullDuplex()

	peerSt, err := openPeerStream(r.Context(), peerID, expectedSPKI, byte(kindInt))
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = fmt.Fprintf(w, `{"code":"unavailable","message":%q}`, err.Error())
		return
	}
	defer func() {
		peerSt.CancelReadSide()
		_ = peerSt.Close()
	}()

	w.Header().Set("Content-Type", "application/vnd.vantaloom.rawstream")
	w.WriteHeader(http.StatusOK)
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}

	go func() {
		buf := make([]byte, 32*1024)
		_, _ = io.CopyBuffer(peerSt, r.Body, buf)
		_ = peerSt.Close()
	}()

	flusher, _ := w.(http.Flusher)
	buf := make([]byte, 32*1024)
	for {
		n, rErr := peerSt.Read(buf)
		if n > 0 {
			if _, wErr := w.Write(buf[:n]); wErr != nil {
				break
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if rErr != nil {
			if !errors.Is(rErr, io.EOF) {
				peerSt.CancelReadSide()
			}
			break
		}
	}
}
