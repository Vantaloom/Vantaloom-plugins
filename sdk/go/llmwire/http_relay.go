package llmwire

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/klauspost/compress/zstd"
)

const relayInputLimit = 32 << 20
const relayRejectionLimit = 64 << 10

var ErrRelayEncoding = errors.New("unsupported HTTP content encoding")

// NewRelayClient uses the endpoint's proxy without following redirects or
// negotiating/decompressing content on the caller's behalf.
func NewRelayClient(endpoint, proxy string) *http.Client {
	client := *UpstreamHTTPClientForTarget(endpoint, proxy)
	transport := client.Transport.(*http.Transport).Clone()
	transport.DisableCompression = true
	client.Transport = transport
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &client
}

// RelaySource retains application-layer metadata from an inbound request.
type RelaySource struct {
	header, trailer http.Header
	query           string
	forceQuery      bool
}

// CaptureRelaySource must be called after reading the body so trailers are available.
func CaptureRelaySource(r *http.Request) RelaySource {
	source := RelaySource{
		header:     relayHeaders(r.Header, r.Header),
		trailer:    relayHeaders(r.Trailer, r.Header),
		query:      r.URL.RawQuery,
		forceQuery: r.URL.ForceQuery,
	}
	for _, fields := range []http.Header{source.header, source.trailer} {
		for name := range fields {
			switch name {
			case "Authorization", "Cookie", "X-Api-Key", "Content-Length":
				fields.Del(name)
			default:
				if strings.HasPrefix(name, "X-Vantaloom-") {
					fields.Del(name)
				}
			}
		}
	}
	return source
}

// Derived gives a separately generated operation its own idempotency and trailers.
func (s RelaySource) Derived() RelaySource {
	s.header = s.header.Clone()
	s.header.Del("Idempotency-Key")
	s.header.Del("X-Idempotency-Key")
	s.trailer = nil
	return s
}

// Request forwards a representation as received, or encodes an edited JSON
// body with the original content coding. The caller applies its scoped auth.
func (s RelaySource) Request(ctx context.Context, method, target string, body []byte, edited bool) (*http.Request, error) {
	if edited {
		encoded, err := encodeRelayBody(body, relayEncoding(s.header))
		if err != nil {
			return nil, err
		}
		body = encoded
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if req.URL.RawQuery != "" && s.query != "" {
		req.URL.RawQuery += "&"
	}
	req.URL.RawQuery += s.query
	req.URL.ForceQuery = req.URL.ForceQuery || s.forceQuery
	if s.header != nil {
		req.Header = s.header.Clone()
	} else {
		req.Header.Set("Content-Type", "application/json")
	}
	if _, present := req.Header["User-Agent"]; !present {
		req.Header["User-Agent"] = nil
	}
	req.Trailer = s.trailer.Clone()
	if edited {
		removeRepresentationDigests(req.Header)
		removeRepresentationDigests(req.Trailer)
	}
	if len(req.Trailer) > 0 {
		if req.Body == http.NoBody {
			req.Body = io.NopCloser(bytes.NewReader(nil))
		}
		req.ContentLength = -1
	}
	// Do not replay a POST after a transport failure with an uncertain outcome.
	req.GetBody = nil
	return req, nil
}

func relayHeaders(fields, connection http.Header) http.Header {
	out := fields.Clone()
	for _, value := range connection.Values("Connection") {
		for option := range strings.SplitSeq(value, ",") {
			out.Del(strings.TrimSpace(option))
		}
	}
	for _, name := range []string{"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
		"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade", "Host"} {
		out.Del(name)
	}
	return out
}

func removeRepresentationDigests(fields http.Header) {
	for _, name := range []string{"Content-MD5", "Content-Digest", "Repr-Digest", "Digest"} {
		fields.Del(name)
	}
}

func relayEncoding(fields http.Header) string {
	return strings.ToLower(strings.TrimSpace(strings.Join(fields.Values("Content-Encoding"), ",")))
}

// ReadRelayBody returns the original bytes and a JSON-policy view. A caller
// that only needs opaque forwarding may continue after ErrRelayEncoding.
func ReadRelayBody(w http.ResponseWriter, req *http.Request) (wire, decoded []byte, err error) {
	wire, err = io.ReadAll(http.MaxBytesReader(w, req.Body, relayInputLimit))
	if err != nil {
		return nil, nil, err
	}
	encoding := relayEncoding(req.Header)
	if encoding == "" || encoding == "identity" {
		return wire, wire, nil
	}
	reader, err := openRelayBody(bytes.NewReader(wire), encoding)
	if err != nil {
		return wire, nil, err
	}
	defer reader.Close()
	decoded, err = io.ReadAll(io.LimitReader(reader, relayInputLimit+1))
	if len(decoded) > relayInputLimit {
		return wire, nil, &http.MaxBytesError{Limit: relayInputLimit}
	}
	return wire, decoded, err
}

func encodeRelayBody(body []byte, encoding string) ([]byte, error) {
	var out bytes.Buffer
	var writer io.WriteCloser
	switch encoding {
	case "", "identity":
		return body, nil
	case "zstd":
		return CompressZstd(body)
	case "gzip", "x-gzip":
		writer = gzip.NewWriter(&out)
	case "deflate":
		writer = zlib.NewWriter(&out)
	default:
		return nil, ErrRelayEncoding
	}
	_, err := writer.Write(body)
	err = errors.Join(err, writer.Close())
	return out.Bytes(), err
}

func openRelayBody(body io.Reader, encoding string) (io.ReadCloser, error) {
	switch encoding {
	case "", "identity":
		return io.NopCloser(body), nil
	case "gzip", "x-gzip":
		return gzip.NewReader(body)
	case "deflate":
		return zlib.NewReader(body)
	case "zstd":
		decoder, err := zstd.NewReader(body, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(64<<20))
		if err != nil {
			return nil, err
		}
		return decoder.IOReadCloser(), nil
	default:
		return nil, ErrRelayEncoding
	}
}

// OpenRelayResponseBody decodes an upstream response for protocol translation.
// Responses that go to the client unchanged must use RelayResponse instead.
func OpenRelayResponseBody(resp *http.Response) (io.ReadCloser, error) {
	return openRelayBody(resp.Body, relayEncoding(resp.Header))
}

type relayReadError struct {
	io.Reader
	err error
}

func (r *relayReadError) Read(p []byte) (n int, err error) {
	if r.err != nil {
		return 0, r.err
	}
	n, err = r.Reader.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		r.err = err
	}
	return n, err
}

type relayReplayBody struct {
	io.Reader
	io.Closer
}

// InspectRelayRejection exposes only a bounded, decoded copy to a policy.
// RelayResponse will still see the original bytes and any transport error.
func InspectRelayRejection(resp *http.Response) []byte {
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if resp.ContentLength > relayRejectionLimit || mediaType == "text/event-stream" {
		return nil
	}
	raw := &relayReadError{Reader: resp.Body}
	prefix, err := io.ReadAll(io.LimitReader(raw, relayRejectionLimit+1))
	resp.Body = relayReplayBody{Reader: io.MultiReader(bytes.NewReader(prefix), raw), Closer: resp.Body}
	if err != nil || len(prefix) > relayRejectionLimit {
		return nil
	}
	observed, err := openRelayBody(bytes.NewReader(prefix), relayEncoding(resp.Header))
	if err != nil {
		return nil
	}
	defer observed.Close()
	out, err := io.ReadAll(io.LimitReader(observed, relayRejectionLimit+1))
	if err != nil || len(out) > relayRejectionLimit {
		return nil
	}
	return out
}

// relayResponseHeaders copies end-to-end response fields. It returns a function
// that must be called after the body is read to finish relaying trailers.
func relayResponseHeaders(w http.ResponseWriter, resp *http.Response, edited bool) func() {
	fields := relayHeaders(resp.Header, resp.Header)
	switch resp.StatusCode {
	case 301, 302, 303, 307, 308:
		// Following Location would escape the relay's bound endpoint.
		fields.Del("Location")
	}
	if edited {
		for _, name := range []string{"Content-Type", "Content-Encoding", "Content-Range", "ETag", "Accept-Ranges"} {
			fields.Del(name)
		}
		removeRepresentationDigests(fields)
	}
	declared := relayHeaders(resp.Trailer, resp.Header)
	if edited {
		removeRepresentationDigests(declared)
	}
	// HTTP/2 can send trailers with or without a declaration or length.
	// On the local HTTP/1.1 hop, trailers require chunked framing.
	if edited || len(declared) > 0 || resp.ProtoMajor >= 2 && resp.StatusCode >= 200 &&
		resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotModified {
		fields.Del("Content-Length")
	}
	for name, values := range fields {
		w.Header()[name] = values
	}
	for name := range declared {
		w.Header().Add("Trailer", name)
	}
	return func() {
		trailers := relayHeaders(resp.Trailer, resp.Header)
		if edited {
			removeRepresentationDigests(trailers)
		}
		for name, values := range trailers {
			if _, known := declared[name]; !known {
				name = http.TrailerPrefix + name
			}
			w.Header()[name] = values
		}
	}
}

type relayStreamWriter struct {
	http.ResponseWriter
	err error
}

func (w *relayStreamWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	var n int
	n, w.err = w.ResponseWriter.Write(p)
	if w.err == nil {
		w.err = http.NewResponseController(w.ResponseWriter).Flush()
	}
	return n, w.err
}

// RelayResponse forwards the original status and body, including compressed
// streams. The optional SSE observer only reads a decoded copy.
func RelayResponse(w http.ResponseWriter, resp *http.Response, observe func([]byte)) {
	finish := relayResponseHeaders(w, resp, false)
	for _, name := range []string{"Content-Type", "Date"} {
		if _, present := w.Header()[name]; !present {
			w.Header()[name] = nil
		}
	}
	w.WriteHeader(resp.StatusCode)
	dst := &relayStreamWriter{ResponseWriter: w}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType == "text/event-stream" {
		if err := http.NewResponseController(w).Flush(); err != nil {
			panic(http.ErrAbortHandler)
		}
	}
	body := &relayReadError{Reader: resp.Body}
	if observe != nil {
		if decoded, err := openRelayBody(io.TeeReader(body, dst), relayEncoding(resp.Header)); err == nil {
			_ = ReadSSEStream(decoded, DefaultMaxSSEEventBytes, func(_ string, data []byte) error {
				observe(data)
				return nil
			})
			decoded.Close()
		}
	}
	if _, err := io.Copy(dst, body); err != nil || dst.err != nil {
		panic(http.ErrAbortHandler)
	}
	finish()
}

// TranslatedResponse preserves the success status and end-to-end metadata.
// A translator can still report a local protocol error before its first write.
func TranslatedResponse(w http.ResponseWriter, resp *http.Response) (http.ResponseWriter, func()) {
	finish := relayResponseHeaders(w, resp, true)
	return &translatedWriter{ResponseWriter: w, status: resp.StatusCode}, finish
}

type translatedWriter struct {
	http.ResponseWriter
	status int
}

func (w *translatedWriter) WriteHeader(status int) {
	if w.status != 0 {
		w.status = 0
		w.ResponseWriter.WriteHeader(status)
	}
}

func (w *translatedWriter) Write(p []byte) (int, error) {
	w.WriteHeader(w.status)
	return w.ResponseWriter.Write(p)
}

func (w *translatedWriter) Flush() {
	w.WriteHeader(w.status)
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// IsUnsupportedChatOption identifies rejections that an optional Chat mapping
// can address by retrying without the emitted compatibility fields.
func IsUnsupportedChatOption(reason string) bool {
	reason = strings.ToLower(reason)
	return strings.Contains(reason, "stream_options") || strings.Contains(reason, "reasoning_effort")
}
