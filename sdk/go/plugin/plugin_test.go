package plugin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRuntimeEnvPublishTopicAndPostLeaseCheckHTTPStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/kernel/publish-topic":
			http.Error(w, "invalid topic payload", http.StatusBadRequest)
		case "/internal/kernel/lease":
			http.Error(w, "unknown plugin id", http.StatusNotFound)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer srv.Close()

	env := RuntimeEnv{
		PluginID:      "market.ghost",
		KernelURL:     srv.URL,
		InternalToken: "tok-123",
		BaseClient:    srv.Client(),
	}

	err := env.PublishTopic(context.Background(), "ghost.state", map[string]string{"a": "b"})
	if err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("expected PublishTopic HTTP 400 error, got %v", err)
	}

	lErr := env.postLease(context.Background(), "lease-1", "acquire", "unit-test")
	if lErr == nil || !strings.Contains(lErr.Error(), "HTTP 404") {
		t.Fatalf("expected postLease HTTP 404 error, got %v", lErr)
	}
}
