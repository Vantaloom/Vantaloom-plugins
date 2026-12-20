//go:build windows

package proc

import (
	"context"
	"os/exec"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// A command's processes started after a moment are ended, the root and anything older left running: what a bridge
// does when the agent's shell lost track of a grandchild (Git Bash's fork emulation).
func TestKillStartedSinceEndsOnlyLaterJobMembers(t *testing.T) {
	ctx := context.Background()
	mp, err := Start(ctx, Spec{
		Path: "cmd.exe",
		Args: []string{"/c", "start /b ping -n 60 127.0.0.1 >NUL & ping -n 60 127.0.0.1 >NUL"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mp.KillTree() })
	time.Sleep(1500 * time.Millisecond)

	if n, err := mp.KillStartedSince(time.Now()); err != nil || n != 0 {
		t.Fatalf("nothing started after now: ended %d, %v", n, err)
	}
	n, err := mp.KillStartedSince(time.Now().Add(-time.Minute))
	if err != nil || n < 2 {
		t.Fatalf("both pings started within the last minute: ended %d, %v", n, err)
	}
	// With its foreground ping gone, cmd finishes by itself: the root was not killed, only left with nothing to wait for.
	select {
	case <-mp.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("cmd still waits on a ping that should have been ended")
	}
	if n, err := mp.KillStartedSince(time.Now().Add(-time.Hour)); err != nil || n != 0 {
		t.Fatalf("after exit: ended %d, %v", n, err)
	}
}

// Stops arrive together (the client's stop notice and its stop request): concurrent calls over the same members end
// each one once, and a member another call is already ending counts as handled — not "Access is denied".
func TestKillStartedSinceConcurrentCallsDoNotFail(t *testing.T) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(job)
	const members = 8
	for i := 0; i < members; i++ {
		cmd := exec.Command("ping", "-n", "60", "127.0.0.1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
		h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
		if err != nil {
			t.Fatal(err)
		}
		err = windows.AssignProcessToJobObject(job, h)
		_ = windows.CloseHandle(h)
		if err != nil {
			t.Fatal(err)
		}
	}
	since := time.Now().Add(-time.Minute)
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := killJobMembersSince(job, 0, since); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent stop: %v", err)
	}
}
