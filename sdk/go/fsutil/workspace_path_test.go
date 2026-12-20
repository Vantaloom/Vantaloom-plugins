package fsutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSameWorkspacePathForOS(t *testing.T) {
	if !SameWorkspacePathForOS("windows", `D:\Work\Repo\`, `d:/work/repo`) {
		t.Fatal("expected Windows workspace paths with mixed slashes and case to match")
	}
	if !SameWorkspacePathForOS("windows", `C:\`, `c:/`) {
		t.Fatal("expected Windows drive roots to match")
	}
	if SameWorkspacePathForOS("linux", "/home/alice/Work", "/home/alice/work") {
		t.Fatal("expected Linux workspace comparison to remain case-sensitive")
	}
	if !SameWorkspacePathForOS("linux", "/home/alice/work/", "/home/alice/work/.") {
		t.Fatal("expected Linux trailing slash normalization")
	}
	if !SameWorkspacePathForOS("darwin", "/private/tmp/demo/", "/tmp/demo") {
		t.Fatal("expected macOS /private/tmp <-> /tmp equivalence")
	}
	if !SameWorkspacePathForOS("darwin", "/private/var/folders/ab/work", "/var/folders/ab/work/") {
		t.Fatal("expected macOS /private/var <-> /var equivalence")
	}
	if SameWorkspacePathForOS("darwin", "", "") {
		t.Fatal("expected empty paths not to match")
	}
}

func TestAtomicWriteTextPreservingEOL(t *testing.T) {
	dir := t.TempDir()

	// 1. Existing CRLF file keeps CRLF on update.
	crlfFile := filepath.Join(dir, "AGENTS.md")
	if err := os.WriteFile(crlfFile, []byte("# Title\r\nOld line\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := AtomicWriteTextPreservingEOL(crlfFile, "# Title\nNew line\n", false); err != nil {
		t.Fatal(err)
	}
	gotCRLF, err := os.ReadFile(crlfFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotCRLF) != "# Title\r\nNew line\r\n" {
		t.Fatalf("expected CRLF preserved, got %q", string(gotCRLF))
	}

	// 2. Existing LF file (or brand-new file) writes clean LF.
	lfFile := filepath.Join(dir, "CLAUDE.md")
	if err := AtomicWriteTextPreservingEOL(lfFile, "# Title\r\nLine 2\r\n", false); err != nil {
		t.Fatal(err)
	}
	gotLF, err := os.ReadFile(lfFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(gotLF), "\r") || string(gotLF) != "# Title\nLine 2\n" {
		t.Fatalf("expected clean LF for new file, got %q", string(gotLF))
	}
}
