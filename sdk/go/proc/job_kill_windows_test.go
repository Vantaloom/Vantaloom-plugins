//go:build windows

package proc

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestHelperProcessTree is the process tree of TestKillTreeWaitsForTheWholeTree: "parent" starts a "sleep" grandchild
// in its own working directory, without handing it any pipe of ours (only the job ties it to the tree), prints its id
// and sleeps.
func TestHelperProcessTree(t *testing.T) {
	switch os.Getenv("VTL_TEST_PROC_TREE") {
	case "sleep":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "parent":
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessTree$")
		cmd.Env = append(os.Environ(), "VTL_TEST_PROC_TREE=sleep")
		if err := cmd.Start(); err != nil {
			fmt.Println("start grandchild:", err)
			os.Exit(1)
		}
		fmt.Printf("grandchild %d\n", cmd.Process.Pid)
		time.Sleep(time.Minute)
		os.Exit(0)
	}
}

type pidWatcher struct {
	mu  sync.Mutex
	buf []byte
	pid chan int
}

var grandchildLine = regexp.MustCompile(`grandchild (\d+)`)

func (w *pidWatcher) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	if m := grandchildLine.FindSubmatch(w.buf); m != nil && w.pid != nil {
		pid, _ := strconv.Atoi(string(m[1]))
		w.pid <- pid
		w.pid = nil
	}
	return len(p), nil
}

// Deleting a conversation removes the folder its commands ran in: once KillTree returns, every process of the tree
// (not just the shell) has exited and the folder can be removed at once.
func TestKillTreeWaitsForTheWholeTree(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "scratchpad")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	pids := make(chan int, 1)
	out := &pidWatcher{pid: pids}
	mp, err := Start(context.Background(), Spec{
		Path:   os.Args[0],
		Args:   []string{"-test.run=^TestHelperProcessTree$"},
		Dir:    dir,
		Env:    append(os.Environ(), "VTL_TEST_PROC_TREE=parent"),
		Stdout: out,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	var pid int
	select {
	case pid = <-pids:
	case <-time.After(30 * time.Second):
		_ = mp.KillTree()
		t.Fatalf("the grandchild did not start; output %q", string(out.buf))
	}

	if err := mp.KillTree(); err != nil {
		t.Fatalf("KillTree: %v", err)
	}
	if h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid)); err == nil {
		ev, _ := windows.WaitForSingleObject(h, 0)
		_ = windows.CloseHandle(h)
		if ev != windows.WAIT_OBJECT_0 {
			t.Fatalf("grandchild %d still running after KillTree returned", pid)
		}
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("the folder the tree ran in cannot be removed right after KillTree: %v", err)
	}
}
