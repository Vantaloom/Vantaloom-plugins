//go:build !windows

package proc

import "syscall"

// Alive reports whether a process with this pid is running now (see alive_windows.go for how callers use it).
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}
