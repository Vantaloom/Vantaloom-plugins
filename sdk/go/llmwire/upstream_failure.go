package llmwire

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	mgv1 "vantaloom.dev/proto/gen/vantaloom/plugins/model_gateway/v1"
)

// FailureClass is what kind of upstream failure happened. Every dialect plugin and the gateway classify the same way
// (ClassifyUpstreamFailure), so the status an agent sees, whether it may retry, whether the gateway may move to another
// target and whether the failure counts against the target's circuit all follow from one table.
type FailureClass string

const (
	// The request itself is wrong (`invalid_request_error`, 400 / 413 / 422): retrying or another target won't help.
	FailureInvalidRequest FailureClass = "invalid_request"
	// The prompt does not fit the model's context window: the agent should compact, not retry.
	FailureContextOverflow FailureClass = "context_overflow"
	// The key is wrong or lacks permission (401 / 403).
	FailureAuth FailureClass = "auth"
	// The upstream does not know the model (404 / `model_not_found`).
	FailureNotFound FailureClass = "not_found"
	// The account is out of credit (`insufficient_quota`).
	FailureQuota FailureClass = "quota"
	// Rate limited (429 / `rate_limit_*`): retry after a while.
	FailureRateLimit FailureClass = "rate_limit"
	// The upstream is overloaded (529 / 503 / `overloaded_error`): retry after a while.
	FailureOverloaded FailureClass = "overloaded"
	// The upstream failed (`api_error`, `server_error`, 5xx, an error body we cannot read, a broken stream): retryable.
	FailureServer FailureClass = "server"
)

// UpstreamFailure is one failed upstream answer, as much as is known about it. HTTPStatus is the status the upstream
// answered with (200 when the error came in the body of a successful response, 0 when there was no response).
type UpstreamFailure struct {
	HTTPStatus int
	// The upstream's `error.type` or `error.code` (or our own code such as `stream_truncated`); may hold both,
	// space-separated, for classification.
	Code    string
	Message string
	// The upstream answered HTTP 2xx and put the error in the body (JSON `error` object or SSE `error` frame).
	InBody bool
	// Output already reached the client: by default nothing is retried or moved to another target.
	StreamStarted bool
	// The error body's own `error.type` and `error.code`, separately (empty when the upstream gave none).
	ErrorType string
	ErrorCode string
	// The upstream's own words, without a readable prefix (empty when Message already is that).
	UpstreamMessage string
}

// CodeTokens are every code the failure carries — `error.type`, `error.code` and the dialect's or gateway's own code —
// for rules that match an error code word for word (L79).
func (f UpstreamFailure) CodeTokens() []string {
	var out []string
	seen := map[string]bool{}
	for _, s := range append([]string{f.ErrorType, f.ErrorCode}, strings.Fields(f.Code)...) {
		s = strings.TrimSpace(s)
		if s == "" || seen[strings.ToLower(s)] {
			continue
		}
		seen[strings.ToLower(s)] = true
		out = append(out, s)
	}
	return out
}

// FailureClassInfo is what a class means for the agent and for the gateway.
type FailureClassInfo struct {
	// HTTP status the agent gets.
	Status int
	// The agent (or the gateway, by its policy) may retry the same request.
	Retryable bool
	// Another target on the route may serve the request.
	Failover bool
	// The failure says something about the target's health (opens its circuit after repeated failures).
	CountsForBreaker bool
	// `error.code` for an OpenAI Responses / Chat client (`response.failed.error.code` too). Codex: context_length_exceeded
	// → compact, insufficient_quota → quota error, invalid_prompt → fatal, rate_limit_exceeded / server_is_overloaded →
	// back off and retry, anything else → retry.
	OpenAICode string
	// `error.type` for an OpenAI client.
	OpenAIType string
	// `error.type` for an Anthropic Messages client.
	AnthropicType string
}

// Info describes the class.
func (c FailureClass) Info() FailureClassInfo {
	switch c {
	case FailureInvalidRequest:
		return FailureClassInfo{Status: http.StatusBadRequest, OpenAICode: "invalid_prompt", OpenAIType: "invalid_request_error", AnthropicType: "invalid_request_error"}
	case FailureContextOverflow:
		return FailureClassInfo{Status: http.StatusBadRequest, OpenAICode: "context_length_exceeded", OpenAIType: "invalid_request_error", AnthropicType: "invalid_request_error"}
	case FailureAuth:
		return FailureClassInfo{Status: http.StatusUnauthorized, Failover: true, CountsForBreaker: true, OpenAICode: "invalid_api_key", OpenAIType: "authentication_error", AnthropicType: "authentication_error"}
	case FailureNotFound:
		return FailureClassInfo{Status: http.StatusNotFound, Failover: true, CountsForBreaker: true, OpenAICode: "model_not_found", OpenAIType: "invalid_request_error", AnthropicType: "not_found_error"}
	case FailureQuota:
		return FailureClassInfo{Status: http.StatusTooManyRequests, Failover: true, CountsForBreaker: true, OpenAICode: "insufficient_quota", OpenAIType: "insufficient_quota", AnthropicType: "rate_limit_error"}
	case FailureRateLimit:
		return FailureClassInfo{Status: http.StatusTooManyRequests, Retryable: true, Failover: true, CountsForBreaker: true, OpenAICode: "rate_limit_exceeded", OpenAIType: "rate_limit_error", AnthropicType: "rate_limit_error"}
	case FailureOverloaded:
		return FailureClassInfo{Status: http.StatusServiceUnavailable, Retryable: true, Failover: true, CountsForBreaker: true, OpenAICode: "server_is_overloaded", OpenAIType: "server_error", AnthropicType: "overloaded_error"}
	default:
		return FailureClassInfo{Status: http.StatusBadGateway, Retryable: true, Failover: true, CountsForBreaker: true, OpenAICode: "server_error", OpenAIType: "server_error", AnthropicType: "api_error"}
	}
}

// contextOverflowPhrases are how upstreams say the prompt is longer than the model's window (OpenAI, Anthropic,
// DeepSeek, Qwen, vLLM, OpenRouter, Gemini's OpenAI layer).
var contextOverflowPhrases = []string{
	"context_length_exceeded",
	"model_context_window_exceeded",
	"maximum context length",
	"prompt is too long",
	"context window",
	"exceeds the context",
	"exceed context limit",
	"reduce the length of the messages",
	"input is too long",
	"too long for the model",
	"input tokens exceed",
	"exceeds the maximum number of tokens",
}

// ClassifyUpstreamFailure puts a failure into its class, from the upstream's own words first (`error.type` /
// `error.code` / message) and its HTTP status second. A 200 with an error body is classified by what the body says,
// never by the 200.
func ClassifyUpstreamFailure(f UpstreamFailure) FailureClass {
	code := strings.ToLower(strings.TrimSpace(f.Code))
	msg := strings.ToLower(f.Message)
	status := f.HTTPStatus
	if f.InBody && status >= 200 && status < 300 {
		status = 0
	}
	has := func(s string, subs ...string) bool {
		for _, sub := range subs {
			if strings.Contains(s, sub) {
				return true
			}
		}
		return false
	}

	if status != http.StatusTooManyRequests && (has(code, "context_length", "context_window") || has(msg, contextOverflowPhrases...)) {
		return FailureContextOverflow
	}
	if has(code, "insufficient_quota", "quota_exceeded", "billing") || has(msg, "insufficient_quota", "exceeded your current quota") {
		return FailureQuota
	}
	if status == http.StatusTooManyRequests || has(code, "rate_limit", "too_many_requests", "ratelimit") {
		return FailureRateLimit
	}
	// Relays can accept the stream before reserving an account slot. Match
	// the specific codes, not "limit" in a generic failure or its message.
	for _, token := range f.CodeTokens() {
		switch strings.ToLower(token) {
		case "gateway_concurrency_limit", "gateway_queue_full":
			return FailureRateLimit
		}
	}
	if status == 529 || status == http.StatusServiceUnavailable || has(code, "overloaded") {
		return FailureOverloaded
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden ||
		has(code, "authentication", "permission", "invalid_api_key", "unauthorized", "forbidden") {
		return FailureAuth
	}
	if status == http.StatusNotFound || has(code, "model_not_found", "not_found") {
		return FailureNotFound
	}
	if status == http.StatusBadRequest || status == http.StatusRequestEntityTooLarge || status == http.StatusUnprocessableEntity ||
		has(code, "invalid_request", "invalid_prompt", "bad_request", "invalid_encrypted_content", "previous_response_not_found", "invalid_argument") {
		return FailureInvalidRequest
	}
	// A relay can report invalid_type alongside a generic upstream_error in a 200 body.
	// Match the structured token only, never a fragment of a server message.
	for _, token := range f.CodeTokens() {
		if strings.EqualFold(token, "invalid_type") {
			return FailureInvalidRequest
		}
	}
	return FailureServer
}

// statusFor keeps the upstream's own 401 / 403 for an auth failure.
func (f UpstreamFailure) statusFor(c FailureClass) int {
	if c == FailureAuth && (f.HTTPStatus == http.StatusUnauthorized || f.HTTPStatus == http.StatusForbidden) {
		return f.HTTPStatus
	}
	return c.Info().Status
}

// InBodyFailurePrefix starts the message of an error the upstream put in the body of an HTTP 200.
const InBodyFailurePrefix = "上游返回 HTTP 200，但正文是错误 / upstream returned HTTP 200 with an error body"

// DescribeInBodyFailure is the readable message for an error the upstream put in the body of a successful response.
func DescribeInBodyFailure(code, message string) string {
	code = strings.TrimSpace(code)
	message = strings.TrimSpace(message)
	if code == "" {
		code = "unknown"
	}
	if message == "" {
		message = "(no message)"
	}
	return fmt.Sprintf("%s (%s): %s", InBodyFailurePrefix, code, message)
}

// InBodyUpstreamError is the DialectUpstreamError for an error the upstream put in the body of an HTTP 2xx response
// (JSON `{"error":…}` or an SSE `error` frame). errType / errCode are the body's `error.type` and `error.code`; the
// status and retryability come from the class, not from the 200, and the message says it came in the body.
func InBodyUpstreamError(errType, errCode, message string, streamStarted bool) *mgv1.DialectUpstreamError {
	code := strings.TrimSpace(errType)
	if code == "" {
		code = strings.TrimSpace(errCode)
	}
	if code == "" {
		code = "upstream_error"
	}
	f := UpstreamFailure{HTTPStatus: http.StatusOK, Code: code + " " + strings.TrimSpace(errCode), Message: message, InBody: true, StreamStarted: streamStarted}
	class := ClassifyUpstreamFailure(f)
	return &mgv1.DialectUpstreamError{
		HttpStatus:         uint32(f.statusFor(class)),
		Code:               code,
		Message:            DescribeInBodyFailure(code, message),
		Retryable:          class.Info().Retryable && !streamStarted,
		InBody:             true,
		UpstreamHttpStatus: http.StatusOK,
		ErrorType:          strings.TrimSpace(errType),
		ErrorCode:          strings.TrimSpace(errCode),
		UpstreamMessage:    strings.TrimSpace(message),
	}
}

// StatusUpstreamError is the DialectUpstreamError for a failure reported with its own HTTP status (a non-2xx response,
// or a WebSocket error frame that carries a status).
func StatusUpstreamError(status int, code, message string, streamStarted bool) *mgv1.DialectUpstreamError {
	f := UpstreamFailure{HTTPStatus: status, Code: code, Message: message, StreamStarted: streamStarted}
	class := ClassifyUpstreamFailure(f)
	return &mgv1.DialectUpstreamError{
		HttpStatus:         uint32(f.statusFor(class)),
		Code:               defaultCode(code, status),
		Message:            message,
		Retryable:          class.Info().Retryable && !streamStarted,
		UpstreamHttpStatus: uint32(max(0, status)),
		UpstreamMessage:    strings.TrimSpace(message),
	}
}

// HTTPErrorUpstreamError is the DialectUpstreamError for a non-2xx upstream response: the body's `error.type` /
// `error.code` / `error.message` are read when it is JSON (OpenAI and Anthropic shapes), so the class and the message
// come from what the upstream said; otherwise the raw body is the message.
func HTTPErrorUpstreamError(status int, body string, retryAfterMs uint32) *mgv1.DialectUpstreamError {
	errType, errCode, msg := parseErrorBody(body)
	code := errType
	if code == "" {
		code = errCode
	}
	if msg == "" {
		msg = strings.TrimSpace(body)
	}
	f := UpstreamFailure{HTTPStatus: status, Code: strings.TrimSpace(code + " " + errCode), Message: msg}
	class := ClassifyUpstreamFailure(f)
	out := &mgv1.DialectUpstreamError{
		HttpStatus:         uint32(f.statusFor(class)),
		Code:               defaultCode(code, status),
		Message:            fmt.Sprintf("上游 HTTP %d / upstream HTTP %d: %s", status, status, msg),
		Retryable:          class.Info().Retryable,
		RetryAfterMs:       retryAfterMs,
		UpstreamHttpStatus: uint32(max(0, status)),
		ErrorType:          strings.TrimSpace(errType),
		ErrorCode:          strings.TrimSpace(errCode),
		UpstreamMessage:    msg,
	}
	return out
}

func defaultCode(code string, status int) string {
	if c := strings.TrimSpace(code); c != "" {
		return c
	}
	if status > 0 {
		return fmt.Sprintf("http_%d", status)
	}
	return "upstream_error"
}

// parseErrorBody reads `{"error":{"type","code","message"}}` (OpenAI), `{"type":"error","error":{…}}` (Anthropic) and
// `{"error":"text"}` / `{"message":"text"}` bodies.
func parseErrorBody(body string) (errType, errCode, message string) {
	trimmed := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmed, "{") {
		return "", "", ""
	}
	var env struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
		Code    any             `json:"code"`
	}
	if json.Unmarshal([]byte(trimmed), &env) != nil {
		return "", "", ""
	}
	var obj struct {
		Type    string `json:"type"`
		Code    any    `json:"code"`
		Message string `json:"message"`
	}
	if len(env.Error) > 0 && json.Unmarshal(env.Error, &obj) == nil {
		return obj.Type, anyCodeString(obj.Code), obj.Message
	}
	var text string
	if len(env.Error) > 0 && json.Unmarshal(env.Error, &text) == nil {
		return "", anyCodeString(env.Code), text
	}
	return "", anyCodeString(env.Code), env.Message
}

func anyCodeString(v any) string {
	switch c := v.(type) {
	case nil:
		return ""
	case string:
		return c
	case float64:
		return strconv.FormatFloat(c, 'f', -1, 64)
	default:
		return fmt.Sprint(c)
	}
}

// FailureFromDialectError reads a DialectUpstreamError back into an UpstreamFailure. HTTPStatus is the status the
// upstream really answered when the dialect said it (upstream_http_status), else the status the dialect gave; Code
// carries the dialect's code plus the body's `error.code` so the class comes out as the dialect classified it.
func FailureFromDialectError(e *mgv1.DialectUpstreamError, streamStarted bool) UpstreamFailure {
	if e == nil {
		return UpstreamFailure{StreamStarted: streamStarted}
	}
	status := int(e.GetUpstreamHttpStatus())
	if status == 0 {
		status = int(e.GetHttpStatus())
		if e.GetInBody() {
			status = http.StatusOK
		}
	}
	code := strings.TrimSpace(e.GetCode())
	if ec := strings.TrimSpace(e.GetErrorCode()); ec != "" && !strings.EqualFold(ec, code) {
		code = strings.TrimSpace(code + " " + ec)
	}
	return UpstreamFailure{
		HTTPStatus:      status,
		Code:            code,
		Message:         e.GetMessage(),
		InBody:          e.GetInBody(),
		StreamStarted:   streamStarted,
		ErrorType:       e.GetErrorType(),
		ErrorCode:       e.GetErrorCode(),
		UpstreamMessage: e.GetUpstreamMessage(),
	}
}

// StatusFor is the HTTP status an agent gets for this failure.
func (f UpstreamFailure) StatusFor() int {
	return f.statusFor(ClassifyUpstreamFailure(f))
}
