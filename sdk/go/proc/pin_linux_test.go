//go:build linux

package proc

import "golang.org/x/sys/unix"

// pinToFirstCPU pins the calling (locked) thread to CPU 0.
func pinToFirstCPU() error {
	var set unix.CPUSet
	set.Set(0)
	return unix.SchedSetaffinity(0, &set)
}
