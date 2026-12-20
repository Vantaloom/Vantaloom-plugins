package proc

import (
	"os"
	"os/exec"
	"runtime"
	"testing"
)

func TestAliveTellsARunningProcessFromAnEndedOne(t *testing.T) {
	if !Alive(os.Getpid()) {
		t.Fatal("this test process must be alive")
	}
	name, args := "sh", []string{"-c", "exit 0"}
	if runtime.GOOS == "windows" {
		name, args = "cmd", []string{"/c", "exit 0"}
	}
	cmd := exec.Command(name, args...)
	if err := cmd.Run(); err != nil {
		t.Skipf("cannot run %s: %v", name, err)
	}
	if Alive(cmd.Process.Pid) {
		t.Fatalf("pid %d ended but reads alive", cmd.Process.Pid)
	}
	if Alive(0) || Alive(-1) {
		t.Fatal("non-positive pids are never alive")
	}
}
