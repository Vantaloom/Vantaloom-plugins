package config

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"vantaloom.dev/proto/gen/vantaloom/kernel/v1/kernelv1connect"
)

func TestAESVaultNeverOverwritesCorruptVaultKey(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "vault.key")
	corruptBytes := []byte("truncated-key-16")
	if err := os.WriteFile(keyPath, corruptBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := OpenAESVault(dir)
	if !errors.Is(err, ErrVaultCorrupt) {
		t.Fatalf("expected ErrVaultCorrupt on truncated vault.key, got %v", err)
	}

	afterBytes, rErr := os.ReadFile(keyPath)
	if rErr != nil {
		t.Fatal(rErr)
	}
	if !bytes.Equal(afterBytes, corruptBytes) {
		t.Fatalf("CRITICAL: OpenAESVault overwrote corrupt vault.key! got %q, want %q", afterBytes, corruptBytes)
	}
}

func TestRemoteVaultFailsFastWithoutSplitBrainFallbackOnRPCError(t *testing.T) {
	localVlt, err := OpenAESVault(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ref, err := localVlt.PutSecret(context.Background(), "account", "token", []byte("stale-local-secret"))
	if err != nil {
		t.Fatal(err)
	}

	// Failing Kernel Vault server returning HTTP 500
	failingSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "kernel vault unavailable", http.StatusInternalServerError)
	}))
	defer failingSrv.Close()

	client := kernelv1connect.NewKernelVaultServiceClient(failingSrv.Client(), failingSrv.URL)
	rv := NewRemoteVault(client, localVlt)

	if _, err := rv.PutSecret(context.Background(), "account", "new-key", []byte("val")); err == nil {
		t.Fatal("expected PutSecret to fail fast on RPC error instead of writing to localFallback")
	}
	if _, err := rv.ResolveSecret(context.Background(), ref); err == nil {
		t.Fatal("expected ResolveSecret to fail fast on RPC error instead of reading stale localFallback")
	}
	if err := rv.DeleteSecret(context.Background(), ref); err == nil {
		t.Fatal("expected DeleteSecret to fail fast on RPC error instead of mutating localFallback")
	}

	// Standalone unit-test mode (`client == nil`) still uses localFallback cleanly
	standalone := NewRemoteVault(nil, localVlt)
	got, err := standalone.ResolveSecret(context.Background(), ref)
	if err != nil || string(got) != "stale-local-secret" {
		t.Fatalf("expected standalone nil-client fallback to work, got %q err=%v", got, err)
	}
}
