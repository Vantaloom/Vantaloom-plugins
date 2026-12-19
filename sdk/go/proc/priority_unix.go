//go:build !windows && !linux && !android

package proc

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// macOS / BSD: PRIO_PROCESS covers the whole process; lowering nice needs root, so without it the value stays.
func raiseOwnPriority() (string, error) {
	setErr := unix.Setpriority(unix.PRIO_PROCESS, 0, -20)
	cur, err := unix.Getpriority(unix.PRIO_PROCESS, 0)
	if err != nil {
		return "unknown", fmt.Errorf("read the nice value: %w", err)
	}
	if setErr != nil {
		return fmt.Sprintf("nice %d", cur), fmt.Errorf("set nice -20: %w", setErr)
	}
	return fmt.Sprintf("nice %d", cur), nil
}
