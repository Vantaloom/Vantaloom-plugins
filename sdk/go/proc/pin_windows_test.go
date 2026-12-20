//go:build windows

package proc

import "golang.org/x/sys/windows"

var procSetProcessAffinityMask = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetProcessAffinityMask")

func pinToFirstCPU() error {
	if r, _, err := procSetProcessAffinityMask.Call(uintptr(windows.CurrentProcess()), 1); r == 0 {
		return err
	}
	return nil
}
