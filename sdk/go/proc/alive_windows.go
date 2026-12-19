//go:build windows

package proc

import "golang.org/x/sys/windows"

const stillActive = 259

// Alive reports whether a process with this pid is running now. A pid can be reused by another process later, so
// callers use it only to decide "certainly gone" (false) — what belonged to a dead process may be cleaned up.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		// Access denied means it exists (another user's / protected process).
		return err == windows.ERROR_ACCESS_DENIED
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return true
	}
	return code == stillActive
}
