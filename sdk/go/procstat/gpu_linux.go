//go:build linux

package procstat

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
)

// linuxGPU reads DRM fdinfo of the watched processes (drm_fdinfo.go). A process holding the NVIDIA proprietary
// driver's devices gets no reading: that driver reports no per-process engine time, and nvidia-smi would need a
// subprocess and a second of sampling per read — beyond the sampling budget.
type linuxGPU struct {
	tracker drmTracker
}

func newGPUSource() (gpuSource, error) { return &linuxGPU{}, nil }

func (g *linuxGPU) sample(pids []int, at time.Time) (map[int]map[string]float64, map[int]string, error) {
	byPID := map[int][]drmClient{}
	problems := map[int]string{}
	for _, pid := range pids {
		base := "/proc/" + strconv.Itoa(pid)
		fds, err := os.ReadDir(base + "/fd")
		if err != nil {
			if errors.Is(err, fs.ErrPermission) {
				problems[pid] = ReasonAccessDenied
			}
			continue
		}
		for _, fd := range fds {
			target, err := os.Readlink(base + "/fd/" + fd.Name())
			if err != nil {
				continue
			}
			if strings.HasPrefix(target, "/dev/nvidia") {
				problems[pid] = ReasonGPUNvidia
				continue
			}
			if !strings.HasPrefix(target, "/dev/dri/") {
				continue
			}
			raw, err := os.ReadFile(base + "/fdinfo/" + fd.Name())
			if err != nil {
				continue
			}
			c, ok := parseDRMFdinfo(string(raw))
			if !ok {
				if problems[pid] == "" {
					problems[pid] = ReasonGPUNoEngineData
				}
				continue
			}
			byPID[pid] = append(byPID[pid], c)
		}
	}
	busy, reasons := g.tracker.update(at, byPID, problems)
	return busy, reasons, nil
}
