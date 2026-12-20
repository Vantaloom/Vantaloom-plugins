package adapterkit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	acphostv1 "vantaloom.dev/proto/gen/vantaloom/plugins/acp_host/v1"
)

func TestSessionStoreOverride(t *testing.T) {
	ov := func(dir string) *acphostv1.RuntimeOverrideConfig {
		return &acphostv1.RuntimeOverrideConfig{SessionStoreDir: dir}
	}
	if dir, set, err := SessionStoreOverride(nil, "projects"); set || err != nil || dir != "" {
		t.Fatalf("nothing chosen: %q %v %v", dir, set, err)
	}

	cfg := t.TempDir()
	projects := filepath.Join(cfg, "projects")
	if err := os.MkdirAll(projects, 0o755); err != nil {
		t.Fatal(err)
	}
	if dir, set, err := SessionStoreOverride(ov(cfg), "projects"); !set || err != nil || dir != projects {
		t.Fatalf("the level above counts as its child: %q %v %v", dir, set, err)
	}
	if dir, _, err := SessionStoreOverride(ov(projects), "projects"); err != nil || dir != projects {
		t.Fatalf("the store itself: %q %v", dir, err)
	}
	plain := t.TempDir()
	if dir, _, err := SessionStoreOverride(ov(plain), "projects"); err != nil || dir != plain {
		t.Fatalf("a folder without the child is used as is: %q %v", dir, err)
	}

	missing := filepath.Join(cfg, "gone")
	if _, set, err := SessionStoreOverride(ov(missing), "projects"); !set || err == nil || !strings.Contains(err.Error(), missing) {
		t.Fatalf("a missing folder is an error naming it, never the default: %v %v", set, err)
	}
	file := filepath.Join(cfg, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SessionStoreOverride(ov(file), "projects"); err == nil {
		t.Fatal("a file is not a session store")
	}
}
