package llmwire

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
)

// BodyFormat is what an upstream response body turned out to hold.
type BodyFormat int

const (
	BodyEmpty BodyFormat = iota
	BodyJSON
	BodySSE
	BodyUnknown
)

// sniffPreviewBytes is how much of an unreadable body goes into the error.
const sniffPreviewBytes = 200

// SniffResponseBody opens an upstream response body and says what it holds, judged from its first bytes — not from
// Content-Type, which relays get wrong both ways (SSE labelled application/json, JSON labelled text/event-stream).
// The returned reader starts at the first byte of the body (leading whitespace and a UTF-8 BOM skipped). For
// BodyUnknown the preview is the body's first bytes, for the error message. Only as many bytes as needed to decide are
// waited for, so a stream's first event is not held back.
func SniffResponseBody(resp *http.Response) (*bufio.Reader, BodyFormat, string, error) {
	var src io.Reader = resp.Body
	switch strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))) {
	case "zstd", "gzip":
		raw, err := ReadHTTPBodyBounded(resp, 32<<20)
		if err != nil {
			return nil, BodyUnknown, "", err
		}
		src = bytes.NewReader(raw)
	}
	return SniffBody(src)
}

// SniffBody classifies a decoded body without waiting for the whole stream.
func SniffBody(src io.Reader) (*bufio.Reader, BodyFormat, string, error) {
	br := bufio.NewReaderSize(src, 64*1024)
	for {
		b, err := br.Peek(1)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return br, BodyEmpty, "", nil
			}
			return br, BodyUnknown, "", err
		}
		switch b[0] {
		case ' ', '\t', '\r', '\n':
			_, _ = br.Discard(1)
			continue
		case 0xEF:
			if bom, _ := br.Peek(3); bytes.Equal(bom, []byte{0xEF, 0xBB, 0xBF}) {
				_, _ = br.Discard(3)
				continue
			}
		}
		break
	}
	first, _ := br.Peek(1)
	switch first[0] {
	case '{', '[':
		return br, BodyJSON, "", nil
	case ':':
		return br, BodySSE, "", nil
	}
	for _, field := range []string{"data:", "event:", "id:", "retry:"} {
		if field[0] != first[0] {
			continue
		}
		head, _ := br.Peek(len(field))
		if string(head) == field {
			return br, BodySSE, "", nil
		}
	}
	head, _ := io.ReadAll(io.LimitReader(br, sniffPreviewBytes))
	return br, BodyUnknown, strings.TrimSpace(string(head)), nil
}

// BodyPreview cuts a body down for an error message.
func BodyPreview(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	if len(s) > sniffPreviewBytes {
		return s[:sniffPreviewBytes] + "…"
	}
	return s
}
