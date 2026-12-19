//go:build windows

package proc

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func raiseOwnPriority() (string, error) {
	self := windows.CurrentProcess()
	setErr := windows.SetPriorityClass(self, windows.HIGH_PRIORITY_CLASS)
	class, err := windows.GetPriorityClass(self)
	if err != nil {
		return "unknown", fmt.Errorf("read the priority class: %w", err)
	}
	if setErr != nil {
		return priorityClassName(class), fmt.Errorf("set HIGH_PRIORITY_CLASS: %w", setErr)
	}
	return priorityClassName(class), nil
}

func priorityClassName(class uint32) string {
	switch class {
	case windows.IDLE_PRIORITY_CLASS:
		return "IDLE_PRIORITY_CLASS"
	case windows.BELOW_NORMAL_PRIORITY_CLASS:
		return "BELOW_NORMAL_PRIORITY_CLASS"
	case windows.NORMAL_PRIORITY_CLASS:
		return "NORMAL_PRIORITY_CLASS"
	case windows.ABOVE_NORMAL_PRIORITY_CLASS:
		return "ABOVE_NORMAL_PRIORITY_CLASS"
	case windows.HIGH_PRIORITY_CLASS:
		return "HIGH_PRIORITY_CLASS"
	case windows.REALTIME_PRIORITY_CLASS:
		return "REALTIME_PRIORITY_CLASS"
	}
	return fmt.Sprintf("priority class 0x%x", class)
}
