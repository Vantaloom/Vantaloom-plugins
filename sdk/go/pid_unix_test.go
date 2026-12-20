//go:build !windows

package sdk_test

import "syscall"

func isPIDAlive(pid int) bool {
	return syscall.Kill(pid, 0) == nil
}
