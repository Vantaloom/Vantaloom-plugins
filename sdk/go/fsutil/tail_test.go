package fsutil

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadTailDropsTheCutLine(t *testing.T) {
	p := filepath.Join(t.TempDir(), "out.log")
	if err := os.WriteFile(p, []byte("first line\r\nsecond\r\nthird\rthird again\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if text, cut, err := ReadTail(p, 0); err != nil || cut || text != "first line\nsecond\nthird\rthird again\n" {
		t.Fatalf("whole: %q %v %v", text, cut, err)
	}
	if text, cut, err := ReadTail(p, 25); err != nil || !cut || text != "third\rthird again\n" {
		t.Fatalf("tail: %q %v %v", text, cut, err)
	}
	if _, _, err := ReadTail(filepath.Join(t.TempDir(), "missing"), 10); !os.IsNotExist(err) {
		t.Fatalf("missing file: %v", err)
	}
}
