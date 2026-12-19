//go:build !windows && !linux && !android

package proc

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// macOS / BSD: PRIO_PROCESS covers the whole process.
func setProcessPriority(pid int, p Priority) error {
	nice, err := niceOf(p)
	if err != nil {
		return err
	}
	if err := unix.Setpriority(unix.PRIO_PROCESS, pid, nice); err != nil {
		return fmt.Errorf("set nice %d on %d: %w", nice, pid, err)
	}
	return nil
}

func processPriority(pid int) (Priority, error) {
	v, err := unix.Getpriority(unix.PRIO_PROCESS, pid)
	if err != nil {
		return PriorityUnknown, fmt.Errorf("read the nice value of %d: %w", pid, err)
	}
	return priorityOfNice(v), nil
}
