//go:build windows

package procstat

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows, whole machine: GetSystemTimes (CPU), GlobalMemoryStatusEx (memory), the GPU Engine totals the process
// sampler already read (GPU), PDH PhysicalDisk(_Total) read / write bytes per second (disk), GetIfTable2Ex over the
// hardware interfaces that are up (network: filter drivers and virtual switches would count the same bytes twice).

var (
	procGetSystemTimes            = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemTimes")
	procPdhGetFormattedCounterVal = pdh.NewProc("PdhGetFormattedCounterValue")
)

// pdhFmtCounterValueDouble is PDH_FMT_COUNTERVALUE read as a double.
type pdhFmtCounterValueDouble struct {
	CStatus uint32
	_       uint32
	Double  float64
}

type winSystem struct {
	cpu      busyRate
	netRx    counterRate
	netTx    counterRate
	diskQ    uintptr
	diskR    uintptr
	diskW    uintptr
	diskErr  string
	diskSeen int
}

func newSystemSource() systemSource {
	s := &winSystem{}
	if err := s.openDisk(); err != nil {
		s.diskErr = withDetail(ReasonReadFailed, err.Error())
	}
	return s
}

func (s *winSystem) openDisk() error {
	if err := procPdhOpenQueryW.Find(); err != nil {
		return err
	}
	if r, _, _ := procPdhOpenQueryW.Call(0, 0, uintptr(unsafe.Pointer(&s.diskQ))); r != 0 {
		return fmt.Errorf("PdhOpenQuery 0x%x", r)
	}
	for path, dst := range map[string]*uintptr{
		`\PhysicalDisk(_Total)\Disk Read Bytes/sec`:  &s.diskR,
		`\PhysicalDisk(_Total)\Disk Write Bytes/sec`: &s.diskW,
	} {
		p, _ := windows.UTF16PtrFromString(path)
		if r, _, _ := procPdhAddEnglishCounterW.Call(s.diskQ, uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(dst))); r != 0 {
			return fmt.Errorf("PdhAddEnglishCounter %s 0x%x", path, r)
		}
	}
	return nil
}

func filetimeTicks(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

func (s *winSystem) sample(at time.Time, totals map[string]float64, gpuErr string) SystemUsage {
	out := SystemUsage{GPU: busiestEngine(totals, gpuErr, totals != nil)}

	var idle, kernel, user windows.Filetime
	if r, _, err := procGetSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user))); r == 0 {
		out.CPU = missing(withDetail(ReasonReadFailed, "GetSystemTimes: "+err.Error()))
	} else {
		// kernel time includes idle time.
		total := filetimeTicks(kernel) + filetimeTicks(user)
		out.CPU = s.cpu.next(total-filetimeTicks(idle), total)
	}

	var st memoryStatusEx
	st.Length = uint32(unsafe.Sizeof(st))
	if r, _, err := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&st))); r == 0 {
		out.MemoryUsed = missing(withDetail(ReasonReadFailed, "GlobalMemoryStatusEx: "+err.Error()))
	} else {
		out.MemoryTotal = st.TotalPhys
		out.MemoryUsed = measured(float64(st.TotalPhys - st.AvailPhys))
	}

	out.DiskRead, out.DiskWrite = s.disk()
	rx, tx, err := hardwareInterfaceOctets()
	if err != nil {
		why := missing(withDetail(ReasonReadFailed, err.Error()))
		out.NetReceive, out.NetSend = why, why
	} else {
		out.NetReceive, out.NetSend = s.netRx.next(rx, at), s.netTx.next(tx, at)
	}
	return out
}

func (s *winSystem) disk() (Reading, Reading) {
	if s.diskErr != "" {
		return missing(s.diskErr), missing(s.diskErr)
	}
	if r, _, _ := procPdhCollectQueryData.Call(s.diskQ); r != 0 && r != pdhNoData {
		why := missing(withDetail(ReasonReadFailed, fmt.Sprintf("PdhCollectQueryData 0x%x", r)))
		return why, why
	}
	s.diskSeen++
	if s.diskSeen < 2 {
		return missing(ReasonWarmingUp), missing(ReasonWarmingUp)
	}
	read := func(counter uintptr) Reading {
		var v pdhFmtCounterValueDouble
		r, _, _ := procPdhGetFormattedCounterVal.Call(counter, pdhFmtDouble|pdhFmtNoCap100, 0, uintptr(unsafe.Pointer(&v)))
		if r != 0 || v.CStatus > 1 {
			return missing(withDetail(ReasonReadFailed, fmt.Sprintf("PdhGetFormattedCounterValue 0x%x/0x%x", r, v.CStatus)))
		}
		return measured(max(v.Double, 0))
	}
	return read(s.diskR), read(s.diskW)
}

const (
	ifFlagHardware = 0x01
	ifFlagFilter   = 0x02
	ifOperUp       = 1
)

// hardwareInterfaceOctets sums the bytes received / sent of the hardware interfaces that are up.
func hardwareInterfaceOctets() (rx, tx uint64, err error) {
	var table *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormal, &table); err != nil {
		return 0, 0, fmt.Errorf("GetIfTable2Ex: %w", err)
	}
	if table == nil {
		return 0, 0, errors.New("GetIfTable2Ex gave no table")
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))
	rows := unsafe.Slice(&table.Table[0], table.NumEntries)
	for i := range rows {
		r := &rows[i]
		if r.InterfaceAndOperStatusFlags&ifFlagHardware == 0 || r.InterfaceAndOperStatusFlags&ifFlagFilter != 0 ||
			r.OperStatus != ifOperUp || r.Type == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		rx += r.InOctets
		tx += r.OutOctets
	}
	return rx, tx, nil
}

// readCommandLine asks the process for its command line (NtQueryInformationProcess, ProcessCommandLineInformation:
// a UNICODE_STRING followed by its buffer). Needs PROCESS_QUERY_LIMITED_INFORMATION.
func readCommandLine(pid int) (string, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return "", fmt.Errorf("open process %d: %w", pid, errPermission)
		}
		return "", fmt.Errorf("open process %d: %w", pid, err)
	}
	defer windows.CloseHandle(h)
	buf := make([]byte, 4096)
	for attempt := 0; attempt < 3; attempt++ {
		var need uint32
		st := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, unsafe.Pointer(&buf[0]), uint32(len(buf)), &need)
		if st == nil {
			us := (*windows.NTUnicodeString)(unsafe.Pointer(&buf[0]))
			return us.String(), nil
		}
		if (errors.Is(st, windows.STATUS_INFO_LENGTH_MISMATCH) || errors.Is(st, windows.STATUS_BUFFER_TOO_SMALL) ||
			errors.Is(st, windows.STATUS_BUFFER_OVERFLOW)) && need > uint32(len(buf)) {
			buf = make([]byte, need)
			continue
		}
		if errors.Is(st, windows.STATUS_ACCESS_DENIED) {
			return "", fmt.Errorf("query process %d: %w", pid, errPermission)
		}
		return "", fmt.Errorf("query process %d: %w", pid, st)
	}
	return "", fmt.Errorf("query process %d: the command line kept growing", pid)
}
