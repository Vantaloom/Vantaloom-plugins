package procstat

import (
	"errors"
	"io/fs"
	"strings"
	"time"
)

// SystemUsage is the whole machine at one sample (the task manager's performance page, L72): CPU in percent of all
// logical CPUs, used memory in bytes (what the platform calls in use: Windows total − available, Linux MemTotal −
// MemAvailable), the busiest GPU engine summed over every process, disk and network throughput in bytes per second.
type SystemUsage struct {
	CPU         Reading
	MemoryUsed  Reading
	MemoryTotal uint64
	GPU         Reading
	DiskRead    Reading
	DiskWrite   Reading
	NetReceive  Reading
	NetSend     Reading
}

// systemSource reads the whole machine; it keeps its own previous counters to turn them into rates.
type systemSource interface {
	// sample reads the machine now. gpuTotals is the busy percent per engine over every process when the GPU source
	// sees them all (Windows PDH); gpuErr is why the GPU source read nothing.
	sample(at time.Time, gpuTotals map[string]float64, gpuErr string) SystemUsage
}

// counterRate turns a cumulative counter into a per-second rate between two samples.
type counterRate struct {
	prev uint64
	at   time.Time
	ok   bool
}

// next is the rate since the previous value; the first value gives none, a counter that went back (an interface
// came or went) gives 0.
func (c *counterRate) next(v uint64, at time.Time) Reading {
	prev, prevAt, had := c.prev, c.at, c.ok
	c.prev, c.at, c.ok = v, at, true
	if !had || !at.After(prevAt) {
		return missing(ReasonWarmingUp)
	}
	if v < prev {
		return measured(0)
	}
	return measured(float64(v-prev) / at.Sub(prevAt).Seconds())
}

// busyRate turns cumulative (busy, total) CPU ticks into a percentage.
type busyRate struct {
	busy, total uint64
	ok          bool
}

func (b *busyRate) next(busy, total uint64) Reading {
	pb, pt, had := b.busy, b.total, b.ok
	b.busy, b.total, b.ok = busy, total, true
	if !had || total <= pt {
		return missing(ReasonWarmingUp)
	}
	db := float64(0)
	if busy > pb {
		db = float64(busy - pb)
	}
	return measured(clampPercent(db / float64(total-pt) * 100))
}

// busiestEngine is the system GPU reading from per-engine totals.
func busiestEngine(totals map[string]float64, gpuErr string, sees bool) Reading {
	if gpuErr != "" {
		return missing(gpuErr)
	}
	if !sees {
		return missing(ReasonGPUNoSystemCounter)
	}
	busiest := 0.0
	for _, v := range totals {
		busiest = max(busiest, v)
	}
	return measured(clampPercent(busiest))
}

// errPermission marks a command line the operating system does not let this process read.
var errPermission = fs.ErrPermission

// errUnreadableArgs: the argument area came back in a shape that could not be read.
var errUnreadableArgs = errors.New("argument area unreadable")

// CommandLine is a process's command line, or why it cannot be read.
type CommandLine struct {
	Text    string
	Problem string
}

// CommandLines reads the command lines of processes of the last sample (pid → its StartKey from ProcessUsage). A
// process's command line does not change: they are cached per process and the cache keeps only what was asked for
// this time (bounded by the processes on screen).
func (s *Sampler) CommandLines(procs map[int]int64) map[int]CommandLine {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make(map[int]CommandLine, len(procs))
	next := make(map[procKey]CommandLine, len(procs))
	for pid, start := range procs {
		k := procKey{pid, start}
		cl, ok := s.cmdLines[k]
		if !ok {
			text, err := s.readCmdLine(pid)
			switch {
			case err == nil:
				cl = CommandLine{Text: text}
			case errors.Is(err, fs.ErrPermission):
				cl = CommandLine{Problem: ReasonAccessDenied}
			default:
				cl = CommandLine{Problem: withDetail(ReasonReadFailed, err.Error())}
			}
		}
		next[k] = cl
		out[pid] = cl
	}
	s.cmdLines = next
	return out
}

// joinArgs joins argv the way a shell would show it: arguments with spaces in quotes.
func joinArgs(args []string) string {
	var b strings.Builder
	for i, a := range args {
		if i > 0 {
			b.WriteByte(' ')
		}
		if a == "" || strings.ContainsAny(a, " \t\"") {
			b.WriteByte('"')
			b.WriteString(strings.ReplaceAll(a, `"`, `\"`))
			b.WriteByte('"')
			continue
		}
		b.WriteString(a)
	}
	return b.String()
}
