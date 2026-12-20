//go:build !windows && !linux && !darwin

package procstat

import (
	"errors"
	"time"
)

type otherSystem struct{}

func newSystemSource() systemSource { return otherSystem{} }

func (otherSystem) sample(time.Time, map[string]float64, string) SystemUsage {
	none := missing(ReasonPlatform)
	return SystemUsage{CPU: none, MemoryUsed: none, GPU: none, DiskRead: none, DiskWrite: none, NetReceive: none, NetSend: none}
}

func readCommandLine(int) (string, error) { return "", errors.New(ReasonPlatform) }
