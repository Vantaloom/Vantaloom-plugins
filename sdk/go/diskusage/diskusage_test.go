package diskusage

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeFile(t *testing.T, path string, n int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Repeat("x", n)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOfSumsANestedTree(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "a.txt"), 10)
	writeFile(t, filepath.Join(root, "sub", "b.bin"), 5000)
	writeFile(t, filepath.Join(root, "sub", "deeper", "c"), 0)
	writeFile(t, filepath.Join(root, "sub", "deeper", "名字 带空格.md"), 7)
	if err := os.MkdirAll(filepath.Join(root, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Of(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Logical != 5017 || got.Files != 4 {
		t.Fatalf("got %+v, want 5017 bytes in 4 files", got)
	}
}

func TestOfDoesNotFollowLinks(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "big"), 100000)
	writeFile(t, filepath.Join(root, "mine"), 3)
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable here: %v", err)
	}
	got, err := Of(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Logical != 3 || got.Files != 1 {
		t.Fatalf("link was followed: %+v", got)
	}
}

func TestOfASingleFileAndAMissingPath(t *testing.T) {
	root := t.TempDir()
	f := filepath.Join(root, "one")
	writeFile(t, f, 42)
	if got, err := Of(f); err != nil || got.Logical != 42 || got.Files != 1 {
		t.Fatalf("single file: %+v %v", got, err)
	}
	if _, err := Of(filepath.Join(root, "nope")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing path should be ErrNotExist, got %v", err)
	}
	if got, err := OfOrEmpty(filepath.Join(root, "nope")); err != nil || got != (Size{}) {
		t.Fatalf("OfOrEmpty on a missing path: %+v %v", got, err)
	}
}

func TestManyKeepsOrderAndTreatsMissingAsEmpty(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "x", "f"), 11)
	writeFile(t, filepath.Join(root, "y", "f"), 22)
	paths := []string{filepath.Join(root, "y"), filepath.Join(root, "missing"), filepath.Join(root, "x")}
	got := Many(context.Background(), paths, 2)
	if len(got) != 3 || got[0].Size.Logical != 22 || got[1].Size != (Size{}) || got[1].Err != nil || got[2].Size.Logical != 11 {
		t.Fatalf("unexpected results: %+v", got)
	}
}

// Deep trees past MAX_PATH (conversation folders nest deep on Windows).
func TestOfHandlesLongPaths(t *testing.T) {
	root := t.TempDir()
	deep := root
	for i := 0; i < 12; i++ {
		deep = filepath.Join(deep, strings.Repeat("d", 30))
	}
	writeFile(t, filepath.Join(deep, "leaf"), 9)
	got, err := Of(root)
	if err != nil {
		t.Fatal(err)
	}
	if got.Logical != 9 || got.Files != 1 {
		t.Fatalf("got %+v", got)
	}
}
