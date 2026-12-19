// Package llmwire provides zero-allocation, mechanical-sympathy streaming and protocol-healing
// primitives shared by standalone LLM dialect plugins (`llm-openai`, `llm-anthropic`, `llm-systemone`,
// and third-party `.vtlx` codecs):
//   - Pooled HTTP/2 + TLS 1.3 upstream `http.Client` with zero stream-killing global timeout
//     and instant `context.Context` socket cancellation
//   - Arbitrary-length streaming SSE frame reader (`ReadSSEStream`) immune to `bufio.Scanner`'s 64KiB ceiling
//   - Zstandard (`zstd`) + `gzip` request/response compression helpers (used by TypeSafe SystemOne & high-context payloads)
//   - Streaming `<think>` / `<thinking>` tag parser, tool-call argument repair & lone UTF-16 surrogate sanitizer,
//     copy-on-write canonical transcript sanitizer, and runtime per-(route, model) self-healing learner
package llmwire

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
	"vantaloom.dev/sdk/go/fsutil"
)

const (
	// DefaultMaxSSEEventBytes caps a single SSE event payload at 32 MiB (supports 1M-context tool args & HD images
	// while stopping 100MB+ broken upstream bombs immediately).
	DefaultMaxSSEEventBytes = 32 << 20
)

// ErrSSEEventTooLarge is returned when an upstream emits a single SSE frame exceeding maxEventBytes.
var ErrSSEEventTooLarge = errors.New("llmwire: upstream SSE event exceeded safety size limit")

var bufioReaderPool = sync.Pool{
	New: func() any {
		return bufio.NewReaderSize(bytes.NewReader(nil), 64*1024)
	},
}

var (
	zstdEncOnce sync.Once
	zstdEnc     *zstd.Encoder
	zstdDecOnce sync.Once
	zstdDec     *zstd.Decoder
)

// CompressZstd compresses `raw` using Zstandard (`Content-Encoding: zstd`).
func CompressZstd(raw []byte) ([]byte, error) {
	zstdEncOnce.Do(func() {
		zstdEnc, _ = zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedDefault))
	})
	if zstdEnc == nil {
		return nil, errors.New("llmwire: zstd encoder initialization failed")
	}
	return zstdEnc.EncodeAll(raw, make([]byte, 0, len(raw)/2+64)), nil
}

// DecompressZstd decompresses a `zstd`-encoded byte slice with a `maxBytes` bomb guard.
func DecompressZstd(compressed []byte, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = 64 << 20
	}
	zstdDecOnce.Do(func() {
		zstdDec, _ = zstd.NewReader(nil, zstd.WithDecoderMaxMemory(128<<20))
	})
	if zstdDec == nil {
		return nil, errors.New("llmwire: zstd decoder initialization failed")
	}
	// Fast zero-reader-alloc path when maxBytes fits within the shared decoder ceiling;
	// stream via bounded reader only if an unusually small cap needs streaming bomb cutoff.
	if maxBytes <= 64<<20 {
		out, err := zstdDec.DecodeAll(compressed, nil)
		if err == nil {
			if int64(len(out)) > maxBytes {
				return nil, errors.New("llmwire: decompressed zstd payload exceeded safety limit")
			}
			return out, nil
		}
	}
	r, err := zstd.NewReader(bytes.NewReader(compressed), zstd.WithDecoderMaxMemory(uint64(maxBytes+1)))
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out, err := io.ReadAll(io.LimitReader(r, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(out)) > maxBytes {
		return nil, errors.New("llmwire: decompressed zstd payload exceeded safety limit")
	}
	return out, nil
}

// ReadHTTPBodyBounded reads and transparently decompresses (`zstd` or `gzip`) an HTTP response body up to `maxBytes`.
func ReadHTTPBodyBounded(resp *http.Response, maxBytes int64) ([]byte, error) {
	if resp == nil || resp.Body == nil {
		return nil, nil
	}
	if maxBytes <= 0 {
		maxBytes = 64 << 20
	}
	enc := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	switch enc {
	case "zstd":
		raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		if err != nil {
			return nil, err
		}
		return DecompressZstd(raw, maxBytes)
	case "gzip":
		gr, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, err
		}
		defer gr.Close()
		out, err := io.ReadAll(io.LimitReader(gr, maxBytes+1))
		if err != nil {
			return nil, err
		}
		if int64(len(out)) > maxBytes {
			return nil, errors.New("llmwire: decompressed gzip payload exceeded safety limit")
		}
		return out, nil
	default:
		out, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
		if err != nil {
			return nil, err
		}
		if int64(len(out)) > maxBytes {
			return nil, errors.New("llmwire: HTTP response payload exceeded safety limit")
		}
		return out, nil
	}
}

// NewUpstreamHTTPClient builds an HTTP/2 + HTTP/1.1 pooled client tuned for low-TTFT LLM streaming.
func NewUpstreamHTTPClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          256,
		MaxIdleConnsPerHost:   64,
		IdleConnTimeout:       120 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		WriteBufferSize:       64 * 1024,
		ReadBufferSize:        64 * 1024,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
	return &http.Client{
		Transport: tr,
	}
}

// NormalizeLF converts `\r\n` and bare `\r` into `\n` in a single pass.
func NormalizeLF(s string) string {
	return fsutil.NormalizeLF(s)
}

// ReadSSEStream parses a standard W3C Server-Sent Events stream (`event:`, `data:`, blank-line delimiter)
// with zero line-length ceiling up to `maxEventBytes`.
// Returning a non-nil error from `onEvent` stops reading immediately.
func ReadSSEStream(r io.Reader, maxEventBytes int, onEvent func(eventType string, data []byte) error) error {
	if maxEventBytes <= 0 {
		maxEventBytes = DefaultMaxSSEEventBytes
	}

	br := bufioReaderPool.Get().(*bufio.Reader)
	br.Reset(r)
	defer func() {
		br.Reset(bytes.NewReader(nil))
		bufioReaderPool.Put(br)
	}()

	var eventType string
	var dataBuf bytes.Buffer
	hasData := false
	var lineAcc bytes.Buffer

	flushEvent := func() error {
		if !hasData {
			eventType = ""
			return nil
		}
		ev := eventType
		payload := dataBuf.Bytes()
		err := onEvent(ev, payload)
		eventType = ""
		dataBuf.Reset()
		hasData = false
		return err
	}

	for {
		frag, isPrefix, err := br.ReadLine()
		if len(frag) > 0 || isPrefix {
			if lineAcc.Len()+len(frag)+dataBuf.Len() > maxEventBytes {
				return ErrSSEEventTooLarge
			}
			lineAcc.Write(frag)
			if isPrefix {
				continue
			}
		}

		if err != nil && lineAcc.Len() == 0 {
			if errors.Is(err, io.EOF) {
				return flushEvent()
			}
			return err
		}

		line := lineAcc.Bytes()
		if len(line) == 0 {
			lineAcc.Reset()
			if fErr := flushEvent(); fErr != nil {
				return fErr
			}
		} else {
			if line[0] != ':' { // Ignore SSE comment heartbeat lines (`: keep-alive`)
				var field, val []byte
				if colon := bytes.IndexByte(line, ':'); colon >= 0 {
					field = line[:colon]
					val = line[colon+1:]
					if len(val) > 0 && val[0] == ' ' {
						val = val[1:]
					}
				} else {
					field = line
				}

				switch string(field) {
				case "event":
					eventType = string(val)
				case "data":
					if dataBuf.Len()+len(val)+1 > maxEventBytes {
						lineAcc.Reset()
						return ErrSSEEventTooLarge
					}
					if hasData {
						dataBuf.WriteByte('\n')
					}
					dataBuf.Write(val)
					hasData = true
				}
			}
			lineAcc.Reset()
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				return flushEvent()
			}
			return err
		}
	}
}

// ParseRetryAfterMs extracts retry delay milliseconds from `Retry-After` or `retry-after-ms` HTTP headers.
func ParseRetryAfterMs(h http.Header) uint32 {
	if h == nil {
		return 0
	}
	if msStr := strings.TrimSpace(h.Get("Retry-After-Ms")); msStr != "" {
		if v, err := strconv.ParseFloat(msStr, 64); err == nil && v > 0 {
			return clampRetryMs(v)
		}
	}
	raw := strings.TrimSpace(h.Get("Retry-After"))
	if raw == "" {
		return 0
	}
	if secs, err := strconv.ParseFloat(raw, 64); err == nil && secs >= 0 {
		return clampRetryMs(secs * 1000)
	}
	if t, err := http.ParseTime(raw); err == nil {
		delta := time.Until(t).Milliseconds()
		if delta > 0 {
			return clampRetryMs(float64(delta))
		}
	}
	return 0
}

func clampRetryMs(ms float64) uint32 {
	if ms <= 0 {
		return 0
	}
	if ms > 300_000 {
		return 300_000
	}
	return uint32(ms)
}

// IsRetryableHTTPStatus reports whether an upstream HTTP error status is eligible for automatic failover/backoff.
func IsRetryableHTTPStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, // 408
		http.StatusConflict,            // 409
		http.StatusTooManyRequests,     // 429
		http.StatusInternalServerError, // 500
		http.StatusBadGateway,          // 502
		http.StatusServiceUnavailable,  // 503
		http.StatusGatewayTimeout,      // 504
		529:                            // Anthropic Overloaded
		return true
	default:
		return status >= 500 && status <= 599
	}
}

// ReadBoundedErrorBody reads up to 64 KiB of an upstream error body safely.
func ReadBoundedErrorBody(r io.Reader) string {
	if r == nil {
		return ""
	}
	raw, _ := io.ReadAll(io.LimitReader(r, 64*1024))
	s := strings.TrimSpace(string(raw))
	if len(s) > 2048 {
		return fmt.Sprintf("%s...(truncated)", s[:2048])
	}
	return s
}
