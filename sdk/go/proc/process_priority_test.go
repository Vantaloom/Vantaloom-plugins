package proc

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"vantaloom.dev/sdk/go/procstat"
)

// TestHelperSpin is not a test: it is the child the priority tests start (VTL_PROC_SPIN=1). It pins itself to the first
// CPU when VTL_PROC_SPIN_PIN=1 and spins for VTL_PROC_SPIN_SECONDS (default 30).
func TestHelperSpin(t *testing.T) {
	if os.Getenv("VTL_PROC_SPIN") != "1" {
		t.Skip("helper process")
	}
	if os.Getenv("VTL_PROC_SPIN_PIN") == "1" {
		runtime.LockOSThread()
		if err := pinToFirstCPU(); err != nil {
			os.Exit(3)
		}
	}
	secs, _ := strconv.Atoi(os.Getenv("VTL_PROC_SPIN_SECONDS"))
	if secs <= 0 {
		secs = 30
	}
	deadline := time.Now().Add(time.Duration(secs) * time.Second)
	x := 0
	for time.Now().Before(deadline) {
		for i := 0; i < 1_000_000; i++ {
			x += i
		}
	}
	runtime.KeepAlive(x)
	os.Exit(0)
}

func startSpinner(t *testing.T, pin bool, seconds int) *ManagedProcess {
	t.Helper()
	env := append(os.Environ(), "VTL_PROC_SPIN=1", "VTL_PROC_SPIN_SECONDS="+strconv.Itoa(seconds))
	if pin {
		env = append(env, "VTL_PROC_SPIN_PIN=1")
	}
	mp, err := Start(context.Background(), Spec{Path: os.Args[0], Args: []string{"-test.run=^TestHelperSpin$"}, Env: env})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mp.KillTree() })
	return mp
}

func TestSetProcessPriorityRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("not on " + runtime.GOOS)
	}
	mp := startSpinner(t, false, 20)
	if err := SetProcessPriority(mp.PID(), PriorityBelowNormal); err != nil {
		t.Fatal(err)
	}
	got, err := ProcessPriority(mp.PID())
	if err != nil {
		t.Fatal(err)
	}
	if got != PriorityBelowNormal {
		t.Fatalf("after below-normal: %s", got)
	}
	if err := SetProcessPriority(mp.PID(), PriorityIdle); err != nil {
		t.Fatal(err)
	}
	if got, _ := ProcessPriority(mp.PID()); got != PriorityIdle {
		t.Fatalf("after idle: %s", got)
	}
	// Raising it back needs privileges on Unix; Windows lets the owner do it.
	if runtime.GOOS == "windows" {
		if err := SetProcessPriority(mp.PID(), PriorityNormal); err != nil {
			t.Fatal(err)
		}
		if got, _ := ProcessPriority(mp.PID()); got != PriorityNormal {
			t.Fatalf("after normal: %s", got)
		}
	}
	if err := SetProcessPriority(0, PriorityNormal); err == nil {
		t.Fatal("pid 0 accepted")
	}
}

// Measurement for the L72 spec (VTL_MEASURE=1): two busy processes pinned to the same CPU share it evenly; with one of
// them lowered to below-normal, the other gets nearly all of it. One core for about 5 s — nothing all-core.
func TestMeasurePriorityShare(t *testing.T) {
	if os.Getenv("VTL_MEASURE") != "1" {
		t.Skip("set VTL_MEASURE=1 to measure")
	}
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		t.Skip("pinning is implemented for Windows and Linux")
	}
	s := procstat.New()
	share := func(a, b *ManagedProcess) (float64, float64) {
		req := procstat.Request{Groups: []procstat.GroupSpec{{Key: "a", RootPID: a.PID()}, {Key: "b", RootPID: b.PID()}}}
		if _, err := s.Sample(req); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		res, err := s.Sample(req)
		if err != nil {
			t.Fatal(err)
		}
		ca, cb := res.Processes[a.PID()].CPU, res.Processes[b.PID()].CPU
		if !ca.OK || !cb.OK {
			t.Fatalf("cpu not read: %+v %+v", ca, cb)
		}
		cores := float64(runtime.NumCPU())
		// procstat gives percent of the whole machine; ×cores = percent of one core.
		return ca.Value * cores, cb.Value * cores
	}
	a := startSpinner(t, true, 8)
	b := startSpinner(t, true, 8)
	time.Sleep(300 * time.Millisecond)
	na, nb := share(a, b)
	if err := SetProcessPriority(b.PID(), PriorityBelowNormal); err != nil {
		t.Fatal(err)
	}
	la, lb := share(a, b)
	t.Logf("same CPU, both normal: a %.0f%% · b %.0f%% of one core", na, nb)
	t.Logf("same CPU, b below-normal: a %.0f%% · b %.0f%% of one core", la, lb)
	if lb >= nb {
		t.Fatalf("lowering b did not lower its share: %.0f%% → %.0f%%", nb, lb)
	}
}
