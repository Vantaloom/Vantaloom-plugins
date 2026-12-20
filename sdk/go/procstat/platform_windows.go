//go:build windows

package procstat

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows: one NtQuerySystemInformation(SystemProcessInformation) call lists every process with its parent, creation
// time, CPU time (user + kernel) and private working set — the "Memory" column of Task Manager — without opening any
// process, so nothing is left to measure per process.

type winPlatform struct {
	// buf is reused between samples (the listing is a few hundred KB); grown when the system says it is too small.
	buf []uint64
}

func newPlatform() platform { return &winPlatform{buf: make([]uint64, 64*1024)} }

func (p *winPlatform) listsCPU() bool      { return true }
func (p *winPlatform) processGroups() bool { return false }
func (p *winPlatform) measure(*procEntry)  {}

// diskUnavailable: the per-process I/O counters count pipe and device I/O too (plugins talk to the kernel over pipes);
// shown as disk they would mislead.
func (p *winPlatform) diskUnavailable() string { return ReasonDiskNeedsETW }

// fileTimeEpoch is 1601-01-01 in 100 ns units before 1970-01-01.
const fileTimeEpoch = 116444736000000000

func (p *winPlatform) list() ([]procEntry, error) {
	for attempt := 0; ; attempt++ {
		var need uint32
		size := uint32(len(p.buf) * 8)
		err := windows.NtQuerySystemInformation(windows.SystemProcessInformation, unsafe.Pointer(&p.buf[0]), size, &need)
		if errors.Is(err, windows.STATUS_INFO_LENGTH_MISMATCH) && attempt < 4 {
			grow := max(need, size) + 64*1024
			p.buf = make([]uint64, (grow+7)/8)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("list processes: %w", err)
		}
		break
	}
	base := unsafe.Pointer(&p.buf[0])
	limit := uintptr(len(p.buf) * 8)
	var out []procEntry
	for off := uintptr(0); off < limit; {
		info := (*windows.SYSTEM_PROCESS_INFORMATION)(unsafe.Add(base, off))
		pid := int(info.UniqueProcessID)
		if pid != 0 {
			e := procEntry{
				PID:       pid,
				PPID:      int(info.InheritedFromUniqueProcessID),
				StartKey:  info.CreateTime,
				CPU:       time.Duration(info.UserTime+info.KernelTime) * 100,
				HasCPU:    true,
				Memory:    uint64(max(info.WorkingSetPrivateSize, 0)),
				HasMemory: true,
				Name:      info.ImageName.String(),
			}
			if info.CreateTime > fileTimeEpoch {
				e.Start = time.Unix(0, (info.CreateTime-fileTimeEpoch)*100)
			}
			out = append(out, e)
		}
		if info.NextEntryOffset == 0 {
			break
		}
		off += uintptr(info.NextEntryOffset)
	}
	return out, nil
}

func (p *winPlatform) logicalCPUs() int {
	return int(windows.GetActiveProcessorCount(windows.ALL_PROCESSOR_GROUPS))
}

var procGlobalMemoryStatusEx = windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx")

// memoryStatusEx is MEMORYSTATUSEX.
type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func (p *winPlatform) totalMemory() (uint64, error) {
	var st memoryStatusEx
	st.Length = uint32(unsafe.Sizeof(st))
	if r, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&st))); r == 0 {
		return 0, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}
	return st.TotalPhys, nil
}
