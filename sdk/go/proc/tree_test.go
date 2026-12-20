package proc

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"
)

// A command started below this process is found among its descendants by its command line, and ending its tree
// ends it.
func TestDescendantsFindAndKillACommand(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	spec := Spec{Path: "sleep", Args: []string{"37"}}
	command := "sleep 37"
	if runtime.GOOS == "windows" {
		spec = Spec{Path: "cmd.exe", Args: []string{"/d", "/c", "ping -n 37 127.0.0.1"}}
		command = "ping -n 37 127.0.0.1"
	}
	mp, err := Start(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mp.KillTree() }()

	var found int
	deadline := time.Now().Add(5 * time.Second)
	for found == 0 && time.Now().Before(deadline) {
		below, err := Descendants(os.Getpid())
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range below {
			if CommandLineRuns(p.CommandLine, command) {
				found = p.PID
				break
			}
		}
		if found == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if found == 0 {
		t.Fatalf("the command is not among this process's descendants")
	}
	if err := KillProcessTree(found); err != nil {
		t.Fatal(err)
	}
	select {
	case <-mp.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("still running after its tree was ended")
	}
}

func TestCommandLineRunsMatchesQuotedCommands(t *testing.T) {
	line := `"C:\WINDOWS\System32\WindowsPowerShell\v1.0\powershell.exe" -NoProfile -Command "npm  run dev -- --port \"5173\""`
	if !CommandLineRuns(line, `npm run dev -- --port "5173"`) {
		t.Fatal("escaped quotes")
	}
	if CommandLineRuns(line, "npm run build") || CommandLineRuns(line, "  ") {
		t.Fatal("another command / an empty one")
	}
}

func TestParsePSOutputPreservesExactCommandColumns(t *testing.T) {
	sample := "  1   0 /sbin/launchd\n" +
		" 4182  901 /bin/zsh -lc python3 -c \"print('alpha   beta')\"\n" +
		" 4183 4182 (zombie)\n" +
		"bad line\n"
	got := parsePSOutput([]byte(sample))
	if len(got) != 3 {
		t.Fatalf("expected 3 parsed rows, got %+v", got)
	}
	if got[1].PID != 4182 || got[1].ParentPID != 901 || got[1].CommandLine != `/bin/zsh -lc python3 -c "print('alpha   beta')"` {
		t.Fatalf("unexpected row[1]: %+v", got[1])
	}
	if !CommandLineRuns(got[1].CommandLine, `python3 -c "print('alpha   beta')"`) {
		t.Fatalf("expected CommandLineRuns to match macOS ps row")
	}
}
