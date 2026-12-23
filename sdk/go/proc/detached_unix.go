//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

func startDetachedPlatform(spec Spec) (int, error) {
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir, cmd.Env = spec.Dir, spec.Env
	cmd.Stdout, cmd.Stderr = spec.Stdout, spec.Stderr
	// A session of its own, without Pdeathsig, outlives a kernel that is killed.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	// An ended child stays visible until its parent has asked for it.
	go func() { _ = cmd.Wait() }()
	return cmd.Process.Pid, nil
}
