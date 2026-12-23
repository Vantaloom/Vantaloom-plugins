//go:build windows

package proc

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type conptyReadWriter struct {
	r         *os.File
	w         *os.File
	closeOnce sync.Once
}

func (c *conptyReadWriter) Read(p []byte) (int, error)  { return c.r.Read(p) }
func (c *conptyReadWriter) Write(p []byte) (int, error) { return c.w.Write(p) }
func (c *conptyReadWriter) Close() error {
	c.closeOnce.Do(func() {
		_ = c.w.Close()
		_ = c.r.Close()
	})
	return nil
}

func buildUTF16EnvBlock(env []string) (*uint16, error) {
	if len(env) == 0 {
		env = os.Environ()
	}
	var u16 []uint16
	for _, entry := range env {
		if strings.IndexByte(entry, 0) >= 0 || entry == "" {
			continue
		}
		u16 = append(u16, utf16.Encode([]rune(entry))...)
		u16 = append(u16, 0)
	}
	u16 = append(u16, 0)
	return &u16[0], nil
}

func startPTYPlatform(spec PTYSpec) (*ManagedPTY, error) {
	exePath, err := exec.LookPath(spec.Path)
	if err != nil {
		return nil, err
	}

	var ptyInRead, ptyInWrite windows.Handle
	if err := windows.CreatePipe(&ptyInRead, &ptyInWrite, nil, 0); err != nil {
		return nil, err
	}
	var ptyOutRead, ptyOutWrite windows.Handle
	if err := windows.CreatePipe(&ptyOutRead, &ptyOutWrite, nil, 0); err != nil {
		_ = windows.CloseHandle(ptyInRead)
		_ = windows.CloseHandle(ptyInWrite)
		return nil, err
	}

	size := windows.Coord{X: int16(spec.Cols), Y: int16(spec.Rows)}
	var hpc windows.Handle
	if err := windows.CreatePseudoConsole(size, ptyInRead, ptyOutWrite, 0, &hpc); err != nil {
		_ = windows.CloseHandle(ptyInRead)
		_ = windows.CloseHandle(ptyInWrite)
		_ = windows.CloseHandle(ptyOutRead)
		_ = windows.CloseHandle(ptyOutWrite)
		return nil, err
	}
	// ConPTY now duplicates/owns ptyInRead and ptyOutWrite; close child-side pipe ends in host!
	_ = windows.CloseHandle(ptyInRead)
	_ = windows.CloseHandle(ptyOutWrite)

	attrList, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		windows.ClosePseudoConsole(hpc)
		_ = windows.CloseHandle(ptyInWrite)
		_ = windows.CloseHandle(ptyOutRead)
		return nil, err
	}
	// PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE takes the HPCON value itself as lpValue (not a pointer to it). The handle
	// is reinterpreted bit-for-bit rather than converted from uintptr, which go vet rightly flags in general.
	if err := attrList.Update(
		windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE,
		*(*unsafe.Pointer)(unsafe.Pointer(&hpc)),
		unsafe.Sizeof(hpc),
	); err != nil {
		attrList.Delete()
		windows.ClosePseudoConsole(hpc)
		_ = windows.CloseHandle(ptyInWrite)
		_ = windows.CloseHandle(ptyOutRead)
		return nil, err
	}

	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		attrList.Delete()
		windows.ClosePseudoConsole(hpc)
		_ = windows.CloseHandle(ptyInWrite)
		_ = windows.CloseHandle(ptyOutRead)
		return nil, err
	}
	var jobInfo windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	jobInfo.BasicLimitInformation.LimitFlags =
		windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	_, _ = windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&jobInfo)),
		uint32(unsafe.Sizeof(jobInfo)),
	)

	var cmdLine strings.Builder
	cmdLine.WriteString(syscall.EscapeArg(exePath))
	for _, a := range spec.Args {
		cmdLine.WriteByte(' ')
		cmdLine.WriteString(syscall.EscapeArg(a))
	}
	cmdLinePtr, err := windows.UTF16PtrFromString(cmdLine.String())
	if err != nil {
		_ = windows.CloseHandle(job)
		attrList.Delete()
		windows.ClosePseudoConsole(hpc)
		_ = windows.CloseHandle(ptyInWrite)
		_ = windows.CloseHandle(ptyOutRead)
		return nil, err
	}

	var dirPtr *uint16
	if spec.Dir != "" {
		dirPtr, _ = windows.UTF16PtrFromString(spec.Dir)
	}
	envPtr, _ := buildUTF16EnvBlock(spec.Env)

	var siEx windows.StartupInfoEx
	siEx.StartupInfo.Cb = uint32(unsafe.Sizeof(siEx))
	// CRITICAL Win32 ConPTY rule: MUST set STARTF_USESTDHANDLES with NULL handles so child binds to ConPTY
	// instead of inheriting parent process's piped/console std handles!
	siEx.StartupInfo.Flags = windows.STARTF_USESTDHANDLES
	siEx.ProcThreadAttributeList = attrList.List()

	var pi windows.ProcessInformation
	createErr := windows.CreateProcess(
		nil,
		cmdLinePtr,
		nil,
		nil,
		false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT|windows.CREATE_SUSPENDED,
		envPtr,
		dirPtr,
		&siEx.StartupInfo,
		&pi,
	)
	attrList.Delete()
	if createErr != nil {
		_ = windows.CloseHandle(job)
		windows.ClosePseudoConsole(hpc)
		_ = windows.CloseHandle(ptyInWrite)
		_ = windows.CloseHandle(ptyOutRead)
		return nil, createErr
	}

	_ = windows.AssignProcessToJobObject(job, pi.Process)
	_, _ = windows.ResumeThread(pi.Thread)
	_ = windows.CloseHandle(pi.Thread)

	hostRW := &conptyReadWriter{
		r: os.NewFile(uintptr(ptyOutRead), "conpty-out"),
		w: os.NewFile(uintptr(ptyInWrite), "conpty-in"),
	}

	var resizeMu sync.Mutex
	closedHPC := false
	// jobMu keeps the job handle from being listed (MemberPIDs) once teardown has closed it.
	var jobMu sync.Mutex
	jobClosed := false

	teardown := func() error {
		resizeMu.Lock()
		if !closedHPC {
			closedHPC = true
			// Terminate job tree first so conhost.exe + shell exit cleanly without blocking ClosePseudoConsole!
			_ = windows.TerminateJobObject(job, 1)
			windows.ClosePseudoConsole(hpc)
		}
		resizeMu.Unlock()
		_ = hostRW.Close()
		jobMu.Lock()
		if !jobClosed {
			jobClosed = true
			_ = windows.CloseHandle(job)
		}
		jobMu.Unlock()
		return nil
	}

	return &ManagedPTY{
		pid:    int(pi.ProcessId),
		rw:     hostRW,
		doneCh: make(chan struct{}),
		resizeFn: func(cols, rows uint16) error {
			resizeMu.Lock()
			defer resizeMu.Unlock()
			if closedHPC {
				return nil
			}
			return windows.ResizePseudoConsole(hpc, windows.Coord{X: int16(cols), Y: int16(rows)})
		},
		waitFn: func() (int32, error) {
			defer windows.CloseHandle(pi.Process)
			_, wErr := windows.WaitForSingleObject(pi.Process, windows.INFINITE)
			var code uint32
			_ = windows.GetExitCodeProcess(pi.Process, &code)
			// Close ConPTY so any blocked Read(ptyOutRead) sees immediate EOF once the shell exits!
			resizeMu.Lock()
			if !closedHPC {
				closedHPC = true
				windows.ClosePseudoConsole(hpc)
			}
			resizeMu.Unlock()
			return int32(code), wErr
		},
		killFn: teardown,
		members: func() ([]int, error) {
			jobMu.Lock()
			defer jobMu.Unlock()
			if jobClosed {
				return nil, nil
			}
			return jobMemberPIDs(job)
		},
	}, nil
}

func startDetachedPlatform(spec Spec) (int, error) {
	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdout, cmd.Stderr = spec.Stdout, spec.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow: !spec.ShowWindow,
		CreationFlags: windows.CREATE_NO_WINDOW |
			windows.CREATE_UNICODE_ENVIRONMENT |
			windows.CREATE_NEW_PROCESS_GROUP |
			windows.DETACHED_PROCESS |
			windows.CREATE_BREAKAWAY_FROM_JOB,
	}
	if err := cmd.Start(); err != nil {
		// The job this process is in does not let programs leave it: a plugin without the grant, or Vantaloom itself
		// started by a program that keeps its children together.
		cmd2 := exec.Command(spec.Path, spec.Args...)
		cmd2.Dir = spec.Dir
		cmd2.Env = spec.Env
		cmd2.Stdout, cmd2.Stderr = spec.Stdout, spec.Stderr
		cmd2.SysProcAttr = &syscall.SysProcAttr{
			HideWindow: !spec.ShowWindow,
			CreationFlags: windows.CREATE_NO_WINDOW |
				windows.CREATE_UNICODE_ENVIRONMENT |
				windows.CREATE_NEW_PROCESS_GROUP |
				windows.DETACHED_PROCESS,
		}
		if err2 := cmd2.Start(); err2 != nil {
			return 0, err2
		}
		pid := cmd2.Process.Pid
		_ = cmd2.Process.Release()
		return pid, nil
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	return pid, nil
}
