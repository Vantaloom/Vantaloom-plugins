package procstat

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// Parsers for Linux /proc files, kept free of build tags so they are tested on every platform.

// userHZ is the unit of the times in /proc/<pid>/stat (USER_HZ, 100 on every architecture Linux exports it for).
const userHZ = 100

// parseProcStat reads "pid (comm) state ppid pgrp session tty tpgid flags minflt cminflt majflt cmajflt utime stime
// cutime cstime priority nice threads itrealvalue starttime …"; comm may hold spaces and parentheses.
func parseProcStat(pid int, raw []byte) (procEntry, bool) {
	i := bytes.LastIndexByte(raw, ')')
	if i < 0 {
		return procEntry{}, false
	}
	f := strings.Fields(string(raw[i+1:]))
	if len(f) < 20 {
		return procEntry{}, false
	}
	ppid, _ := strconv.Atoi(f[1])
	pgrp, _ := strconv.Atoi(f[2])
	utime, err1 := strconv.ParseUint(f[11], 10, 64)
	stime, err2 := strconv.ParseUint(f[12], 10, 64)
	start, _ := strconv.ParseInt(f[19], 10, 64)
	e := procEntry{PID: pid, PPID: ppid, PGID: pgrp, StartKey: start}
	if err1 == nil && err2 == nil {
		e.CPU = time.Duration(utime+stime) * time.Second / userHZ
		e.HasCPU = true
	}
	return e, true
}

// parseSmapsRollup sums Private_Clean and Private_Dirty (kB) into bytes.
func parseSmapsRollup(r io.Reader) (uint64, error) {
	sc := bufio.NewScanner(r)
	var kb uint64
	seen := 0
	for sc.Scan() {
		line := sc.Text()
		for _, key := range []string{"Private_Clean:", "Private_Dirty:"} {
			if rest, ok := strings.CutPrefix(line, key); ok {
				fields := strings.Fields(rest)
				if len(fields) == 0 {
					continue
				}
				v, err := strconv.ParseUint(fields[0], 10, 64)
				if err != nil {
					return 0, fmt.Errorf("parse %s %q", key, rest)
				}
				kb += v
				seen++
			}
		}
	}
	if err := sc.Err(); err != nil {
		return 0, err
	}
	if seen == 0 {
		return 0, errors.New("smaps_rollup has no Private_* lines")
	}
	return kb * 1024, nil
}

// parseProcStatName is the comm field of /proc/<pid>/stat (between the first "(" and the last ")").
func parseProcStatName(raw []byte) string {
	i := bytes.IndexByte(raw, '(')
	j := bytes.LastIndexByte(raw, ')')
	if i < 0 || j <= i {
		return ""
	}
	return string(raw[i+1 : j])
}

// parseProcIO reads read_bytes + write_bytes of /proc/<pid>/io (bytes that reached the storage layer).
func parseProcIO(raw string) (uint64, error) {
	var total uint64
	seen := 0
	for _, line := range strings.Split(raw, "\n") {
		for _, key := range []string{"read_bytes:", "write_bytes:"} {
			if rest, ok := strings.CutPrefix(line, key); ok {
				v, err := strconv.ParseUint(strings.TrimSpace(rest), 10, 64)
				if err != nil {
					return 0, fmt.Errorf("parse %s %q", key, rest)
				}
				total += v
				seen++
			}
		}
	}
	if seen != 2 {
		return 0, errors.New("io has no read_bytes / write_bytes")
	}
	return total, nil
}

// parseCPULine reads the aggregate "cpu " line of /proc/stat: busy = everything but idle and iowait.
func parseCPULine(raw string) (busy, total uint64, ok bool) {
	for _, line := range strings.Split(raw, "\n") {
		rest, found := strings.CutPrefix(line, "cpu ")
		if !found {
			continue
		}
		f := strings.Fields(rest)
		if len(f) < 4 {
			return 0, 0, false
		}
		var vals []uint64
		for _, x := range f[:min(len(f), 8)] { // user nice system idle iowait irq softirq steal (guest is inside user)
			v, err := strconv.ParseUint(x, 10, 64)
			if err != nil {
				return 0, 0, false
			}
			vals = append(vals, v)
		}
		for i, v := range vals {
			total += v
			if i != 3 && i != 4 {
				busy += v
			}
		}
		return busy, total, true
	}
	return 0, 0, false
}

// parseMeminfo reads MemTotal and MemAvailable (bytes).
func parseMeminfo(raw string) (total, available uint64, ok bool) {
	var haveTotal, haveAvail bool
	for _, line := range strings.Split(raw, "\n") {
		key, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		f := strings.Fields(rest)
		if len(f) == 0 {
			continue
		}
		v, err := strconv.ParseUint(f[0], 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "MemTotal":
			total, haveTotal = v*1024, true
		case "MemAvailable":
			available, haveAvail = v*1024, true
		}
	}
	return total, available, haveTotal && haveAvail
}

// parseDiskstats sums sectors read / written (×512 bytes) of the devices isDisk keeps (whole physical disks: a
// partition or a device-mapper volume would count the same bytes twice).
func parseDiskstats(raw string, isDisk func(name string) bool) (read, written uint64) {
	for _, line := range strings.Split(raw, "\n") {
		f := strings.Fields(line)
		if len(f) < 10 || !isDisk(f[2]) {
			continue
		}
		r, err1 := strconv.ParseUint(f[5], 10, 64)
		w, err2 := strconv.ParseUint(f[9], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		read += r * 512
		written += w * 512
	}
	return read, written
}

// parseNetDev sums received / sent bytes of the interfaces keep accepts (/proc/net/dev).
func parseNetDev(raw string, keep func(name string) bool) (rx, tx uint64) {
	for _, line := range strings.Split(raw, "\n") {
		name, rest, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		name = strings.TrimSpace(name)
		f := strings.Fields(rest)
		if len(f) < 9 || !keep(name) {
			continue
		}
		r, err1 := strconv.ParseUint(f[0], 10, 64)
		t, err2 := strconv.ParseUint(f[8], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		rx += r
		tx += t
	}
	return rx, tx
}

// splitCmdline turns /proc/<pid>/cmdline (NUL-separated, NUL-terminated) into a shown command line.
func splitCmdline(raw []byte) string {
	raw = bytes.TrimRight(raw, "\x00")
	if len(raw) == 0 {
		return ""
	}
	return joinArgs(strings.Split(string(raw), "\x00"))
}

// parseProcArgs2 reads macOS kern.procargs2: argc (int32, little endian), the executable path, NUL padding, then argc
// NUL-terminated arguments.
func parseProcArgs2(raw []byte) (string, bool) {
	if len(raw) < 4 {
		return "", false
	}
	argc := int(uint32(raw[0]) | uint32(raw[1])<<8 | uint32(raw[2])<<16 | uint32(raw[3])<<24)
	rest := raw[4:]
	i := bytes.IndexByte(rest, 0)
	if i < 0 {
		return "", false
	}
	rest = rest[i:]
	for len(rest) > 0 && rest[0] == 0 {
		rest = rest[1:]
	}
	args := make([]string, 0, argc)
	for len(args) < argc && len(rest) > 0 {
		j := bytes.IndexByte(rest, 0)
		if j < 0 {
			args = append(args, string(rest))
			break
		}
		args = append(args, string(rest[:j]))
		rest = rest[j+1:]
	}
	if len(args) == 0 {
		return "", false
	}
	return joinArgs(args), true
}

// parseLinuxExeLinkName extracts the full executable basename from `/proc/<pid>/exe`'s readlink target,
// stripping any kernel-appended `" (deleted)"` suffix when the on-disk binary was replaced after launch (L84 ③).
func parseLinuxExeLinkName(target string) string {
	s := strings.TrimSpace(target)
	s = strings.TrimSuffix(s, " (deleted)")
	s = strings.TrimRight(s, "/")
	if s == "" {
		return ""
	}
	if idx := strings.LastIndexByte(s, '/'); idx >= 0 {
		return strings.TrimSpace(s[idx+1:])
	}
	return s
}

// parseCmdlineExeName extracts the executable basename from `argv[0]` of `/proc/<pid>/cmdline` (NUL-delimited).
func parseCmdlineExeName(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	end := bytes.IndexByte(raw, 0)
	var arg0 string
	if end >= 0 {
		arg0 = string(raw[:end])
	} else {
		arg0 = string(raw)
	}
	arg0 = strings.TrimSpace(arg0)
	if arg0 == "" {
		return ""
	}
	if idx := strings.LastIndexByte(arg0, '/'); idx >= 0 {
		return strings.TrimSpace(arg0[idx+1:])
	}
	if strings.HasPrefix(arg0, "-") && len(arg0) > 1 {
		return arg0[1:]
	}
	return arg0
}

// parseProcArgs2ExecName extracts the full untruncated executable basename from macOS `kern.procargs2`
// (4-byte little-endian `argc` followed immediately by the NUL-terminated executable path), avoiding `p_comm`'s
// 16-byte `MAXCOMLEN` truncation (L84 ③).
func parseProcArgs2ExecName(raw []byte) string {
	if len(raw) < 5 {
		return ""
	}
	rest := raw[4:]
	i := bytes.IndexByte(rest, 0)
	if i <= 0 {
		return ""
	}
	execPath := strings.TrimRight(strings.TrimSpace(string(rest[:i])), "/")
	if execPath == "" {
		return ""
	}
	if idx := strings.LastIndexByte(execPath, '/'); idx >= 0 {
		return strings.TrimSpace(execPath[idx+1:])
	}
	return execPath
}

// computeDarwinMemoryUsed follows Activity Monitor's exact "Memory Used" definition on macOS (L84 ⑤):
// App Memory (internal - purgeable) + Wired Memory + Compressed Memory, clamped to total physical memory when known.
func computeDarwinMemoryUsed(pageSize, totalBytes, internalPages, purgeablePages, wirePages, compressorPages uint64) uint64 {
	var appPages uint64
	if internalPages > purgeablePages {
		appPages = internalPages - purgeablePages
	}
	used := (appPages + wirePages + compressorPages) * pageSize
	if totalBytes > 0 && used > totalBytes {
		return totalBytes
	}
	return used
}
