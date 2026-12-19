//go:build linux || android

package proc

import (
	"os/exec"
	"syscall"
)

func startPlatform(spec Spec) (*ManagedProcess, error) {
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdin = spec.Stdin
	cmd.Stdout = spec.Stdout
	cmd.Stderr = spec.Stderr
	// Pdeathsig(SIGKILL) guarantees Linux/Android kernel-enforced orphan cleanup even if parent dies via SIGKILL,
	// matching Windows JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE semantics.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid:   true,
		Pdeathsig: syscall.SIGKILL,
	}

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	pid := cmd.Process.Pid
	return &ManagedProcess{
		pid:    pid,
		doneCh: make(chan struct{}),
		waitFn: cmd.Wait,
		termFn: func() error {
			return syscall.Kill(-pid, syscall.SIGTERM)
		},
		killTree: func() error {
			return syscall.Kill(-pid, syscall.SIGKILL)
		},
	}, nil
}
