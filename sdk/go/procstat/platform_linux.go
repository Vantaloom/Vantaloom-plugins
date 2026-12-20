//go:build linux

package procstat

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Linux (and Android): /proc/<pid>/stat for every process (parent, process group, start, utime + stime); private
// memory only for watched processes, from smaps_rollup (Private_Clean + Private_Dirty: pages no other process shares).

type linuxPlatform struct {
	bootOnce sync.Once
	boot     time.Time
}

func newPlatform() platform { return &linuxPlatform{} }

func (p *linuxPlatform) listsCPU() bool      { return true }
func (p *linuxPlatform) processGroups() bool { return true }
func (p *linuxPlatform) logicalCPUs() int    { return runtime.NumCPU() }

func (p *linuxPlatform) bootTime() time.Time {
	p.bootOnce.Do(func() {
		raw, err := os.ReadFile("/proc/stat")
		if err != nil {
			return
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if rest, ok := strings.CutPrefix(line, "btime "); ok {
				if sec, err := strconv.ParseInt(strings.TrimSpace(rest), 10, 64); err == nil {
					p.boot = time.Unix(sec, 0)
				}
				return
			}
		}
	})
	return p.boot
}

func (p *linuxPlatform) list() ([]procEntry, error) {
	dir, err := os.ReadDir("/proc")
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	boot := p.bootTime()
	out := make([]procEntry, 0, len(dir))
	for _, d := range dir {
		pid, err := strconv.Atoi(d.Name())
		if err != nil {
			continue
		}
		raw, err := os.ReadFile("/proc/" + d.Name() + "/stat")
		if err != nil {
			continue // exited meanwhile
		}
		e, ok := parseProcStat(pid, raw)
		if !ok {
			continue
		}
		e.Name = parseProcStatName(raw)
		if !boot.IsZero() {
			e.Start = boot.Add(time.Duration(e.StartKey) * time.Second / userHZ)
		}
		out = append(out, e)
	}
	return out, nil
}

func (p *linuxPlatform) diskUnavailable() string { return "" }

func (p *linuxPlatform) measure(e *procEntry) {
	p.measureMemory(e)
	if e.Gone {
		return
	}
	pidStr := strconv.Itoa(e.PID)
	if target, err := os.Readlink("/proc/" + pidStr + "/exe"); err == nil {
		if name := parseLinuxExeLinkName(target); name != "" {
			e.Name = name
		}
	} else if rawCmd, err := os.ReadFile("/proc/" + pidStr + "/cmdline"); err == nil {
		if name := parseCmdlineExeName(rawCmd); name != "" {
			e.Name = name
		}
	}
	raw, err := os.ReadFile("/proc/" + pidStr + "/io")
	switch {
	case errors.Is(err, fs.ErrPermission):
		e.DiskProblem = ReasonAccessDenied
	case err != nil:
		e.DiskProblem = withDetail(ReasonReadFailed, "io")
	default:
		if v, perr := parseProcIO(string(raw)); perr != nil {
			e.DiskProblem = withDetail(ReasonReadFailed, perr.Error())
		} else {
			e.Disk, e.HasDisk = v, true
		}
	}
}

func (p *linuxPlatform) measureMemory(e *procEntry) {
	f, err := os.Open("/proc/" + strconv.Itoa(e.PID) + "/smaps_rollup")
	if err != nil {
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if _, statErr := os.Stat("/proc/" + strconv.Itoa(e.PID)); statErr != nil {
				e.Gone = true
				return
			}
			e.MemProblem = withDetail(ReasonReadFailed, "smaps_rollup (Linux 4.14+)")
		case errors.Is(err, fs.ErrPermission):
			e.MemProblem = ReasonAccessDenied
		default:
			e.MemProblem = withDetail(ReasonReadFailed, err.Error())
		}
		return
	}
	defer f.Close()
	private, err := parseSmapsRollup(f)
	if err != nil {
		e.MemProblem = withDetail(ReasonReadFailed, err.Error())
		return
	}
	e.Memory, e.HasMemory = private, true
}

func (p *linuxPlatform) totalMemory() (uint64, error) {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemTotal:"); ok {
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				kb, err := strconv.ParseUint(fields[0], 10, 64)
				if err != nil {
					return 0, err
				}
				return kb * 1024, nil
			}
		}
	}
	return 0, errors.New("no MemTotal in /proc/meminfo")
}
