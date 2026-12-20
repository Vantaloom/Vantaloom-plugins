//go:build !windows && !linux && !darwin

package procstat

import (
	"errors"
	"runtime"
)

// Other systems: no collector yet; every sample fails with the reason, nothing is guessed.

type otherPlatform struct{}

func newPlatform() platform { return otherPlatform{} }

func newGPUSource() (gpuSource, error) { return nil, errors.New(ReasonPlatform) }

func (otherPlatform) list() ([]procEntry, error)   { return nil, errors.New(ReasonPlatform) }
func (otherPlatform) listsCPU() bool               { return false }
func (otherPlatform) processGroups() bool          { return true }
func (otherPlatform) measure(*procEntry)           {}
func (otherPlatform) diskUnavailable() string      { return ReasonPlatform }
func (otherPlatform) logicalCPUs() int             { return runtime.NumCPU() }
func (otherPlatform) totalMemory() (uint64, error) { return 0, errors.New(ReasonPlatform) }
