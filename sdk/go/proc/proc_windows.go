//go:build windows

package proc

import (
	"os/exec"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procNtResumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

func startPlatform(spec Spec) (*ManagedProcess, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}

	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limitFlags := uint32(windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE)
	if spec.AllowBreakaway {
		limitFlags |= windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	}
	info.BasicLimitInformation.LimitFlags = limitFlags

	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}

	cmd := exec.Command(spec.Path, spec.Args...)
	cmd.Dir = spec.Dir
	cmd.Env = spec.Env
	cmd.Stdin = spec.Stdin
	cmd.Stdout = spec.Stdout
	cmd.Stderr = spec.Stderr
	console := uint32(windows.CREATE_NO_WINDOW)
	if spec.NoConsole {
		console = windows.DETACHED_PROCESS
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: console | windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_SUSPENDED,
	}

	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}

	// Assign suspended process into JobObject BEFORE resuming it via O(1) NtResumeProcess (1 syscall vs 10k Thread32Next syscalls!)
	procHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME|windows.SYNCHRONIZE,
		false,
		uint32(cmd.Process.Pid),
	)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = windows.CloseHandle(job)
		return nil, err
	}

	assignErr := windows.AssignProcessToJobObject(job, procHandle)
	if assignErr != nil {
		_ = windows.CloseHandle(procHandle)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = windows.CloseHandle(job)
		return nil, assignErr
	}

	ntStatus, _, _ := procNtResumeProcess.Call(uintptr(procHandle))
	_ = windows.CloseHandle(procHandle)
	if ntStatus != 0 {
		_ = windows.TerminateJobObject(job, 1)
		_ = windows.CloseHandle(job)
		_ = cmd.Wait()
		return nil, syscall.Errno(ntStatus)
	}

	// jobMu keeps the job handle from being used by killSince once killTree has closed it.
	var jobMu sync.Mutex
	jobClosed := false
	root := uint32(cmd.Process.Pid)
	return &ManagedProcess{
		pid:    cmd.Process.Pid,
		doneCh: make(chan struct{}),
		waitFn: cmd.Wait,
		killTree: func() error {
			jobMu.Lock()
			defer jobMu.Unlock()
			err := terminateJobAndWait(job, jobKillTimeout)
			if cerr := windows.CloseHandle(job); err == nil {
				err = cerr
			}
			jobClosed = true
			return err
		},
		killSince: func(since time.Time) (int, error) {
			jobMu.Lock()
			defer jobMu.Unlock()
			if jobClosed {
				return 0, nil
			}
			return killJobMembersSince(job, root, since)
		},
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
