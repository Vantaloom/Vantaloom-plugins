package procstat

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// The real collector on the machine the tests run on: this test process, kept busy, shows CPU and memory; GPU is a
// value or a reason, never silently 0-for-unknown. Logs how long a sample takes (the watchdog's budget).
func TestLiveSampleOfThisProcess(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("no collector on " + runtime.GOOS)
	}
	s := New()
	req := Request{Groups: []GroupSpec{{Key: "self", RootPID: os.Getpid()}}}
	if _, err := s.Sample(req); err != nil {
		t.Fatal(err)
	}
	stop := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(stop) {
	}
	began := time.Now()
	res, err := s.Sample(req)
	took := time.Since(began)
	if err != nil {
		t.Fatal(err)
	}
	u := res.Groups["self"].Usage
	t.Logf("sample took %v: cpu %+v memory %+v gpu %+v processes %d", took, u.CPU, u.Memory, u.GPU, u.Processes)
	if !u.CPU.OK || u.CPU.Value <= 0 {
		t.Fatalf("a busy process shows CPU: %+v", u.CPU)
	}
	if !u.Memory.OK || u.Memory.Value <= 0 {
		t.Fatalf("memory: %+v", u.Memory)
	}
	if !u.GPU.OK && u.GPU.Reason == "" {
		t.Fatalf("a missing GPU reading carries its reason: %+v", u.GPU)
	}
	if total, err := s.TotalMemory(); err != nil || total == 0 {
		t.Fatalf("total memory %d, %v", total, err)
	}
}

// The whole machine on the machine the tests run on: two samples give CPU, used memory, disk and network rates (or
// their reasons); command lines of this process read.
func TestLiveSystemSampleAndCommandLine(t *testing.T) {
	if runtime.GOOS != "windows" && runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("whole-machine readings are implemented for Windows, Linux, and macOS")
	}
	s := New()
	req := Request{Groups: []GroupSpec{{Key: "self", RootPID: os.Getpid()}}}
	if _, err := s.Sample(req); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	began := time.Now()
	res, err := s.Sample(req)
	took := time.Since(began)
	if err != nil {
		t.Fatal(err)
	}
	sys := res.System
	t.Logf("sample with the whole machine took %v: cpu %+v used %+v of %d, gpu %+v, disk r %+v w %+v, net rx %+v tx %+v",
		took, sys.CPU, sys.MemoryUsed, sys.MemoryTotal, sys.GPU, sys.DiskRead, sys.DiskWrite, sys.NetReceive, sys.NetSend)
	if !sys.CPU.OK || !sys.MemoryUsed.OK || sys.MemoryTotal == 0 || sys.MemoryUsed.Value > float64(sys.MemoryTotal) {
		t.Fatalf("cpu / memory: %+v", sys)
	}
	for name, r := range map[string]Reading{"disk read": sys.DiskRead, "disk write": sys.DiskWrite, "net rx": sys.NetReceive, "net tx": sys.NetSend, "gpu": sys.GPU} {
		if !r.OK && r.Reason == "" {
			t.Fatalf("%s missing without a reason", name)
		}
	}
	p := res.Processes[os.Getpid()]
	lines := s.CommandLines(map[int]int64{os.Getpid(): p.StartKey})
	if cl := lines[os.Getpid()]; cl.Text == "" || p.Name == "" {
		t.Fatalf("own command line %+v, name %q", cl, p.Name)
	} else {
		t.Logf("name %q, command line %q", p.Name, cl.Text)
	}
}
