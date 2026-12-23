package mirrors

import (
	"sync/atomic"
	"time"
)

// SwitchAfter is how long a source may send nothing while there are others to try.
const SwitchAfter = 10 * time.Second

// Patience ends a download from a source that sends nothing, for the next source to be tried.
type Patience struct {
	timer   *time.Timer
	after   time.Duration
	over    atomic.Bool
	waiting bool
	done    int64
}

// NewPatience calls leave once the source has sent nothing for that long.
func NewPatience(after time.Duration, leave func()) *Patience {
	p := &Patience{after: after}
	p.timer = time.AfterFunc(after, func() { p.over.Store(true); leave() })
	return p
}

// Saw takes note of how far the download is. waiting: it is up to the source to send more, so it is not queued, paused
// or being checked.
func (p *Patience) Saw(done int64, waiting bool) {
	switch {
	case !waiting:
		p.timer.Stop()
	case done != p.done || !p.waiting:
		p.timer.Reset(p.after)
	}
	p.done, p.waiting = done, waiting
}

// Over: it was left because the source sent nothing.
func (p *Patience) Over() bool { return p.over.Load() }

func (p *Patience) Stop() { p.timer.Stop() }
