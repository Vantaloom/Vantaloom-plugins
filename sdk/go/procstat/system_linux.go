//go:build linux

package procstat

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Linux, whole machine: /proc/stat (CPU), /proc/meminfo (MemTotal − MemAvailable), amdgpu's gpu_busy_percent (GPU —
// the DRM fdinfo reading is per process and only for watched ones), /proc/diskstats over whole physical disks, and
// /proc/net/dev over physical interfaces (a bridge, veth or the loopback would count the same bytes twice).

type linuxSystem struct {
	cpu                  busyRate
	diskR, diskW, rx, tx counterRate
}

func newSystemSource() systemSource { return &linuxSystem{} }

// physical: the device has a backing device (/sys/block/<disk>/device, /sys/class/net/<if>/device).
func physical(class, name string) bool {
	if strings.ContainsAny(name, "/\x00") {
		return false
	}
	_, err := os.Stat(filepath.Join("/sys", class, name, "device"))
	return err == nil
}

func (s *linuxSystem) sample(at time.Time, _ map[string]float64, _ string) SystemUsage {
	out := SystemUsage{}
	if raw, err := os.ReadFile("/proc/stat"); err != nil {
		out.CPU = missing(withDetail(ReasonReadFailed, "/proc/stat"))
	} else if busy, total, ok := parseCPULine(string(raw)); !ok {
		out.CPU = missing(withDetail(ReasonReadFailed, "/proc/stat has no cpu line"))
	} else {
		out.CPU = s.cpu.next(busy, total)
	}

	if raw, err := os.ReadFile("/proc/meminfo"); err != nil {
		out.MemoryUsed = missing(withDetail(ReasonReadFailed, "/proc/meminfo"))
	} else if total, avail, ok := parseMeminfo(string(raw)); !ok {
		out.MemoryUsed = missing(withDetail(ReasonReadFailed, "/proc/meminfo has no MemTotal / MemAvailable"))
	} else {
		out.MemoryTotal = total
		out.MemoryUsed = measured(float64(total - min(avail, total)))
	}

	out.GPU = amdgpuBusy()

	if raw, err := os.ReadFile("/proc/diskstats"); err != nil {
		why := missing(withDetail(ReasonReadFailed, "/proc/diskstats"))
		out.DiskRead, out.DiskWrite = why, why
	} else {
		r, w := parseDiskstats(string(raw), func(name string) bool { return physical("block", name) })
		out.DiskRead, out.DiskWrite = s.diskR.next(r, at), s.diskW.next(w, at)
	}

	if raw, err := os.ReadFile("/proc/net/dev"); err != nil {
		why := missing(withDetail(ReasonReadFailed, "/proc/net/dev"))
		out.NetReceive, out.NetSend = why, why
	} else {
		rx, tx := parseNetDev(string(raw), func(name string) bool { return name != "lo" && physical("class/net", name) })
		out.NetReceive, out.NetSend = s.rx.next(rx, at), s.tx.next(tx, at)
	}
	return out
}

// amdgpuBusy is the busiest card's gpu_busy_percent (amdgpu exposes it; other drivers have no such counter).
func amdgpuBusy() Reading {
	files, _ := filepath.Glob("/sys/class/drm/card*/device/gpu_busy_percent")
	found := false
	busiest := 0.0
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
		if err != nil {
			continue
		}
		found = true
		busiest = max(busiest, v)
	}
	if !found {
		return missing(ReasonGPUNoSystemCounter)
	}
	return measured(clampPercent(busiest))
}

func readCommandLine(pid int) (string, error) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return "", err
	}
	return splitCmdline(raw), nil
}
