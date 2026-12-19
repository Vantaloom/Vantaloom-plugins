//go:build windows

package proc

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func classOf(p Priority) (uint32, error) {
	switch p {
	case PriorityNormal:
		return windows.NORMAL_PRIORITY_CLASS, nil
	case PriorityBelowNormal:
		return windows.BELOW_NORMAL_PRIORITY_CLASS, nil
	case PriorityIdle:
		return windows.IDLE_PRIORITY_CLASS, nil
	case PriorityAboveNormal:
		return windows.ABOVE_NORMAL_PRIORITY_CLASS, nil
	case PriorityHigh:
		return windows.HIGH_PRIORITY_CLASS, nil
	case PriorityRealtime:
		return windows.REALTIME_PRIORITY_CLASS, nil
	}
	return 0, fmt.Errorf("unknown priority %d", p)
}

func priorityOfClass(class uint32) Priority {
	switch class {
	case windows.NORMAL_PRIORITY_CLASS:
		return PriorityNormal
	case windows.BELOW_NORMAL_PRIORITY_CLASS:
		return PriorityBelowNormal
	case windows.IDLE_PRIORITY_CLASS:
		return PriorityIdle
	case windows.ABOVE_NORMAL_PRIORITY_CLASS:
		return PriorityAboveNormal
	case windows.HIGH_PRIORITY_CLASS:
		return PriorityHigh
	case windows.REALTIME_PRIORITY_CLASS:
		return PriorityRealtime
	}
	return PriorityUnknown
}

func setProcessPriority(pid int, p Priority) error {
	class, err := classOf(p)
	if err != nil {
		return err
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_INFORMATION, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("open process %d: %w", pid, err)
	}
	defer windows.CloseHandle(h)
	if err := windows.SetPriorityClass(h, class); err != nil {
		return fmt.Errorf("set %s on %d: %w", priorityClassName(class), pid, err)
	}
	return nil
}

func processPriority(pid int) (Priority, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return PriorityUnknown, fmt.Errorf("open process %d: %w", pid, err)
	}
	defer windows.CloseHandle(h)
	class, err := windows.GetPriorityClass(h)
	if err != nil {
		return PriorityUnknown, fmt.Errorf("read the priority class of %d: %w", pid, err)
	}
	return priorityOfClass(class), nil
}
