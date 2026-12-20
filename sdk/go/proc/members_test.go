package proc

import (
	"context"
	"runtime"
	"slices"
	"testing"
	"time"
)

// On Windows a tree's members are its job's processes (the root and what it started); elsewhere the platform does
// not keep them together and MemberPIDs says nothing (nil, nil). After exit: nil, nil.
func TestMemberPIDsListsTheJob(t *testing.T) {
	spec := Spec{Path: "sh", Args: []string{"-c", "sleep 30 & sleep 30"}}
	if runtime.GOOS == "windows" {
		spec = Spec{Path: "cmd.exe", Args: []string{"/d", "/c", "start /b ping -n 30 127.0.0.1 >NUL & ping -n 30 127.0.0.1 >NUL"}}
	}
	mp, err := Start(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mp.KillTree() }()

	if runtime.GOOS != "windows" {
		if got, err := mp.MemberPIDs(); got != nil || err != nil {
			t.Fatalf("no job outside Windows: %v %v", got, err)
		}
		return
	}
	var got []int
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, err = mp.MemberPIDs()
		if err != nil {
			t.Fatal(err)
		}
		if len(got) >= 3 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if !slices.Contains(got, mp.PID()) || len(got) < 3 {
		t.Fatalf("members %v: want cmd (%d) and both pings", got, mp.PID())
	}
	_ = mp.KillTree()
	if got, err := mp.MemberPIDs(); got != nil || err != nil {
		t.Fatalf("after exit: %v %v", got, err)
	}
}
