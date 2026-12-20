//go:build darwin

package procstat

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// macOS: `sysctl kern.proc.all` lists every process (parent, process group, start time) in one call; watched
// processes are measured with proc_pid_rusage (the proc_info syscall, RUSAGE_INFO_V2): CPU time and phys_footprint —
// the "Memory" column of Activity Monitor. CPU times there are mach absolute time units (ns on Intel, 24 MHz ticks on
// Apple silicon): converted with hw.tbfrequency. There is no public per-process GPU interface.

const (
	procInfoCallPIDRusage = 9
	rusageInfoV2          = 2
)

// rusageInfoV2Struct is struct rusage_info_v2 (<sys/resource.h>).
type rusageInfoV2Struct struct {
	UUID                [16]byte
	UserTime            uint64
	SystemTime          uint64
	PkgIdleWkups        uint64
	InterruptWkups      uint64
	Pageins             uint64
	WiredSize           uint64
	ResidentSize        uint64
	PhysFootprint       uint64
	ProcStartAbstime    uint64
	ProcExitAbstime     uint64
	ChildUserTime       uint64
	ChildSystemTime     uint64
	ChildPkgIdleWkups   uint64
	ChildInterruptWkups uint64
	ChildPageins        uint64
	ChildElapsedAbstime uint64
	DiskioBytesread     uint64
	DiskioByteswritten  uint64
}

type darwinPlatform struct {
	tbOnce sync.Once
	tbFreq uint64
	tbErr  error
}

func newPlatform() platform { return &darwinPlatform{} }

func newGPUSource() (gpuSource, error) { return nil, errors.New(ReasonGPUNoAPI) }

func (p *darwinPlatform) diskUnavailable() string { return "" }
func (p *darwinPlatform) listsCPU() bool          { return false }
func (p *darwinPlatform) processGroups() bool     { return true }
func (p *darwinPlatform) logicalCPUs() int        { return runtime.NumCPU() }

func (p *darwinPlatform) list() ([]procEntry, error) {
	kps, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	out := make([]procEntry, 0, len(kps))
	for i := range kps {
		kp := &kps[i]
		pid := int(kp.Proc.P_pid)
		if pid <= 0 {
			continue
		}
		st := kp.Proc.P_starttime
		out = append(out, procEntry{
			PID:      pid,
			PPID:     int(kp.Eproc.Ppid),
			PGID:     int(kp.Eproc.Pgid),
			StartKey: int64(st.Sec)*1_000_000 + int64(st.Usec),
			Start:    time.Unix(int64(st.Sec), int64(st.Usec)*1000),
			Name:     unix.ByteSliceToString(kp.Proc.P_comm[:]),
		})
	}
	return out, nil
}

func (p *darwinPlatform) timebase() (uint64, error) {
	p.tbOnce.Do(func() {
		p.tbFreq, p.tbErr = unix.SysctlUint64("hw.tbfrequency")
		if p.tbErr == nil && p.tbFreq == 0 {
			p.tbErr = errors.New("hw.tbfrequency is 0")
		}
	})
	return p.tbFreq, p.tbErr
}

func (p *darwinPlatform) measure(e *procEntry) {
	var ri rusageInfoV2Struct
	_, _, errno := unix.Syscall6(unix.SYS_PROC_INFO, procInfoCallPIDRusage, uintptr(e.PID), rusageInfoV2, 0,
		uintptr(unsafe.Pointer(&ri)), 0)
	if errno != 0 {
		switch errno {
		case unix.ESRCH:
			e.Gone = true
		case unix.EPERM, unix.EACCES:
			e.CPUProblem, e.MemProblem, e.DiskProblem = ReasonAccessDenied, ReasonAccessDenied, ReasonAccessDenied
		default:
			why := withDetail(ReasonReadFailed, errno.Error())
			e.CPUProblem, e.MemProblem, e.DiskProblem = why, why, why
		}
		return
	}
	e.Memory, e.HasMemory = ri.PhysFootprint, true
	e.Disk, e.HasDisk = ri.DiskioBytesread+ri.DiskioByteswritten, true
	if rawArgs, err := unix.SysctlRaw("kern.procargs2", e.PID); err == nil {
		if fullName := parseProcArgs2ExecName(rawArgs); fullName != "" {
			e.Name = fullName
		}
	}
	freq, err := p.timebase()
	if err != nil {
		e.CPUProblem = withDetail(ReasonReadFailed, err.Error())
		return
	}
	ticks := ri.UserTime + ri.SystemTime
	e.CPU = time.Duration(ticks/freq)*time.Second + time.Duration((ticks%freq)*1_000_000_000/freq)
	e.HasCPU = true
}

func (p *darwinPlatform) totalMemory() (uint64, error) {
	return unix.SysctlUint64("hw.memsize")
}
