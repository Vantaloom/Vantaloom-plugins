//go:build !windows && !linux && !android

package proc

import (
	"os/exec"
	"syscall"
)

// listProcesses asks ps (macOS / BSD have no /proc): pid, parent pid and the full command line of every process.
func listProcesses() ([]ProcessInfo, error) {
	raw, err := exec.Command("ps", "-axww", "-o", "pid=,ppid=,command=").Output()
	if err != nil {
		return nil, err
	}
	return parsePSOutput(raw), nil
}

// commandLineOf: ps already gave every command line.
func commandLineOf(int) string { return "" }

func killPID(pid int) error {
	return syscall.Kill(pid, syscall.SIGKILL)
}
