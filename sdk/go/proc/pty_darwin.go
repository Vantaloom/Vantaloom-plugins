//go:build darwin

package proc

import (
	"bytes"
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
	darwinTIOCPTYUNLK  = 0x20007452
	darwinTIOCPTYGNAME = 0x40807453
	darwinTIOCPTYGRANT = 0x20007454
	darwinTIOCSWINSZ   = 0x80087467
)

type darwinWinsize struct {
	Row    uint16
	Col    uint16
	Xpixel uint16
	Ypixel uint16
}

const darwinPTYWriteQuantum = 2048

type darwinPTYMaster struct {
	f         *os.File
	closed    atomic.Bool
	closeOnce sync.Once
}

func (m *darwinPTYMaster) Read(b []byte) (int, error) {
	n, err := m.f.Read(b)
	if err != nil && errors.Is(err, syscall.EIO) {
		return n, io.EOF
	}
	return n, err
}

func (m *darwinPTYMaster) Write(b []byte) (int, error) {
	total := 0
	var stallStart time.Time
	for total < len(b) {
		if m.closed.Load() {
			return total, os.ErrClosed
		}
		end := min(total+darwinPTYWriteQuantum, len(b))
		n, err := m.f.Write(b[total:end])
		if n > 0 {
			total += n
			stallStart = time.Time{}
		}
		if err == nil {
			continue
		}
		if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.EAGAIN) || errors.Is(err, syscall.EWOULDBLOCK) {
			if stallStart.IsZero() {
				stallStart = time.Now()
			} else if time.Since(stallStart) > 15*time.Second {
				return total, fmt.Errorf("darwin pty master write stalled after %d/%d bytes: %w", total, len(b), err)
			}
			time.Sleep(time.Millisecond)
			continue
		}
		return total, err
	}
	return total, nil
}

func (m *darwinPTYMaster) Close() error {
	var err error
	m.closeOnce.Do(func() {
		m.closed.Store(true)
		err = m.f.Close()
	})
	return err
}

func setDarwinWinsize(fd uintptr, cols, rows uint16) error {
	ws := darwinWinsize{Row: rows, Col: cols}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, darwinTIOCSWINSZ, uintptr(unsafe.Pointer(&ws)))
	if errno != 0 {
		return errno
	}
	return nil
}

func openDarwinPTY(cols, rows uint16) (master *os.File, slave *os.File, err error) {
	ptmx, err := os.OpenFile("/dev/ptmx", syscall.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open /dev/ptmx: %w", err)
	}

	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), darwinTIOCPTYGRANT, 0); errno != 0 {
		_ = ptmx.Close()
		return nil, nil, fmt.Errorf("ioctl TIOCPTYGRANT: %w", errno)
	}
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), darwinTIOCPTYUNLK, 0); errno != 0 {
		_ = ptmx.Close()
		return nil, nil, fmt.Errorf("ioctl TIOCPTYUNLK: %w", errno)
	}

	var nameBuf [128]byte
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), darwinTIOCPTYGNAME, uintptr(unsafe.Pointer(&nameBuf[0]))); errno != 0 {
		_ = ptmx.Close()
		return nil, nil, fmt.Errorf("ioctl TIOCPTYGNAME: %w", errno)
	}
	nulIdx := bytes.IndexByte(nameBuf[:], 0)
	if nulIdx <= 0 {
		_ = ptmx.Close()
		return nil, nil, errors.New("empty slave tty name from TIOCPTYGNAME")
	}
	slavePath := string(nameBuf[:nulIdx])

	_ = setDarwinWinsize(ptmx.Fd(), cols, rows)

	tty, err := os.OpenFile(slavePath, syscall.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		_ = ptmx.Close()
		return nil, nil, fmt.Errorf("open %s: %w", slavePath, err)
	}
	return ptmx, tty, nil
}

func startPTYPlatform(spec PTYSpec) (*ManagedPTY, error) {
	master, slave, err := openDarwinPTY(spec.Cols, spec.Rows)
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
	_ = slave.Close()

	pid := cmd.Process.Pid
	rw := &darwinPTYMaster{f: master}

	return &ManagedPTY{
		pid:    pid,
		rw:     rw,
		doneCh: make(chan struct{}),
		resizeFn: func(cols, rows uint16) error {
			return setDarwinWinsize(master.Fd(), cols, rows)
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
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	pid := cmd.Process.Pid
	// Reap exited children while this parent is running. Setsid still lets the child outlive it.
	go func() { _ = cmd.Wait() }()
	return pid, nil
}
