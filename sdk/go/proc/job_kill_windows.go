//go:build windows

package proc

import (
	"errors"
	"fmt"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TerminateJobObject only starts the end of the job's processes: it returns while they are still exiting, and until
// a process has exited it keeps its handles, its working directory among them. Whoever kills a tree to delete the
// folder it ran in (a conversation being deleted) needs it really gone, so the kill waits for every process of the
// job to exit, with a bound.

// jobKillTimeout bounds the wait for a killed job's processes to exit.
const jobKillTimeout = 5 * time.Second

// maxWaitObjects is WaitForMultipleObjects' limit per call (MAXIMUM_WAIT_OBJECTS).
const maxWaitObjects = 64

var procIsProcessInJob = windows.NewLazySystemDLL("kernel32.dll").NewProc("IsProcessInJob")

// jobAccounting is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION.
type jobAccounting struct {
	TotalUserTime             int64
	TotalKernelTime           int64
	ThisPeriodTotalUserTime   int64
	ThisPeriodTotalKernelTime int64
	TotalPageFaultCount       uint32
	TotalProcesses            uint32
	ActiveProcesses           uint32
	TotalTerminatedProcesses  uint32
}

// jobProcessIDList is the head of JOBOBJECT_BASIC_PROCESS_ID_LIST; the ids follow from IDs on.
type jobProcessIDList struct {
	Assigned uint32
	InList   uint32
	IDs      [1]uintptr
}

// terminateJobAndWait kills every process of the job and returns once all of them have exited, or an error saying
// how many are still running when the bound is reached.
func terminateJobAndWait(job windows.Handle, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	// Handles taken before the kill: a process that has exited by then has nothing left to wait for.
	handles, listErr := openJobProcesses(job)
	defer func() {
		for _, h := range handles {
			_ = windows.CloseHandle(h)
		}
	}()
	if err := windows.TerminateJobObject(job, 1); err != nil {
		return fmt.Errorf("terminate the process tree: %w", err)
	}
	if listErr != nil {
		return fmt.Errorf("list the process tree: %w", listErr)
	}
	for start := 0; start < len(handles); start += maxWaitObjects {
		chunk := handles[start:min(start+maxWaitObjects, len(handles))]
		ev, err := windows.WaitForMultipleObjects(chunk, true, millisUntil(deadline))
		if err != nil {
			return fmt.Errorf("wait for the process tree to exit: %w", err)
		}
		if ev == uint32(windows.WAIT_TIMEOUT) {
			return fmt.Errorf("process tree still running %s after it was killed", timeout)
		}
	}
	// Processes started between the listing and the kill are only counted, not held: wait for the count to drop.
	for {
		var info jobAccounting
		if err := windows.QueryInformationJobObject(job, windows.JobObjectBasicAccountingInformation,
			uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), nil); err != nil {
			return fmt.Errorf("query the process tree: %w", err)
		}
		if info.ActiveProcesses == 0 {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("%d process(es) of the tree still running %s after it was killed", info.ActiveProcesses, timeout)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// memberExitWait bounds how long a member that refused to be ended is watched for exiting on its own account.
const memberExitWait = 2 * time.Second

// killJobMembersSince ends every process of the job other than root that was created at or after since. A process
// that has exited, or whose id now belongs to a process outside the job, is left alone.
func killJobMembersSince(job windows.Handle, root uint32, since time.Time) (int, error) {
	ids, err := jobProcessIDs(job)
	if err != nil {
		return 0, fmt.Errorf("list the process tree: %w", err)
	}
	killed := 0
	var firstErr error
	for _, id := range ids {
		if id == root {
			continue
		}
		h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, id)
		if err != nil {
			continue
		}
		var inJob int32
		if r, _, _ := procIsProcessInJob.Call(uintptr(h), uintptr(job), uintptr(unsafe.Pointer(&inJob))); r == 0 || inJob == 0 {
			_ = windows.CloseHandle(h)
			continue
		}
		var created, exited, kernel, user windows.Filetime
		if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err == nil && time.Unix(0, created.Nanoseconds()).Before(since) {
			_ = windows.CloseHandle(h)
			continue
		}
		if err := windows.TerminateProcess(h, 1); err != nil {
			// A process another call is ending (stops arrive together) refuses a second TerminateProcess with
			// "Access is denied" while it exits: one that exits within the wait was handled, not a failure.
			if ev, werr := windows.WaitForSingleObject(h, uint32(memberExitWait/time.Millisecond)); werr != nil || ev != windows.WAIT_OBJECT_0 {
				if firstErr == nil {
					firstErr = fmt.Errorf("end process %d: %w", id, err)
				}
			}
		} else {
			killed++
		}
		_ = windows.CloseHandle(h)
	}
	return killed, firstErr
}

// openJobProcesses opens a wait handle on every process now in the job. A process that cannot be opened has exited
// already; one whose id was taken over by an unrelated process in between is left out (IsProcessInJob).
func openJobProcesses(job windows.Handle) ([]windows.Handle, error) {
	ids, err := jobProcessIDs(job)
	if err != nil {
		return nil, err
	}
	var handles []windows.Handle
	for _, id := range ids {
		h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
		if err != nil {
			continue
		}
		var inJob int32
		if r, _, _ := procIsProcessInJob.Call(uintptr(h), uintptr(job), uintptr(unsafe.Pointer(&inJob))); r == 0 || inJob == 0 {
			_ = windows.CloseHandle(h)
			continue
		}
		handles = append(handles, h)
	}
	return handles, nil
}

// jobProcessIDs lists the ids of the processes in the job (JobObjectBasicProcessIdList), growing the buffer until
// the whole list fits.
func jobProcessIDs(job windows.Handle) ([]uint32, error) {
	ptrSize := unsafe.Sizeof(uintptr(0))
	head := unsafe.Offsetof(jobProcessIDList{}.IDs)
	for capacity := 64; ; capacity *= 2 {
		buf := make([]uintptr, (head+uintptr(capacity)*ptrSize+ptrSize-1)/ptrSize)
		list := (*jobProcessIDList)(unsafe.Pointer(&buf[0]))
		err := windows.QueryInformationJobObject(job, windows.JobObjectBasicProcessIdList,
			uintptr(unsafe.Pointer(&buf[0])), uint32(uintptr(len(buf))*ptrSize), nil)
		if errors.Is(err, windows.ERROR_MORE_DATA) || (err == nil && list.Assigned > list.InList) {
			if capacity >= 1<<16 {
				return nil, fmt.Errorf("job lists more than %d processes", capacity)
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		raw := unsafe.Slice((*uintptr)(unsafe.Add(unsafe.Pointer(&buf[0]), head)), list.InList)
		ids := make([]uint32, 0, len(raw))
		for _, id := range raw {
			ids = append(ids, uint32(id))
		}
		return ids, nil
	}
}

// jobMemberPIDs is jobProcessIDs as ints (MemberPIDs).
func jobMemberPIDs(job windows.Handle) ([]int, error) {
	ids, err := jobProcessIDs(job)
	if err != nil {
		return nil, err
	}
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		out = append(out, int(id))
	}
	return out, nil
}

func millisUntil(deadline time.Time) uint32 {
	d := time.Until(deadline)
	if d <= 0 {
		return 0
	}
	return uint32(d.Milliseconds())
}
