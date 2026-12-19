package proc

import "fmt"

// Priority is a process's scheduling priority in the task manager's terms (L72), mapped per platform:
//   - Windows: the priority class (NORMAL / BELOW_NORMAL / IDLE / ABOVE_NORMAL / HIGH / REALTIME);
//   - Unix: the nice value (0 / 10 / 19 / -5 / -10 / -20); Linux sets it on every thread of the process (nice is per
//     thread there), macOS / BSD on the process. Raising it back (a lower nice) needs privileges on Unix: without them
//     the call fails and says so.
type Priority int

const (
	PriorityUnknown Priority = iota
	PriorityNormal
	PriorityBelowNormal
	PriorityIdle
	PriorityAboveNormal
	PriorityHigh
	PriorityRealtime
)

func (p Priority) String() string {
	switch p {
	case PriorityNormal:
		return "normal"
	case PriorityBelowNormal:
		return "below-normal"
	case PriorityIdle:
		return "idle"
	case PriorityAboveNormal:
		return "above-normal"
	case PriorityHigh:
		return "high"
	case PriorityRealtime:
		return "realtime"
	}
	return "unknown"
}

// niceOf is the Unix nice value a priority stands for.
func niceOf(p Priority) (int, error) {
	switch p {
	case PriorityNormal:
		return 0, nil
	case PriorityBelowNormal:
		return 10, nil
	case PriorityIdle:
		return 19, nil
	case PriorityAboveNormal:
		return -5, nil
	case PriorityHigh:
		return -10, nil
	case PriorityRealtime:
		return -20, nil
	}
	return 0, fmt.Errorf("unknown priority %d", p)
}

// priorityOfNice maps a nice value back to the closest priority.
func priorityOfNice(n int) Priority {
	switch {
	case n <= -20:
		return PriorityRealtime
	case n <= -10:
		return PriorityHigh
	case n < 0:
		return PriorityAboveNormal
	case n == 0:
		return PriorityNormal
	case n < 19:
		return PriorityBelowNormal
	default:
		return PriorityIdle
	}
}

// SetProcessPriority sets another process's scheduling priority (the caller decides whether it may: the task manager
// only touches processes Vantaloom runs).
func SetProcessPriority(pid int, p Priority) error {
	if pid <= 0 {
		return fmt.Errorf("pid %d", pid)
	}
	return setProcessPriority(pid, p)
}

// ProcessPriority reads a process's scheduling priority.
func ProcessPriority(pid int) (Priority, error) {
	if pid <= 0 {
		return PriorityUnknown, fmt.Errorf("pid %d", pid)
	}
	return processPriority(pid)
}
