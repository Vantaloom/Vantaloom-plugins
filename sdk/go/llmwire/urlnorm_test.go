package llmwire

import (
	"net/http"
	"testing"
)

func TestNormalizeEndpointURLFoolproofCases(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		dialect   string
		wantURL   string
		wantExact bool
	}{
		{
			name:      "bare domain openai chat",
			raw:       "https://api.openai.com",
			dialect:   "openai-chat-v1",
			wantURL:   "https://api.openai.com/v1/chat/completions",
			wantExact: false,
		},
		{
			name:      "domain without scheme adds https",
			raw:       "api.deepseek.com",
			dialect:   "openai-chat-v1",
			wantURL:   "https://api.deepseek.com/v1/chat/completions",
			wantExact: false,
		},
		{
			name:      "localhost without scheme adds http",
			raw:       "127.0.0.1:8790/v3/llm-proxy",
			dialect:   "openai-responses",
			wantURL:   "http://127.0.0.1:8790/v3/llm-proxy/v1/responses",
			wantExact: false,
		},
		{
			name:      "already has /v1 trailing slash",
			raw:       "https://relay.example.com/v1/",
			dialect:   "openai-chat-v1",
			wantURL:   "https://relay.example.com/v1/chat/completions",
			wantExact: false,
		},
		{
			name:      "custom /v3/response singular preserved verbatim",
			raw:       "https://custom.example.com/v3/response",
			dialect:   "openai-responses",
			wantURL:   "https://custom.example.com/v3/response",
			wantExact: true,
		},
		{
			name:      "custom /v3/chat/completion singular preserved verbatim",
			raw:       "https://custom.example.com/v3/chat/completion",
			dialect:   "openai-chat-v1",
			wantURL:   "https://custom.example.com/v3/chat/completion",
			wantExact: true,
		},
		{
			name:      "volcengine ark /api/v3 appends leaf without extra /v1",
			raw:       "https://ark.cn-beijing.volces.com/api/v3",
			dialect:   "openai-responses",
			wantURL:   "https://ark.cn-beijing.volces.com/api/v3/responses",
			wantExact: false,
		},
		{
			name:      "zhipu /api/paas/v4 appends leaf without extra /v1",
			raw:       "https://open.bigmodel.cn/api/paas/v4/",
			dialect:   "openai-chat-v1",
			wantURL:   "https://open.bigmodel.cn/api/paas/v4/chat/completions",
			wantExact: false,
		},
		{
			name:      "gemini openai compat /v1beta/openai",
			raw:       "https://generativelanguage.googleapis.com/v1beta/openai",
			dialect:   "openai-chat-v1",
			wantURL:   "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions",
			wantExact: false,
		},
		{
			name:      "anthropic minimax mount /anthropic appends /v1/messages",
			raw:       "https://api.minimaxi.com/anthropic",
			dialect:   "anthropic-messages",
			wantURL:   "https://api.minimaxi.com/anthropic/v1/messages",
			wantExact: false,
		},
		{
			name:      "anthropic full /v1/messages preserved without doubling",
			raw:       "https://api.anthropic.com/v1/messages",
			dialect:   "anthropic-messages",
			wantURL:   "https://api.anthropic.com/v1/messages",
			wantExact: true,
		},
		{
			name:      "trailing hash forces exact URL without /v1",
			raw:       "https://gateway.internal.corp/llm-invoke#",
			dialect:   "openai-chat-v1",
			wantURL:   "https://gateway.internal.corp/llm-invoke",
			wantExact: true,
		},
		{
			name:      "azure deployment with query string preserved",
			raw:       "https://corp.openai.azure.com/openai/deployments/gpt-5?api-version=2025-04-01-preview",
			dialect:   "openai-chat-v1",
			wantURL:   "https://corp.openai.azure.com/openai/deployments/gpt-5/chat/completions?api-version=2025-04-01-preview",
			wantExact: false,
		},
		{
			name:      "per-model dialect override swaps terminal leaf cleanly",
			raw:       "https://relay.example.com/v1/chat/completions",
			dialect:   "openai-responses",
			wantURL:   "https://relay.example.com/v1/responses",
			wantExact: false,
		},
		{
			name:      "models discovery from /v3/chat/completion",
			raw:       "https://custom.example.com/v3/chat/completion",
			dialect:   "models",
			wantURL:   "https://custom.example.com/v3/models",
			wantExact: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, exact := NormalizeEndpointURL(tc.raw, tc.dialect)
			if got != tc.wantURL || exact != tc.wantExact {
				t.Fatalf("NormalizeEndpointURL(%q, %q) = (%q, %v), want (%q, %v)",
					tc.raw, tc.dialect, got, exact, tc.wantURL, tc.wantExact)
			}
		})
	}
}

func TestNormalizeCLIBaseURL(t *testing.T) {
	if got := NormalizeCLIBaseURL("https://relay.example.com/v1/messages", CLIURLHostRoot); got != "https://relay.example.com" {
		t.Fatalf("claude-code url = %q, want https://relay.example.com", got)
	}
	if got := NormalizeCLIBaseURL("https://api.minimaxi.com/anthropic/v1", CLIURLHostRoot); got != "https://api.minimaxi.com/anthropic" {
		t.Fatalf("claude-code anthropic mount = %q, want https://api.minimaxi.com/anthropic", got)
	}
	if got := NormalizeCLIBaseURL("https://relay.example.com/v1/chat/completions", CLIURLHostRoot); got != "https://relay.example.com" {
		t.Fatalf("antigravity url = %q, want https://relay.example.com", got)
	}
	if got := NormalizeCLIBaseURL("https://relay.example.com", CLIURLVersioned); got != "https://relay.example.com/v1" {
		t.Fatalf("codex bare url = %q, want https://relay.example.com/v1", got)
	}
	if got := NormalizeCLIBaseURL("https://ark.cn-beijing.volces.com/api/v3/responses", CLIURLVersioned); got != "https://ark.cn-beijing.volces.com/api/v3" {
		t.Fatalf("codex v3 url = %q, want https://ark.cn-beijing.volces.com/api/v3", got)
	}
}

func TestUpstreamHTTPClientForProxyZeroLeakAndFailFast(t *testing.T) {
	for _, directKey := range []string{"", "direct", "DIRECT"} {
		cli := UpstreamHTTPClientForProxy(directKey)
		tr, ok := cli.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("expected *http.Transport")
		}
		if tr.Proxy != nil {
			t.Fatalf("expected Transport.Proxy == nil for %q (no ambient env proxy leak), got non-nil", directKey)
		}
	}

	baseCli := NewUpstreamHTTPClient()
	if baseTr := baseCli.Transport.(*http.Transport); baseTr.Proxy != nil {
		t.Fatalf("expected NewUpstreamHTTPClient Transport.Proxy == nil")
	}

	badCli := UpstreamHTTPClientForProxy("://malformed-proxy")
	badTr := badCli.Transport.(*http.Transport)
	if badTr.Proxy == nil {
		t.Fatalf("expected malformed proxy client to fail fast via Transport.Proxy error, got nil")
	}
	req, _ := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if _, err := badTr.Proxy(req); err == nil {
		t.Fatalf("expected error from malformed proxy URL, got nil")
	}
}

func TestUpstreamHTTPClientForTargetZeroAmbientEnvProxyLeak(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")

	for _, proxyArg := range []string{"", "   ", "direct"} {
		cli := UpstreamHTTPClientForTarget("https://api.anthropic.com/v1/messages", proxyArg)
		tr, ok := cli.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("expected *http.Transport for proxyArg=%q", proxyArg)
		}
		if tr.Proxy != nil {
			t.Fatalf("UpstreamHTTPClientForTarget(%q) must set Transport.Proxy == nil (never read HTTP_PROXY env)", proxyArg)
		}
	}

	envCli := UpstreamHTTPClientForTarget("https://api.anthropic.com/v1/messages", "env")
	if envTr := envCli.Transport.(*http.Transport); envTr.Proxy == nil {
		t.Fatalf("explicit 'env' proxy mode should wire http.ProxyFromEnvironment")
	}

	loopCli := UpstreamHTTPClientForTarget("http://127.0.0.1:8790/v3/llm-proxy", "http://127.0.0.1:7890")
	if loopTr := loopCli.Transport.(*http.Transport); loopTr.Proxy != nil {
		t.Fatalf("loopback target must always bypass external proxy")
	}
}
