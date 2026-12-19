//go:build linux || android

package proc

import (
	"fmt"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

// Linux: nice is per thread; every thread of the process is moved (new threads inherit from the thread creating them).
func setProcessPriority(pid int, p Priority) error {
	nice, err := niceOf(p)
	if err != nil {
		return err
	}
	tasks, err := os.ReadDir("/proc/" + strconv.Itoa(pid) + "/task")
	if err != nil {
		return fmt.Errorf("list the threads of %d: %w", pid, err)
	}
	var firstErr error
	moved := 0
	for _, task := range tasks {
		tid, convErr := strconv.Atoi(task.Name())
		if convErr != nil {
			continue
		}
		if err := unix.Setpriority(unix.PRIO_PROCESS, tid, nice); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("set nice %d on thread %d of %d: %w", nice, tid, pid, err)
			}
			continue
		}
		moved++
	}
	if moved == 0 && firstErr == nil {
		return fmt.Errorf("process %d has no threads left", pid)
	}
	return firstErr
}

func processPriority(pid int) (Priority, error) {
	// getpriority returns 20 - nice for a thread id (the raw syscall convention x/sys keeps).
	v, err := unix.Getpriority(unix.PRIO_PROCESS, pid)
	if err != nil {
		return PriorityUnknown, fmt.Errorf("read the nice value of %d: %w", pid, err)
	}
	return priorityOfNice(20 - v), nil
}
