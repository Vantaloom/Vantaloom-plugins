package llmwire

import (
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

var (
	versionSegmentRe = regexp.MustCompile(`(?i)^v[0-9][0-9a-z._-]*$`)
	proxyClientPool  sync.Map // map[string]*http.Client
)

// ValidateOutboundProxyURL parses an explicit outbound proxy URL, returning `(nil, nil)` when `raw` is empty
// or `"direct"`, and returning an explicit error (never falling back to direct or environment proxy!) when
// `raw` is non-empty and malformed.
func ValidateOutboundProxyURL(raw string) (*url.URL, error) {
	key := strings.TrimSpace(raw)
	if key == "" || strings.EqualFold(key, "direct") {
		return nil, nil
	}
	parsed, err := url.Parse(key)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("llmwire: invalid outbound proxy URL %q", key)
	}
	return parsed, nil
}

// IsLoopbackTargetURL reports whether `rawURL` targets a local loopback interface (`127.0.0.1`, `localhost`, `::1`),
// which must never be routed through an external outbound proxy.
func IsLoopbackTargetURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "localhost" {
		return true
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

// UpstreamHTTPClientForTarget selects a pooled HTTP client for `targetURL`:
//   - Loopback targets (`127.0.0.1`, `localhost`, `::1`) always connect directly.
//   - Empty `explicitProxyURL` or `"direct"` forces direct egress (`Proxy: nil`), never reading ambient host `HTTP_PROXY`/`HTTPS_PROXY`.
//   - Explicit `"env"` / `"environment"` opts into `http.ProxyFromEnvironment`.
//   - Any other non-empty `explicitProxyURL` routes through `explicitProxyURL` (failing closed if malformed).
func UpstreamHTTPClientForTarget(targetURL, explicitProxyURL string) *http.Client {
	if IsLoopbackTargetURL(targetURL) {
		return UpstreamHTTPClientForProxy("")
	}
	p := strings.TrimSpace(explicitProxyURL)
	if p == "" || strings.EqualFold(p, "direct") {
		return UpstreamHTTPClientForProxy("")
	}
	return UpstreamHTTPClientForProxy(p)
}

// UpstreamHTTPClientForProxy returns a pooled low-TTFT HTTP/2 + HTTP/1.1 client routed through `proxyURL`.
// When `proxyURL` is empty or `"direct"`, `Transport.Proxy` is explicitly `nil` (zero ambient environment proxy leak).
// When `proxyURL` is `"env"`, `http.ProxyFromEnvironment` is used.
// When `proxyURL` is non-empty and malformed, `Transport.Proxy` fails fast with an error instead of leaking direct.
func UpstreamHTTPClientForProxy(proxyURL string) *http.Client {
	key := strings.TrimSpace(proxyURL)
	if cached, ok := proxyClientPool.Load(key); ok {
		return cached.(*http.Client)
	}
	dialer := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	var proxyFn func(*http.Request) (*url.URL, error)
	switch {
	case key == "" || strings.EqualFold(key, "direct"):
		proxyFn = nil
	case strings.EqualFold(key, "env") || strings.EqualFold(key, "environment"):
		proxyFn = http.ProxyFromEnvironment
	default:
		parsed, err := ValidateOutboundProxyURL(key)
		if err != nil {
			proxyFn = func(*http.Request) (*url.URL, error) {
				return nil, err
			}
		} else {
			proxyFn = http.ProxyURL(parsed)
		}
	}
	tr := &http.Transport{
		Proxy:                 proxyFn,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          128,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       120 * time.Second,
		TLSHandshakeTimeout:   8 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		WriteBufferSize:       64 * 1024,
		ReadBufferSize:        64 * 1024,
		TLSClientConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}
	cli := &http.Client{Transport: tr}
	actual, _ := proxyClientPool.LoadOrStore(key, cli)
	return actual.(*http.Client)
}

func ensureScheme(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "ws://") ||
		strings.HasPrefix(lower, "wss://") {
		return s
	}
	hostPart := s
	if slash := strings.IndexByte(hostPart, '/'); slash >= 0 {
		hostPart = hostPart[:slash]
	}
	hostOnly := hostPart
	if h, _, err := net.SplitHostPort(hostPart); err == nil {
		hostOnly = h
	}
	hostLower := strings.ToLower(strings.Trim(hostOnly, "[]"))
	if hostLower == "localhost" || hostLower == "127.0.0.1" || hostLower == "::1" {
		return "http://" + s
	}
	return "https://" + s
}

type terminalSuffix struct {
	suffix string
	family string
	exact  bool
}

// Ordered longest-first so `/chat/completions` matches before `/completions`, etc.
var knownTerminalSuffixes = []terminalSuffix{
	{suffix: "/chat/completions", family: "chat", exact: false},
	{suffix: "/chat/completion", family: "chat", exact: true},
	{suffix: "/v1/messages", family: "messages", exact: false},
	{suffix: "/responses", family: "responses", exact: false},
	{suffix: "/response", family: "responses", exact: true},
	{suffix: "/messages", family: "messages", exact: false},
	{suffix: "/message", family: "messages", exact: true},
	{suffix: "/systemone", family: "systemone", exact: false},
	{suffix: "/completions", family: "completions", exact: true},
	{suffix: "/completion", family: "completions", exact: true},
}

func canonicalFamilyAndLeaf(dialectOrKind string) (family string, leaf string) {
	d := strings.ToLower(strings.TrimSpace(dialectOrKind))
	switch {
	case d == "models" || d == "list-models":
		return "models", "/models"
	case strings.Contains(d, "response"):
		return "responses", "/responses"
	case strings.Contains(d, "anthropic") || strings.Contains(d, "message"):
		return "messages", "/messages"
	case strings.Contains(d, "systemone"):
		return "systemone", "/systemone"
	default:
		return "chat", "/chat/completions"
	}
}

func hasVersionedTail(cleanPath string) bool {
	if cleanPath == "" || cleanPath == "/" {
		return false
	}
	lp := strings.ToLower(cleanPath)
	if strings.HasSuffix(lp, "/v1beta/openai") || strings.Contains(lp, "/openai/deployments/") {
		return true
	}
	trimmed := strings.Trim(cleanPath, "/")
	if trimmed == "" {
		return false
	}
	parts := strings.Split(trimmed, "/")
	last := parts[len(parts)-1]
	return versionSegmentRe.MatchString(last)
}

// NormalizeEndpointURL normalizes an arbitrary user-entered Base URL into a ready-to-call HTTP(S)/WS(S)
// target URL without mangling custom version paths (`/v3/response`, `/v3/chat/completion`, `/api/v3`,
// `/api/paas/v4`, Azure `?api-version=`, or trailing `#` exact-URL markers).
func NormalizeEndpointURL(rawBaseURL string, dialectOrKind string) (finalURL string, exact bool) {
	trimmed := strings.TrimSpace(rawBaseURL)
	if trimmed == "" {
		return "", false
	}

	// Rule 1: Trailing `#` forces 100% verbatim URL before `url.Parse` strips empty fragments.
	forceExact := false
	if strings.HasSuffix(trimmed, "#") {
		forceExact = true
		trimmed = strings.TrimSpace(strings.TrimSuffix(trimmed, "#"))
	}
	if trimmed == "" {
		return "", false
	}

	withScheme := ensureScheme(trimmed)
	u, err := url.Parse(withScheme)
	if err != nil || u.Host == "" {
		return trimmed, forceExact
	}
	u.Fragment = ""

	if forceExact && !strings.EqualFold(strings.TrimSpace(dialectOrKind), "models") {
		return u.String(), true
	}

	wantFamily, wantLeaf := canonicalFamilyAndLeaf(dialectOrKind)
	cleanPath := strings.TrimRight(u.Path, "/")
	lowerPath := strings.ToLower(cleanPath)

	// Special case: native Gemini `:generateContent` / `:streamGenerateContent`
	if strings.Contains(lowerPath, ":generatecontent") || strings.Contains(lowerPath, ":streamgeneratecontent") {
		if wantFamily != "models" {
			u.Path = cleanPath
			return u.String(), true
		}
	}

	if wantFamily == "models" {
		if strings.HasSuffix(lowerPath, "/models") {
			u.Path = cleanPath
			return u.String(), true
		}
		for _, ts := range knownTerminalSuffixes {
			if ts.suffix == "/v1/messages" {
				continue
			}
			if strings.HasSuffix(lowerPath, ts.suffix) {
				prefix := cleanPath[:len(cleanPath)-len(ts.suffix)]
				if hasVersionedTail(prefix) || prefix != "" {
					u.Path = prefix + "/models"
				} else {
					u.Path = "/v1/models"
				}
				return u.String(), false
			}
		}
		if hasVersionedTail(cleanPath) {
			u.Path = cleanPath + "/models"
		} else {
			u.Path = cleanPath + "/v1/models"
		}
		return u.String(), false
	}

	// Rule 2: Terminal endpoint paths — never append `/v1/...` on top of an already complete resource path!
	for _, ts := range knownTerminalSuffixes {
		if ts.suffix == "/v1/messages" {
			continue
		}
		if strings.HasSuffix(lowerPath, ts.suffix) {
			// Same protocol family or singular custom endpoint (`/v3/response`, `/v3/chat/completion`): preserve verbatim!
			if ts.family == wantFamily || ts.family == "completions" {
				u.Path = cleanPath
				return u.String(), true
			}
			// Different protocol family (e.g. per-model dialect override on a channel where user pasted `/v1/chat/completions`):
			// swap only the terminal resource leaf while preserving the version prefix (`/v1`, `/v3`, `/api/v3`, etc.).
			prefix := cleanPath[:len(cleanPath)-len(ts.suffix)]
			if hasVersionedTail(prefix) || prefix != "" {
				u.Path = prefix + wantLeaf
			} else {
				u.Path = "/v1" + wantLeaf
			}
			return u.String(), false
		}
	}

	// Rule 3: Versioned prefix (`/v1`, `/v2`, `/v3`, `/v4`, `/api/v3`, `/api/paas/v4`, `/v1beta/openai`, Azure `/deployments/<id>`)
	if hasVersionedTail(cleanPath) {
		u.Path = cleanPath + wantLeaf
		return u.String(), false
	}

	// Rule 4: Bare host or mount root (`https://api.openai.com`, `https://api.minimaxi.com/anthropic`, `http://127.0.0.1:8790/v3/llm-proxy`)
	u.Path = cleanPath + "/v1" + wantLeaf
	return u.String(), false
}

// CLIURLShape is what an agent CLI's own client does with the base URL it is given (declared by its adapter, B1).
type CLIURLShape int

const (
	// CLIURLAsGiven: the URL is used as given (a terminal leaf such as /chat/completions is still cut off).
	CLIURLAsGiven CLIURLShape = iota
	// CLIURLHostRoot: the CLI appends `/v1/...` itself (Claude Code's ANTHROPIC_BASE_URL, Antigravity's gateway.url),
	// so a trailing /v1 is cut off.
	CLIURLHostRoot
	// CLIURLVersioned: the CLI appends the leaf to a versioned base (Codex's base_url + /responses), so a base without
	// a version segment gets /v1.
	CLIURLVersioned
)

// NormalizeCLIBaseURL normalizes a user-provided relay Base URL for direct injection into an official CLI's own SDK
// client, by what that client does with it (shape).
func NormalizeCLIBaseURL(rawBaseURL string, shape CLIURLShape) string {
	trimmed := strings.TrimSpace(rawBaseURL)
	if trimmed == "" {
		return ""
	}
	if strings.HasSuffix(trimmed, "#") {
		return strings.TrimRight(ensureScheme(strings.TrimSuffix(trimmed, "#")), "/")
	}
	u, err := url.Parse(ensureScheme(trimmed))
	if err != nil || u.Host == "" {
		return strings.TrimRight(trimmed, "/")
	}
	u.Fragment = ""
	cleanPath := strings.TrimRight(u.Path, "/")
	lowerPath := strings.ToLower(cleanPath)

	// Strip any terminal leaf (`/chat/completions`, `/responses`, `/messages`, etc.) first
	for _, ts := range knownTerminalSuffixes {
		if ts.suffix == "/v1/messages" {
			continue
		}
		if strings.HasSuffix(lowerPath, ts.suffix) {
			cleanPath = cleanPath[:len(cleanPath)-len(ts.suffix)]
			lowerPath = strings.ToLower(cleanPath)
			break
		}
	}

	switch shape {
	case CLIURLHostRoot:
		if strings.HasSuffix(lowerPath, "/v1") {
			cleanPath = cleanPath[:len(cleanPath)-3]
		}
		u.Path = cleanPath
		return strings.TrimRight(u.String(), "/")
	case CLIURLVersioned:
		if !hasVersionedTail(cleanPath) {
			cleanPath = cleanPath + "/v1"
		}
		u.Path = cleanPath
		return strings.TrimRight(u.String(), "/")
	default:
		u.Path = cleanPath
		return strings.TrimRight(u.String(), "/")
	}
}
