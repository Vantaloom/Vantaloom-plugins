//go:build darwin

package procstat

import (
	"encoding/binary"
	"fmt"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

// macOS whole-machine performance collector without cgo (`CGO_ENABLED=0`, L84 ⑤):
//   - CPU: Mach `host_statistics(mach_host_self(), HOST_CPU_LOAD_INFO)` via `libSystem.B.dylib`;
//   - MemoryUsed: Mach `host_statistics64(mach_host_self(), HOST_VM_INFO64)` matching Activity Monitor
//     (`(internal - purgeable + wire + compressor) * pageSize`), with `vm.*` sysctl fallback;
//   - DiskRead / DiskWrite: IOKit `IOBlockStorageDriver` `"Statistics"` (`"Bytes (Read)"` / `"Bytes (Write)"`);
//   - NetReceive / NetSend: routing socket `NET_RT_IFLIST2` 64-bit `unix.IfMsghdr2` interface counters;
//   - GPU: `missing(ReasonGPUNoAPI)` (macOS exposes no unprivileged public GPU busy counter).

const (
	machHostCPULoadInfo      = 3
	machHostCPULoadInfoCount = 4
	machHostVMInfo64         = 4
	machHostVMInfo64Count    = 38 // sizeof(vm_statistics64_data_t) / sizeof(integer_t) = 152 / 4

	cfStringEncodingUTF8 = 0x08000100
	cfNumberSInt64Type   = 4
)

// machVMStatistics64 mirrors XNU `<mach/vm_statistics.h>` `struct vm_statistics64` (152 bytes).
type machVMStatistics64 struct {
	FreeCount                          uint32
	ActiveCount                        uint32
	InactiveCount                      uint32
	WireCount                          uint32
	ZeroFillCount                      uint64
	Reactivations                      uint64
	Pageins                            uint64
	Pageouts                           uint64
	Faults                             uint64
	CowFaults                          uint64
	Lookups                            uint64
	Hits                               uint64
	Purges                             uint64
	PurgeableCount                     uint32
	SpeculativeCount                   uint32
	Decompressions                     uint64
	Compressions                       uint64
	Swapins                            uint64
	Swapouts                           uint64
	CompressorPageCount                uint32
	ThrottledCount                     uint32
	ExternalPageCount                  uint32
	InternalPageCount                  uint32
	TotalUncompressedPagesInCompressor uint64
}

type darwinMachBindings struct {
	once sync.Once
	err  error

	machHostSelf     func() uint32
	hostStatistics   func(host uint32, flavor int32, info uintptr, count *uint32) int32
	hostStatistics64 func(host uint32, flavor int32, info uintptr, count *uint32) int32
}

var machLib darwinMachBindings

func (m *darwinMachBindings) init() error {
	m.once.Do(func() {
		lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			m.err = err
			return
		}
		purego.RegisterLibFunc(&m.machHostSelf, lib, "mach_host_self")
		purego.RegisterLibFunc(&m.hostStatistics, lib, "host_statistics")
		purego.RegisterLibFunc(&m.hostStatistics64, lib, "host_statistics64")
	})
	return m.err
}

type darwinIOKitBindings struct {
	once sync.Once
	err  error

	ioMasterPort                 func(bootstrapPort uint32, masterPort *uint32) int32
	ioServiceMatching            func(name *byte) uintptr
	ioServiceGetMatchingServices func(masterPort uint32, matching uintptr, existing *uint32) int32
	ioIteratorNext               func(iterator uint32) uint32
	ioObjectRelease              func(object uint32) int32
	ioRegistryEntryCreateCFProps func(entry uint32, properties *uintptr, allocator uintptr, options uint32) int32
	cfStringCreateWithCString    func(alloc uintptr, cStr *byte, encoding uint32) uintptr
	cfDictionaryGetValue         func(theDict uintptr, key uintptr) uintptr
	cfNumberGetValue             func(number uintptr, theType int64, valuePtr unsafe.Pointer) bool
	cfRelease                    func(cf uintptr)

	keyStatistics uintptr
	keyBytesRead  uintptr
	keyBytesWrite uintptr
}

var iokitLib darwinIOKitBindings

func cStringBytes(s string) *byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return &b[0]
}

func (io *darwinIOKitBindings) init() error {
	io.once.Do(func() {
		iokit, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			io.err = err
			return
		}
		cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			io.err = err
			return
		}
		if sym, sErr := purego.Dlsym(iokit, "IOMainPort"); sErr == nil && sym != 0 {
			purego.RegisterFunc(&io.ioMasterPort, sym)
		} else {
			purego.RegisterLibFunc(&io.ioMasterPort, iokit, "IOMasterPort")
		}
		purego.RegisterLibFunc(&io.ioServiceMatching, iokit, "IOServiceMatching")
		purego.RegisterLibFunc(&io.ioServiceGetMatchingServices, iokit, "IOServiceGetMatchingServices")
		purego.RegisterLibFunc(&io.ioIteratorNext, iokit, "IOIteratorNext")
		purego.RegisterLibFunc(&io.ioObjectRelease, iokit, "IOObjectRelease")
		purego.RegisterLibFunc(&io.ioRegistryEntryCreateCFProps, iokit, "IORegistryEntryCreateCFProperties")

		purego.RegisterLibFunc(&io.cfStringCreateWithCString, cf, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&io.cfDictionaryGetValue, cf, "CFDictionaryGetValue")
		purego.RegisterLibFunc(&io.cfNumberGetValue, cf, "CFNumberGetValue")
		purego.RegisterLibFunc(&io.cfRelease, cf, "CFRelease")

		io.keyStatistics = io.cfStringCreateWithCString(0, cStringBytes("Statistics"), cfStringEncodingUTF8)
		io.keyBytesRead = io.cfStringCreateWithCString(0, cStringBytes("Bytes (Read)"), cfStringEncodingUTF8)
		io.keyBytesWrite = io.cfStringCreateWithCString(0, cStringBytes("Bytes (Write)"), cfStringEncodingUTF8)
		if io.keyStatistics == 0 || io.keyBytesRead == 0 || io.keyBytesWrite == 0 {
			io.err = fmt.Errorf("create CoreFoundation IOKit dictionary keys failed")
		}
	})
	return io.err
}

type darwinSystem struct {
	cpu       busyRate
	diskRead  counterRate
	diskWrite counterRate
	netRx     counterRate
	netTx     counterRate
}

func newSystemSource() systemSource { return &darwinSystem{} }

func (s *darwinSystem) sample(at time.Time, _ map[string]float64, _ string) SystemUsage {
	total, _ := unix.SysctlUint64("hw.memsize")
	diskR, diskW := s.sampleDisk(at)
	netRx, netTx := s.sampleNet(at)
	return SystemUsage{
		CPU:         s.sampleCPU(),
		MemoryUsed:  sampleDarwinMemoryUsed(total),
		MemoryTotal: total,
		GPU:         missing(ReasonGPUNoAPI),
		DiskRead:    diskR,
		DiskWrite:   diskW,
		NetReceive:  netRx,
		NetSend:     netTx,
	}
}

func (s *darwinSystem) sampleCPU() Reading {
	if err := machLib.init(); err != nil {
		return missing(withDetail(ReasonReadFailed, err.Error()))
	}
	var ticks [machHostCPULoadInfoCount]uint32
	count := uint32(machHostCPULoadInfoCount)
	kr := machLib.hostStatistics(machLib.machHostSelf(), machHostCPULoadInfo, uintptr(unsafe.Pointer(&ticks[0])), &count)
	if kr != 0 {
		return missing(withDetail(ReasonReadFailed, fmt.Sprintf("host_statistics(HOST_CPU_LOAD_INFO)=%d", kr)))
	}
	// CPU_STATE_USER=0, CPU_STATE_SYSTEM=1, CPU_STATE_IDLE=2, CPU_STATE_NICE=3
	busy := uint64(ticks[0]) + uint64(ticks[1]) + uint64(ticks[3])
	total := busy + uint64(ticks[2])
	return s.cpu.next(busy, total)
}

func sampleDarwinMemoryUsed(totalBytes uint64) Reading {
	pageSize, err := unix.SysctlUint64("hw.pagesize")
	if err != nil || pageSize == 0 {
		pageSize = uint64(unix.Getpagesize())
	}
	if pageSize == 0 {
		return missing(withDetail(ReasonReadFailed, "hw.pagesize=0"))
	}
	if err := machLib.init(); err == nil {
		var vm machVMStatistics64
		count := uint32(machHostVMInfo64Count)
		kr := machLib.hostStatistics64(machLib.machHostSelf(), machHostVMInfo64, uintptr(unsafe.Pointer(&vm)), &count)
		if kr == 0 {
			used := computeDarwinMemoryUsed(
				pageSize,
				totalBytes,
				uint64(vm.InternalPageCount),
				uint64(vm.PurgeableCount),
				uint64(vm.WireCount),
				uint64(vm.CompressorPageCount),
			)
			return measured(float64(used))
		}
	}
	// Fallback to BSD VM sysctls if Mach host_statistics64 fails.
	internalPages, err1 := unix.SysctlUint32("vm.page_pageable_internal_count")
	purgeablePages, err2 := unix.SysctlUint32("vm.page_purgeable_count")
	compBytes, err3 := unix.SysctlUint64("vm.compressor_bytes_used")
	if err1 != nil || err2 != nil || err3 != nil {
		return missing(withDetail(ReasonReadFailed, "vm sysctl unavailable"))
	}
	used := computeDarwinMemoryUsed(pageSize, totalBytes, uint64(internalPages), uint64(purgeablePages), 0, 0) + compBytes
	if totalBytes > 0 && used > totalBytes {
		used = totalBytes
	}
	return measured(float64(used))
}

func (s *darwinSystem) sampleDisk(at time.Time) (Reading, Reading) {
	if err := iokitLib.init(); err != nil {
		why := missing(withDetail(ReasonReadFailed, err.Error()))
		return why, why
	}
	var mainPort uint32
	if kr := iokitLib.ioMasterPort(0, &mainPort); kr != 0 {
		why := missing(withDetail(ReasonReadFailed, fmt.Sprintf("IOMainPort=%d", kr)))
		return why, why
	}
	matching := iokitLib.ioServiceMatching(cStringBytes("IOBlockStorageDriver"))
	if matching == 0 {
		why := missing(withDetail(ReasonReadFailed, "IOServiceMatching(IOBlockStorageDriver)=nil"))
		return why, why
	}
	var iter uint32
	// IOServiceGetMatchingServices consumes `matching` reference automatically.
	if kr := iokitLib.ioServiceGetMatchingServices(mainPort, matching, &iter); kr != 0 {
		why := missing(withDetail(ReasonReadFailed, fmt.Sprintf("IOServiceGetMatchingServices=%d", kr)))
		return why, why
	}
	defer iokitLib.ioObjectRelease(iter)

	var totalRead, totalWrite uint64
	for {
		drive := iokitLib.ioIteratorNext(iter)
		if drive == 0 {
			break
		}
		var props uintptr
		if kr := iokitLib.ioRegistryEntryCreateCFProps(drive, &props, 0, 0); kr == 0 && props != 0 {
			if stats := iokitLib.cfDictionaryGetValue(props, iokitLib.keyStatistics); stats != 0 {
				var rVal, wVal int64
				if numR := iokitLib.cfDictionaryGetValue(stats, iokitLib.keyBytesRead); numR != 0 {
					if iokitLib.cfNumberGetValue(numR, cfNumberSInt64Type, unsafe.Pointer(&rVal)) && rVal > 0 {
						totalRead += uint64(rVal)
					}
				}
				if numW := iokitLib.cfDictionaryGetValue(stats, iokitLib.keyBytesWrite); numW != 0 {
					if iokitLib.cfNumberGetValue(numW, cfNumberSInt64Type, unsafe.Pointer(&wVal)) && wVal > 0 {
						totalWrite += uint64(wVal)
					}
				}
			}
			iokitLib.cfRelease(props)
		}
		iokitLib.ioObjectRelease(drive)
	}
	return s.diskRead.next(totalRead, at), s.diskWrite.next(totalWrite, at)
}

func (s *darwinSystem) sampleNet(at time.Time) (Reading, Reading) {
	rib, err := route.FetchRIB(unix.AF_UNSPEC, unix.NET_RT_IFLIST2, 0)
	if err != nil {
		why := missing(withDetail(ReasonReadFailed, err.Error()))
		return why, why
	}
	rx, tx, ok := parseDarwinIfList2(rib)
	if !ok {
		why := missing(withDetail(ReasonReadFailed, "NET_RT_IFLIST2 empty"))
		return why, why
	}
	return s.netRx.next(rx, at), s.netTx.next(tx, at)
}

func parseDarwinIfList2(rib []byte) (rx, tx uint64, ok bool) {
	hdrSize := int(unsafe.Sizeof(unix.IfMsghdr2{}))
	seen := false
	for len(rib) >= 4 {
		msgLen := int(binary.LittleEndian.Uint16(rib[:2]))
		if msgLen < 4 || msgLen > len(rib) {
			break
		}
		if rib[3] == unix.RTM_IFINFO2 && msgLen >= hdrSize {
			var hdr unix.IfMsghdr2
			copy(unsafe.Slice((*byte)(unsafe.Pointer(&hdr)), hdrSize), rib[:hdrSize])
			seen = true
			if hdr.Flags&unix.IFF_LOOPBACK == 0 {
				rx += hdr.Data.Ibytes
				tx += hdr.Data.Obytes
			}
		}
		rib = rib[msgLen:]
	}
	return rx, tx, seen
}

func readCommandLine(pid int) (string, error) {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return "", err
	}
	text, ok := parseProcArgs2(raw)
	if !ok {
		return "", errUnreadableArgs
	}
	return text, nil
}
