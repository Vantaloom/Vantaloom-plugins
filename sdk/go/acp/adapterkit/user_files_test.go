package adapterkit

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCopyUserFilesIntoAnIsolatedHome(t *testing.T) {
	src := t.TempDir()
	dst := filepath.Join(t.TempDir(), "home")
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("AGENTS.md", "# rules")
	write("skills/mine/SKILL.md", "mine")
	write("skills/.system/builtin/SKILL.md", "theirs")

	// What the user does not have is fine.
	if err := CopyUserFileIfPresent(filepath.Join(src, "missing.md"), filepath.Join(dst, "missing.md")); err != nil {
		t.Fatalf("missing file: %v", err)
	}
	if err := CopyUserTreeIfPresent(filepath.Join(src, "rules"), filepath.Join(dst, "rules")); err != nil {
		t.Fatalf("missing folder: %v", err)
	}

	if err := CopyUserFileIfPresent(filepath.Join(src, "AGENTS.md"), filepath.Join(dst, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if err := CopyUserTreeIfPresent(filepath.Join(src, "skills"), filepath.Join(dst, "skills"), ".SYSTEM"); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(dst, "skills", "mine", "SKILL.md")); err != nil || string(raw) != "mine" {
		t.Fatalf("copied skill = %q, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "skills", ".system")); !os.IsNotExist(err) {
		t.Fatalf("a skipped folder must stay out, stat err = %v", err)
	}

	// A file where a folder belongs is the user's setup being off, reported rather than skipped.
	if err := CopyUserTreeIfPresent(filepath.Join(src, "AGENTS.md"), filepath.Join(dst, "x")); err == nil {
		t.Fatal("copying a file as a folder must fail")
	}
}
