//go:build !windows && !linux && !android && !darwin

package proc

import (
	"io"
	"os/exec"
	"sync"
	"syscall"
)

type pipePTYRW struct {
	r         io.ReadCloser
	w         io.WriteCloser
	closeOnce sync.Once
}

func (p *pipePTYRW) Read(b []byte) (int, error)  { return p.r.Read(b) }
func (p *pipePTYRW) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *pipePTYRW) Close() error {
	p.closeOnce.Do(func() {
		_ = p.w.Close()
		_ = p.r.Close()
	})
	return nil
}

func startPTYPlatform(spec PTYSpec) (*ManagedPTY, error) {
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdin = inR
	cmd.Stdout = outW
	cmd.Stderr = outW
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		_ = inR.Close()
		_ = inW.Close()
		_ = outR.Close()
		_ = outW.Close()
		return nil, err
	}
	pid := cmd.Process.Pid
	rw := &pipePTYRW{r: outR, w: inW}

	return &ManagedPTY{
		pid:    pid,
		rw:     rw,
		doneCh: make(chan struct{}),
		resizeFn: func(_, _ uint16) error {
			return nil
		},
		waitFn: func() (int32, error) {
			err := cmd.Wait()
			_ = outW.Close()
			_ = inR.Close()
			if cmd.ProcessState != nil {
				return int32(cmd.ProcessState.ExitCode()), err
			}
			return 0, err
		},
		killFn: func() error {
			_ = rw.Close()
			return syscall.Kill(-pid, syscall.SIGKILL)
		},
	}, nil
}

func startDetachedPlatform(spec Spec) (int, error) {
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	// Reap exited children while this parent is running. Setsid still lets the child outlive it.
	go func() { _ = cmd.Wait() }()
	return pid, nil
}
