//go:build linux || android

package proc

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	linuxTIOCSWINSZ = 0x5414
	linuxTIOCGPTN   = 0x80045430
	linuxTIOCSPTLCK = 0x40045431
)

type linuxWinsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

const linuxPTYWriteQuantum = 2048

type linuxPTYMaster struct {
	f         *os.File
	closed    atomic.Bool
	closeOnce sync.Once
}

func (m *linuxPTYMaster) Read(b []byte) (int, error) {
	n, err := m.f.Read(b)
	// On Linux/Android, when all slave descriptors close on /dev/pts/N, read(master) returns EIO.
	if err != nil && errors.Is(err, syscall.EIO) {
		return n, io.EOF
	}
	return n, err
}

func (m *linuxPTYMaster) Write(b []byte) (int, error) {
	total := 0
	var stallStart time.Time
	for total < len(b) {
		if m.closed.Load() {
			return total, os.ErrClosed
		}
		end := min(total+linuxPTYWriteQuantum, len(b))
		n, err := m.f.Write(b[total:end])
		if n > 0 {
			total += n
			stallStart = time.Time{}
		}
		if err == nil {
			continue
		}
		// On Linux non-blocking /dev/ptmx (epoll-registered by os.OpenFile), filling the kernel's 64 KiB
		// tty_buffer flip queue causes pty_write() to return 0 bytes, which Go's internal/poll.FD.Write
		// surfaces as io.ErrUnexpectedEOF (or EAGAIN). Pace briefly so flush_to_ldisc drains to the slave.
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) {
			if stallStart.IsZero() {
				stallStart = time.Now()
			} else if time.Since(stallStart) > 15*time.Second {
				return total, fmt.Errorf("linux pty master write stalled after %d/%d bytes: %w", total, len(b), err)
			}
			time.Sleep(time.Millisecond)
			continue
		}
		return total, err
	}
	return total, nil
}

func (m *linuxPTYMaster) Close() error {
	var err error
	m.closeOnce.Do(func() {
		m.closed.Store(true)
		err = m.f.Close()
	})
	return err
}

func setLinuxWinsize(fd uintptr, cols, rows uint16) error {
	ws := linuxWinsize{Row: rows, Col: cols}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, linuxTIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return errno
	}
	return nil
}

func openLinuxPTY(cols, rows uint16) (master *os.File, slave *os.File, err error) {
	ptmx, err := os.OpenFile("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}

	var unlock int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), linuxTIOCSPTLCK, uintptr(unsafe.Pointer(&unlock))); errno != 0 {
		_ = ptmx.Close()
		return nil, nil, fmt.Errorf("ioctl TIOCSPTLCK: %w", errno)
	}

	var ptyNum uint32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), linuxTIOCGPTN, uintptr(unsafe.Pointer(&ptyNum))); errno != 0 {
		_ = ptmx.Close()
		return nil, nil, fmt.Errorf("ioctl TIOCGPTN: %w", errno)
	}

	_ = setLinuxWinsize(ptmx.Fd(), cols, rows)

	slavePath := fmt.Sprintf("/dev/pts/%d", ptyNum)
	pts, err := os.OpenFile(slavePath, syscall.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = ptmx.Close()
		return nil, nil, fmt.Errorf("open %s: %w", slavePath, err)
	}
	return ptmx, pts, nil
}

func startPTYPlatform(spec PTYSpec) (*ManagedPTY, error) {
	master, slave, err := openLinuxPTY(spec.Cols, spec.Rows)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid:  true,
		Setctty: true,
		Ctty:    0,
	}

	if err := cmd.Start(); err != nil {
		_ = slave.Close()
		_ = master.Close()
		return nil, err
	}
	// Parent MUST close slave FD immediately so slave hangup surfaces cleanly on child exit.
	_ = slave.Close()

	pid := cmd.Process.Pid
	rw := &linuxPTYMaster{f: master}

	return &ManagedPTY{
		pid:    pid,
		rw:     rw,
		doneCh: make(chan struct{}),
		resizeFn: func(cols, rows uint16) error {
			return setLinuxWinsize(master.Fd(), cols, rows)
		},
		waitFn: func() (int32, error) {
			wErr := cmd.Wait()
			_ = rw.Close()
			if cmd.ProcessState != nil {
				return int32(cmd.ProcessState.ExitCode()), wErr
			}
			return 0, wErr
		},
		killFn: func() error {
			_ = rw.Close()
			return syscall.Kill(-pid, syscall.SIGKILL)
		},
	}, nil
}

func startDetachedPlatform(spec Spec) (int, error) {
	devNull, _ := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if devNull != nil {
		defer devNull.Close()
	}
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	if devNull != nil {
		cmd.Stdin = devNull
		cmd.Stdout = devNull
		cmd.Stderr = devNull
	}
	// Setsid without Pdeathsig ensures `vantaloom-pty` survives `vantaloom-kernel` SIGKILL (`D-10`).
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	// Reap exited children while this parent is running. Setsid still lets the child outlive it.
	go func() { _ = cmd.Wait() }()
	return pid, nil
}
