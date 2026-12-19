//go:build !windows && !linux && !android

package proc

import (
	"os"
	"os/exec"
	"syscall"
)

// parentDeathWatchdogScript gives macOS/BSD kernel-enforced parent-death reaping equivalent to
// Linux's `PR_SET_PDEATHSIG` and Windows's `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`:
//   - FD 3 is the read end of an `O_CLOEXEC` pipe whose write end lives exclusively in the parent Go process.
//   - A tiny background subshell records its own PID (`me`), closes stdio, blocks on FD 3 EOF, and upon parent
//     exit (even via `kill -9` or `t.Fatal`) kills all sibling child processes/groups of `$$` before atomically
//     killing `-$$` via the shell builtin `kill`.
//   - The main shell closes FD 3 and `exec`s `spec.Path` in-place, preserving exact PID, PGID, stdio, and exit status.
const parentDeathWatchdogScript = `(exec </dev/null >/dev/null 2>&1; me=$(/bin/sh -c 'echo $PPID'); IFS= read -r _ <&3 || true; for c in $(/usr/bin/pgrep -P $$ 2>/dev/null); do [ "$c" != "$me" ] && kill -9 "$c" "-$c" 2>/dev/null; done; kill -9 -$$ 2>/dev/null) &
exec 3<&-
exec "$0" ${1+"$@"}`

func startPlatform(spec Spec) (*ManagedProcess, error) {
	rPipe, wPipe, err := os.Pipe()
	if err != nil {
		return nil, err
	}

	shArgs := make([]string, 0, 3+len(spec.Args))
	shArgs = append(shArgs, "-c", parentDeathWatchdogScript, spec.Path)
	shArgs = append(shArgs, spec.Args...)

	cmd := exec.Command("/bin/sh", shArgs...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdin = spec.Stdin
	cmd.Stdout = spec.Stdout
	cmd.Stderr = spec.Stderr
	cmd.ExtraFiles = []*os.File{rPipe} // inherited as FD 3 in child
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}

	if err := cmd.Start(); err != nil {
		_ = rPipe.Close()
		_ = wPipe.Close()
		return nil, err
	}
	// Close child's read end in parent immediately so ONLY the child's watchdog holds FD 3 open.
	_ = rPipe.Close()

	pid := cmd.Process.Pid
	return &ManagedProcess{
		pid:    pid,
		doneCh: make(chan struct{}),
		waitFn: cmd.Wait,
		termFn: func() error {
			return syscall.Kill(-pid, syscall.SIGTERM)
		},
		killTree: func() error {
			_ = wPipe.Close()
			return syscall.Kill(-pid, syscall.SIGKILL)
		},
	}, nil
}
