package proc

import (
	"context"
	"io"
	"os"
	"sync"
)

// PTYSpec configures an interactive pseudo-terminal session (Win32 ConPTY on Windows, POSIX PTY/pipe on Unix).
type PTYSpec struct {
	Path string
	Args []string
	Dir  string
	Env  []string
	Cols uint16
	Rows uint16
}

// ManagedPTY wraps a live OS pseudo-console + child shell bound to a tree-kill JobObject / process group.
type ManagedPTY struct {
	pid      int
	rw       io.ReadWriteCloser
	resizeFn func(cols, rows uint16) error
	waitFn   func() (int32, error)
	killFn   func() error
	// members lists the tree's processes (Windows: the job's members; nil elsewhere).
	members   func() ([]int, error)
	doneCh    chan struct{}
	exitCode  int32
	waitErr   error
	closeOnce sync.Once
}

func (p *ManagedPTY) PID() int                    { return p.pid }
func (p *ManagedPTY) Read(b []byte) (int, error)  { return p.rw.Read(b) }
func (p *ManagedPTY) Write(b []byte) (int, error) { return p.rw.Write(b) }
func (p *ManagedPTY) Done() <-chan struct{}       { return p.doneCh }
func (p *ManagedPTY) ExitCode() int32             { <-p.doneCh; return p.exitCode }

// MemberPIDs is ManagedProcess.MemberPIDs for a terminal: the shell and everything it started, as the platform keeps
// them together (Windows: the job's members); nil, nil elsewhere and once the shell has exited.
func (p *ManagedPTY) MemberPIDs() ([]int, error) {
	if p.members == nil {
		return nil, nil
	}
	select {
	case <-p.doneCh:
		return nil, nil
	default:
	}
	return p.members()
}

func (p *ManagedPTY) Resize(cols, rows uint16) error {
	if cols == 0 {
		cols = 80
	}
	if rows == 0 {
		rows = 24
	}
	return p.resizeFn(cols, rows)
}

func (p *ManagedPTY) Close() error {
	var err error
	p.closeOnce.Do(func() {
		err = p.killFn()
	})
	<-p.doneCh
	return err
}

// StartPTY spawns an interactive pseudo-terminal process tree bound to `ctx`.
func StartPTY(ctx context.Context, spec PTYSpec) (*ManagedPTY, error) {
	if spec.Cols == 0 {
		spec.Cols = 80
	}
	if spec.Rows == 0 {
		spec.Rows = 24
	}
	pt, err := startPTYPlatform(spec)
	if err != nil {
		return nil, err
	}
	go func() {
		pt.exitCode, pt.waitErr = pt.waitFn()
		close(pt.doneCh)
		pt.closeOnce.Do(func() {
			_ = pt.killFn()
		})
	}()
	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				_ = pt.Close()
			case <-pt.doneCh:
			}
		}()
	}
	return pt, nil
}

// StartDetached launches a program that outlives this process, without flashing a console window. On Windows a plugin
// needs the "daemon" grant for that; without it the program ends with the plugin.
//
// It starts in the user's home directory unless spec.Dir says otherwise, never in this process's: a plugin runs in its
// own folder, and Windows does not let a folder be renamed or deleted while a program has it as its working directory.
func StartDetached(spec Spec) (int, error) {
	if spec.Dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return 0, err
		}
		spec.Dir = home
	}
	return startDetachedPlatform(spec)
}

type syntheticRW struct {
	r io.ReadCloser
	w io.WriteCloser
}

func (s *syntheticRW) Read(p []byte) (int, error)  { return s.r.Read(p) }
func (s *syntheticRW) Write(p []byte) (int, error) { return s.w.Write(p) }
func (s *syntheticRW) Close() error {
	_ = s.w.Close()
	return s.r.Close()
}

// NewSyntheticPTY wraps an in-memory duplex stream as a `*ManagedPTY` for deterministic 100+ MB/s flood tests.
func NewSyntheticPTY(outR io.ReadCloser, inW io.WriteCloser, onKill func()) *ManagedPTY {
	doneCh := make(chan struct{})
	var once sync.Once
	kill := func() error {
		once.Do(func() {
			if onKill != nil {
				onKill()
			}
			_ = inW.Close()
			_ = outR.Close()
			close(doneCh)
		})
		return nil
	}
	return &ManagedPTY{
		pid:      99999,
		rw:       &syntheticRW{r: outR, w: inW},
		doneCh:   doneCh,
		resizeFn: func(_, _ uint16) error { return nil },
		waitFn:   func() (int32, error) { <-doneCh; return 130, nil },
		killFn:   kill,
	}
}
