package llmwire

import (
	"io"
	"net/http"
	"strings"
	"testing"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

// L76 §4 #36 / #39: failures are classified by what the upstream said, a 200 with an error body by its type / code.
func TestClassifyUpstreamFailure(t *testing.T) {
	cases := []struct {
		name string
		f    UpstreamFailure
		want FailureClass
	}{
		{"2capi in-body api_error", UpstreamFailure{HTTPStatus: 200, InBody: true, Code: "api_error", Message: "The upstream request failed"}, FailureServer},
		{"in-body invalid request", UpstreamFailure{HTTPStatus: 200, InBody: true, Code: "invalid_request_error", Message: "messages: field required"}, FailureInvalidRequest},
		{"openai context overflow", UpstreamFailure{HTTPStatus: 400, Code: "context_length_exceeded", Message: "This model's maximum context length is 8192 tokens"}, FailureContextOverflow},
		{"anthropic context overflow", UpstreamFailure{HTTPStatus: 400, Code: "invalid_request_error", Message: "prompt is too long: 210000 tokens > 200000 maximum"}, FailureContextOverflow},
		{"relay context overflow", UpstreamFailure{HTTPStatus: 200, InBody: true, Code: "upstream_error", Message: "Input tokens exceed the configured limit of 131072 tokens"}, FailureContextOverflow},
		{"rate limit 429", UpstreamFailure{HTTPStatus: 429, Message: "slow down"}, FailureRateLimit},
		{"in-body rate limit", UpstreamFailure{HTTPStatus: 200, InBody: true, Code: "rate_limit_exceeded"}, FailureRateLimit},
		{"quota", UpstreamFailure{HTTPStatus: 429, Code: "insufficient_quota", Message: "You exceeded your current quota"}, FailureQuota},
		{"anthropic overloaded", UpstreamFailure{HTTPStatus: 529, Code: "overloaded_error"}, FailureOverloaded},
		{"auth", UpstreamFailure{HTTPStatus: 401, Code: "invalid_api_key"}, FailureAuth},
		{"model not found", UpstreamFailure{HTTPStatus: 404, Code: "model_not_found"}, FailureNotFound},
		{"server 500", UpstreamFailure{HTTPStatus: 500, Message: "oops"}, FailureServer},
		{"transport", UpstreamFailure{Code: "transport_error", Message: "connection reset"}, FailureServer},
	}
	for _, tc := range cases {
		if got := ClassifyUpstreamFailure(tc.f); got != tc.want {
			t.Errorf("%s: class = %s, want %s", tc.name, got, tc.want)
		}
	}
}

// An in-body error is not stamped 502: the class decides status and retryability, and the message says where it came from.
func TestInBodyUpstreamErrorIsReadable(t *testing.T) {
	e := InBodyUpstreamError("api_error", "", "The upstream request failed", false)
	if e.GetHttpStatus() != 502 || !e.GetRetryable() || !e.GetInBody() {
		t.Fatalf("api_error in body: %+v", e)
	}
	if !strings.HasPrefix(e.GetMessage(), InBodyFailurePrefix) || !strings.Contains(e.GetMessage(), "(api_error): The upstream request failed") {
		t.Fatalf("message = %q", e.GetMessage())
	}
	bad := InBodyUpstreamError("invalid_request_error", "", "tools[3]: unknown field", false)
	if bad.GetHttpStatus() != 400 || bad.GetRetryable() {
		t.Fatalf("invalid request in body must be a non-retryable 400: %+v", bad)
	}
	started := InBodyUpstreamError("server_error", "", "boom", true)
	if started.GetRetryable() {
		t.Fatalf("nothing is retryable once output started: %+v", started)
	}
}

func TestHTTPErrorUpstreamErrorReadsTheBody(t *testing.T) {
	e := HTTPErrorUpstreamError(400, `{"error":{"message":"This model's maximum context length is 8192 tokens","type":"invalid_request_error","code":"context_length_exceeded"}}`, 0)
	if e.GetHttpStatus() != 400 || e.GetCode() != "invalid_request_error" || !strings.Contains(e.GetMessage(), "maximum context length") {
		t.Fatalf("%+v", e)
	}
	if ClassifyUpstreamFailure(FailureFromDialectError(e, false)) != FailureContextOverflow {
		t.Fatalf("context overflow lost through the dialect error: %+v", e)
	}
	a := HTTPErrorUpstreamError(529, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`, 0)
	if a.GetHttpStatus() != 503 || !a.GetRetryable() || a.GetCode() != "overloaded_error" {
		t.Fatalf("%+v", a)
	}
}

// L79: the dialect error keeps what the upstream itself said — its real status, error.type / error.code and words — so
// the gateway's retry rules match those, while the class (and the agent's status) stays as before.
func TestDialectErrorKeepsTheUpstreamsOwnWords(t *testing.T) {
	e := HTTPErrorUpstreamError(422, `{"error":{"type":"invalid_request_error","code":"bad_param","message":"Unprocessable entity"}}`, 0)
	if e.GetHttpStatus() != 400 || e.GetUpstreamHttpStatus() != 422 || e.GetErrorType() != "invalid_request_error" ||
		e.GetErrorCode() != "bad_param" || e.GetUpstreamMessage() != "Unprocessable entity" {
		t.Fatalf("HTTP error: %+v", e)
	}
	f := FailureFromDialectError(e, false)
	if f.HTTPStatus != 422 || ClassifyUpstreamFailure(f) != FailureInvalidRequest || f.StatusFor() != 400 {
		t.Fatalf("read back: %+v", f)
	}
	if got := strings.Join(f.CodeTokens(), ","); got != "invalid_request_error,bad_param" {
		t.Fatalf("code tokens: %s", got)
	}

	b := InBodyUpstreamError("api_error", "upstream_timeout", "The upstream request failed", false)
	if b.GetUpstreamHttpStatus() != 200 || b.GetErrorType() != "api_error" || b.GetErrorCode() != "upstream_timeout" ||
		b.GetUpstreamMessage() != "The upstream request failed" {
		t.Fatalf("in-body: %+v", b)
	}
	fb := FailureFromDialectError(b, false)
	if fb.HTTPStatus != 200 || !fb.InBody || ClassifyUpstreamFailure(fb) != FailureServer || fb.StatusFor() != 502 {
		t.Fatalf("in-body read back: %+v", fb)
	}

	s := StatusUpstreamError(502, "empty_response", "upstream returned an empty body", false)
	if fs := FailureFromDialectError(s, false); fs.HTTPStatus != 502 || strings.Join(fs.CodeTokens(), ",") != "empty_response" {
		t.Fatalf("status error: %+v", fs)
	}

	// A dialect error built by hand (no upstream status) reads as before: its own status, or 200 when in the body.
	legacy := FailureFromDialectError(&mgv1.DialectUpstreamError{HttpStatus: 502, Code: "stream_interrupted", Message: "cut"}, true)
	if legacy.HTTPStatus != 502 || !legacy.StreamStarted || ClassifyUpstreamFailure(legacy) != FailureServer {
		t.Fatalf("hand-built: %+v", legacy)
	}
	// Classes survive the round trip for each failure kind the dialects report.
	for _, tc := range []struct {
		e    *mgv1.DialectUpstreamError
		want FailureClass
	}{
		{HTTPErrorUpstreamError(400, `{"error":{"type":"invalid_request_error","code":"context_length_exceeded","message":"too long"}}`, 0), FailureContextOverflow},
		{HTTPErrorUpstreamError(429, `{"error":{"type":"insufficient_quota","message":"You exceeded your current quota"}}`, 0), FailureQuota},
		{HTTPErrorUpstreamError(529, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`, 0), FailureOverloaded},
		{HTTPErrorUpstreamError(401, `{"error":{"type":"authentication_error","message":"bad key"}}`, 0), FailureAuth},
		{InBodyUpstreamError("", "rate_limit_exceeded", "slow down", false), FailureRateLimit},
		{InBodyUpstreamError("authentication_error", "", "bad key", false), FailureAuth},
	} {
		if got := ClassifyUpstreamFailure(FailureFromDialectError(tc.e, false)); got != tc.want {
			t.Errorf("%s: class %s, want %s", tc.e.GetMessage(), got, tc.want)
		}
	}
}

func sniffBody(t *testing.T, contentType, body string) (BodyFormat, string, string) {
	t.Helper()
	resp := &http.Response{Header: http.Header{"Content-Type": []string{contentType}}, Body: io.NopCloser(strings.NewReader(body))}
	br, format, preview, err := SniffResponseBody(resp)
	if err != nil {
		t.Fatal(err)
	}
	rest, _ := io.ReadAll(br)
	return format, preview, string(rest)
}

// L76 §4 #48: what the body holds decides how it is read, not Content-Type.
func TestSniffResponseBody(t *testing.T) {
	if f, _, rest := sniffBody(t, "application/json", "event: response.created\ndata: {}\n\n"); f != BodySSE || !strings.HasPrefix(rest, "event:") {
		t.Fatalf("SSE labelled JSON: %v %q", f, rest)
	}
	if f, _, rest := sniffBody(t, "text/event-stream", "\n  {\"id\":\"resp_1\"}"); f != BodyJSON || !strings.HasPrefix(rest, "{") {
		t.Fatalf("JSON labelled SSE: %v %q", f, rest)
	}
	if f, _, _ := sniffBody(t, "text/event-stream", ": keep-alive\n\ndata: {}\n\n"); f != BodySSE {
		t.Fatalf("SSE starting with a comment: %v", f)
	}
	if f, preview, _ := sniffBody(t, "application/json", "<html>502 Bad Gateway</html>"); f != BodyUnknown || !strings.Contains(preview, "502 Bad Gateway") {
		t.Fatalf("HTML: %v %q", f, preview)
	}
	if f, _, _ := sniffBody(t, "application/json", "  \n"); f != BodyEmpty {
		t.Fatalf("blank: %v", f)
	}
}
