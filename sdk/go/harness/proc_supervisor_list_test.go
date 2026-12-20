package harness

import (
	"context"
	"runtime"
	"slices"
	"testing"
	"time"
)

func longSleepCommand() string {
	if runtime.GOOS == "windows" {
		return "Start-Sleep -Seconds 30"
	}
	return "sleep 30"
}

func TestProcessSupervisorListAndRequestedKill(t *testing.T) {
	ps := NewProcessSupervisor()
	defer ps.CloseAll()

	snap, err := ps.Start(context.Background(), ExecSpec{
		ConversationID: "conv-list",
		Command:        longSleepCommand(),
		Purpose:        "  等一会\n儿 ",
		Background:     true,
		WaitDuration:   300 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if !snap.Running || snap.Purpose != "等一会\n儿" || !snap.Background || snap.StartedAtMs == 0 {
		t.Fatalf("unexpected start snapshot: %+v", snap)
	}

	list := ps.ListConversation("conv-list")
	if len(list) != 1 || list[0].ShellID != snap.ShellID || !list[0].Background || !list[0].Running || list[0].Output != "" {
		t.Fatalf("unexpected list: %+v", list)
	}
	if got := ps.ListConversation("someone-else"); len(got) != 0 {
		t.Fatalf("other conversations must not see this shell: %+v", got)
	}

	if err := ps.KillContext(WithConversationID(context.Background(), "conv-list"), snap.ShellID); err != nil {
		t.Fatalf("kill: %v", err)
	}
	after, err := ps.ReadOutput(context.Background(), snap.ShellID, ^uint64(0)>>1, 5*time.Second, 1)
	if err != nil {
		t.Fatalf("read after kill: %v", err)
	}
	if after.Running || !after.Killed || after.ExitCode == nil || after.EndedAtMs == 0 {
		t.Fatalf("a requested kill must read as killed with an exit code and end time: %+v", after)
	}
}

// Resource usage (L50 / L51) asks which commands still run and which processes they hold.
func TestRunningProcessesListsLiveCommandsWithTheirProcesses(t *testing.T) {
	ps := NewProcessSupervisor()
	defer ps.CloseAll()
	snap, err := ps.Start(context.Background(), ExecSpec{
		ConversationID: "conv-res",
		Command:        longSleepCommand(),
		Background:     true,
		WaitDuration:   300 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	running, failed := ps.RunningProcesses()
	if failed != 0 || len(running) != 1 {
		t.Fatalf("running = %+v, failed = %d", running, failed)
	}
	r := running[0]
	if r.ShellID != snap.ShellID || r.ConversationID != "conv-res" || !r.Background || r.PID <= 0 {
		t.Fatalf("unexpected entry: %+v", r)
	}
	if runtime.GOOS == "windows" && !slices.Contains(r.MemberPIDs, r.PID) {
		t.Fatalf("the job lists the command itself: %+v", r.MemberPIDs)
	}
	if err := ps.Kill(snap.ShellID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if running, _ := ps.RunningProcesses(); len(running) == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("a killed command is still listed as running")
}
