//go:build linux || android

package proc

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Linux applies nice per thread (PRIO_PROCESS names a thread id), and a new thread inherits the nice value of the
// thread that creates it: every existing thread of the process is moved, so the Go runtime's later threads follow.
func raiseOwnPriority() (string, error) {
	cur, err := threadNice(0)
	if err != nil {
		return "unknown", fmt.Errorf("read the nice value: %w", err)
	}
	target := lowestPermittedNice()
	if target >= cur {
		return fmt.Sprintf("nice %d", cur), fmt.Errorf("RLIMIT_NICE allows no nice value below %d without CAP_SYS_NICE", cur)
	}
	tasks, err := os.ReadDir("/proc/self/task")
	if err != nil {
		return fmt.Sprintf("nice %d", cur), fmt.Errorf("list the threads: %w", err)
	}
	var firstErr error
	for _, task := range tasks {
		tid, convErr := strconv.Atoi(task.Name())
		if convErr != nil {
			continue
		}
		if err := unix.Setpriority(unix.PRIO_PROCESS, tid, target); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("set nice %d on thread %d: %w", target, tid, err)
		}
	}
	after, err := threadNice(0)
	if err != nil {
		return "unknown", fmt.Errorf("read the nice value: %w", err)
	}
	return fmt.Sprintf("nice %d", after), firstErr
}

// lowestPermittedNice: CAP_SYS_NICE allows -20; otherwise RLIMIT_NICE's soft limit r allows down to 20-r.
func lowestPermittedNice() int {
	if hasCapSysNice() {
		return -20
	}
	var rl unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NICE, &rl); err != nil {
		return 20
	}
	if rl.Cur == unix.RLIM_INFINITY || rl.Cur >= 40 {
		return -20
	}
	return 20 - int(rl.Cur)
}

// threadNice reads a thread's nice value (the raw syscall returns 20-nice so that it is never negative).
func threadNice(tid int) (int, error) {
	raw, err := unix.Getpriority(unix.PRIO_PROCESS, tid)
	if err != nil {
		return 0, err
	}
	return 20 - raw, nil
}

// hasCapSysNice reads the effective capability set of this process (CAP_SYS_NICE is bit 23).
func hasCapSysNice() bool {
	raw, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return false
	}
	eff, ok := statusField(string(raw), "CapEff:")
	if !ok {
		return false
	}
	bits, err := strconv.ParseUint(eff, 16, 64)
	if err != nil {
		return false
	}
	return bits&(1<<23) != 0
}

func statusField(status, key string) (string, bool) {
	for _, line := range strings.Split(status, "\n") {
		if rest, ok := strings.CutPrefix(line, key); ok {
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}
