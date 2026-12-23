//go:build !windows

package proc

import (
	"bytes"
	"fmt"
	"os"
	"runtime"
	"syscall"
)

// Alive reports whether a process with this pid is running now (see alive_windows.go for how callers use it). One that
// has ended but whose parent has not asked for it yet is not.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil && err != syscall.EPERM {
		return false
	}
	if runtime.GOOS != "linux" {
		return true
	}
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)) // 7 (name) S 1 …, and the name may contain anything
	if err != nil {
		return !os.IsNotExist(err)
	}
	_, state, _ := bytes.Cut(stat[bytes.LastIndexByte(stat, ')')+1:], []byte(" "))
	return !bytes.HasPrefix(state, []byte("Z")) && !bytes.HasPrefix(state, []byte("X"))
}
