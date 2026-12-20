package proc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A real ConPTY round trip: the pseudo console handle reaches CreateProcess through the attribute list
// (PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE), the child's output comes back through the host pipe, and the exit is seen.
func TestStartPTYRunsChildThroughPseudoConsole(t *testing.T) {
	cmdExe := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pt, err := StartPTY(ctx, PTYSpec{Path: cmdExe, Args: []string{"/c", "echo vtl-pty-ok"}, Dir: t.TempDir()})
	if err != nil {
		t.Fatalf("StartPTY: %v", err)
	}
	defer pt.Close()

	var out bytes.Buffer
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 4096)
		for {
			n, err := pt.Read(buf)
			out.Write(buf[:n])
			if err != nil || strings.Contains(out.String(), "vtl-pty-ok") {
				return
			}
		}
	}()

	select {
	case <-readDone:
	case <-ctx.Done():
		t.Fatalf("no output through the pseudo console, got %q", out.String())
	}
	if !strings.Contains(out.String(), "vtl-pty-ok") {
		t.Fatalf("expected child output through the pseudo console, got %q", out.String())
	}
	select {
	case <-pt.Done():
	case <-ctx.Done():
		t.Fatal("child exit was not observed")
	}
}
