package procstat

import (
	"errors"
	"math"
	"slices"
	"testing"
	"time"
)

// fakePlatform serves scripted listings; measure fills memory from mem (and CPU from cpu when the platform does not
// list CPU), or the problem in memProblem.
type fakePlatform struct {
	procs      []procEntry
	listCPU    bool
	groups     bool
	cpus       int
	mem        map[int]uint64
	memProblem map[int]string
	cpu        map[int]time.Duration
	gone       map[int]bool
	measured   []int
	disk       map[int]uint64
	diskWhy    string
}

func (f *fakePlatform) diskUnavailable() string { return f.diskWhy }

func (f *fakePlatform) list() ([]procEntry, error) {
	out := make([]procEntry, len(f.procs))
	copy(out, f.procs)
	return out, nil
}
func (f *fakePlatform) listsCPU() bool      { return f.listCPU }
func (f *fakePlatform) processGroups() bool { return f.groups }
func (f *fakePlatform) logicalCPUs() int    { return f.cpus }
func (f *fakePlatform) totalMemory() (uint64, error) {
	return 16 << 30, nil
}
func (f *fakePlatform) measure(e *procEntry) {
	f.measured = append(f.measured, e.PID)
	if f.gone[e.PID] {
		e.Gone = true
		return
	}
	if why := f.memProblem[e.PID]; why != "" {
		e.MemProblem = why
	} else {
		e.Memory, e.HasMemory = f.mem[e.PID], true
	}
	if !f.listCPU {
		e.CPU, e.HasCPU = f.cpu[e.PID], true
	}
	if v, ok := f.disk[e.PID]; ok {
		e.Disk, e.HasDisk = v, true
	}
}

type fakeGPU struct {
	busy    map[int]map[string]float64
	reasons map[int]string
	err     error
}

func (g *fakeGPU) sample([]int, time.Time) (map[int]map[string]float64, map[int]string, error) {
	return g.busy, g.reasons, g.err
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

var t0 = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

func proc(pid, ppid int, cpu time.Duration) procEntry {
	return procEntry{PID: pid, PPID: ppid, StartKey: int64(pid), Start: t0.Add(-time.Hour), CPU: cpu, HasCPU: true}
}

func near(t *testing.T, what string, got Reading, want float64) {
	t.Helper()
	if !got.OK {
		t.Fatalf("%s: missing (%s), want %.3f", what, got.Reason, want)
	}
	if math.Abs(got.Value-want) > 1e-6 {
		t.Fatalf("%s = %.6f, want %.6f", what, got.Value, want)
	}
}

func TestCPUIsShareOfTheWholeMachineSinceThePreviousSample(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 4, procs: []procEntry{
		proc(1, 0, 0),
		proc(10, 1, 3*time.Second),
		proc(11, 10, time.Second),
	}}
	clk := &clock{t: t0}
	s := newSampler(plat, &fakeGPU{}, clk.now)
	req := Request{Groups: []GroupSpec{{Key: "agent", RootPID: 10}}}

	first, err := s.Sample(req)
	if err != nil {
		t.Fatal(err)
	}
	if r := first.Groups["agent"].Usage.CPU; r.OK || r.Reason != ReasonWarmingUp {
		t.Fatalf("first sample has no rate yet: %+v", r)
	}

	// 2 s later the tree spent 2 s more CPU (1 + 1) on a 4-CPU machine: 2 / (2 × 4) = 25 %.
	plat.procs[1].CPU += time.Second
	plat.procs[2].CPU += time.Second
	clk.t = t0.Add(2 * time.Second)
	second, err := s.Sample(req)
	if err != nil {
		t.Fatal(err)
	}
	g := second.Groups["agent"]
	near(t, "cpu", g.Usage.CPU, 25)
	if g.Usage.Processes != 2 || len(g.PIDs) != 2 {
		t.Fatalf("the agent and its child: %+v", g)
	}
}

func TestAProcessStartedSinceThePreviousSampleCountsAllItsCPU(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 2, procs: []procEntry{proc(10, 1, 0)}}
	clk := &clock{t: t0}
	s := newSampler(plat, &fakeGPU{}, clk.now)
	req := Request{Groups: []GroupSpec{{Key: "g", RootPID: 10}}}
	if _, err := s.Sample(req); err != nil {
		t.Fatal(err)
	}
	child := proc(12, 10, 500*time.Millisecond)
	child.Start = t0.Add(time.Second)
	plat.procs = append(plat.procs, child)
	clk.t = t0.Add(time.Second)
	res, err := s.Sample(req)
	if err != nil {
		t.Fatal(err)
	}
	// 0.5 s over 1 s × 2 CPUs.
	near(t, "cpu", res.Groups["g"].Usage.CPU, 25)
}

// Where only watched processes are measured (macOS), a process with no baseline that is older than the previous
// sample has no rate yet; one started since then counts in full.
func TestNoBaselineOnAPlatformThatMeasuresOnlyWatchedProcesses(t *testing.T) {
	old := procEntry{PID: 20, PPID: 1, StartKey: 20, Start: t0.Add(-time.Hour)}
	plat := &fakePlatform{listCPU: false, cpus: 1, procs: []procEntry{old},
		cpu: map[int]time.Duration{20: 10 * time.Second, 21: 200 * time.Millisecond}}
	clk := &clock{t: t0}
	s := newSampler(plat, &fakeGPU{}, clk.now)
	if _, err := s.Sample(Request{}); err != nil { // nothing watched: no baseline for 20
		t.Fatal(err)
	}
	fresh := procEntry{PID: 21, PPID: 1, StartKey: 21, Start: t0.Add(500 * time.Millisecond)}
	plat.procs = append(plat.procs, fresh)
	clk.t = t0.Add(time.Second)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "old", RootPID: 20}, {Key: "new", RootPID: 21}}})
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Groups["old"].Usage.CPU; r.OK || r.Reason != ReasonWarmingUp {
		t.Fatalf("old process without a baseline: %+v", r)
	}
	near(t, "new process", res.Groups["new"].Usage.CPU, 20)
}

func TestGroupMembershipFollowsJobMembersProcessGroupsAndDescendants(t *testing.T) {
	start := func(e procEntry, d time.Duration) procEntry { e.Start = t0.Add(d); return e }
	plat := &fakePlatform{listCPU: true, groups: true, cpus: 1, procs: []procEntry{
		start(proc(1, 0, 0), 0),
		start(proc(100, 1, 0), time.Second),     // the agent
		start(proc(101, 100, 0), 2*time.Second), // its child
		// A grandchild whose parent exited (ppid 999 is gone): only the job knows it is the agent's.
		start(proc(102, 999, 0), 3*time.Second),
		// Same process group as the agent but re-parented to init.
		func() procEntry { e := start(proc(103, 1, 0), 3*time.Second); e.PGID = 100; return e }(),
		// Claims the agent as its parent but started before it: the agent's pid was reused.
		start(proc(104, 100, 0), -time.Minute),
		start(proc(200, 1, 0), time.Second), // the kernel
		start(proc(201, 200, 0), 2*time.Second),
	}}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{
		Groups:    []GroupSpec{{Key: "agent", RootPID: 100, MemberPIDs: []int{100, 102}}},
		SelfRoots: []int{200, 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Groups["agent"].PIDs; !slices.Equal(got, []int{100, 101, 102, 103}) {
		t.Fatalf("agent group = %v", got)
	}
	// Vantaloom itself: the kernel's tree, minus whatever a group claimed (the agent root was listed as a self root).
	if res.Self.Processes != 2 {
		t.Fatalf("self = %d processes, want the kernel and its child", res.Self.Processes)
	}
}

func TestAProcessThatCannotBeReadMakesTheGroupReadingMissing(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{proc(10, 1, 0), proc(11, 10, 0)},
		mem:        map[int]uint64{10: 100 << 20},
		memProblem: map[int]string{11: ReasonAccessDenied}}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "g", RootPID: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	m := res.Groups["g"].Usage.Memory
	if m.OK || m.Reason != ReasonAccessDenied {
		t.Fatalf("a partial sum must not pass for the whole: %+v", m)
	}
}

func TestMemoryAddsUpAndGPUTakesTheBusiestEngineAfterSummingPerEngine(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{proc(10, 1, 0), proc(11, 10, 0), proc(12, 10, 0)},
		mem: map[int]uint64{10: 100, 11: 200, 12: 300}}
	gpu := &fakeGPU{busy: map[int]map[string]float64{
		10: {"3d": 30, "copy": 5},
		11: {"3d": 25},
		12: {"video": 40},
	}}
	s := newSampler(plat, gpu, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "g", RootPID: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	u := res.Groups["g"].Usage
	near(t, "memory", u.Memory, 600)
	near(t, "gpu", u.GPU, 55) // 3d: 30 + 25
}

func TestGPUReasonsAreCarriedNotZeroed(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{proc(10, 1, 0), proc(11, 10, 0), proc(20, 1, 0)}}
	gpu := &fakeGPU{busy: map[int]map[string]float64{10: {"3d": 10}}, reasons: map[int]string{11: ReasonGPUNvidia}}
	s := newSampler(plat, gpu, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "a", RootPID: 10}, {Key: "b", RootPID: 20}}})
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Groups["a"].Usage.GPU; r.OK || r.Reason != ReasonGPUNvidia {
		t.Fatalf("one unreadable process: %+v", r)
	}
	near(t, "a process that touches no GPU", res.Groups["b"].Usage.GPU, 0)

	gpu.err = errors.New(ReasonGPUNoAPI)
	res, err = s.Sample(Request{Groups: []GroupSpec{{Key: "b", RootPID: 20}}})
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Groups["b"].Usage.GPU; r.OK || r.Reason != ReasonGPUNoAPI {
		t.Fatalf("no GPU interface: %+v", r)
	}
}

func TestUnionCountsASharedProcessOnce(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{proc(10, 1, 0), proc(11, 10, 0)},
		mem: map[int]uint64{10: 100, 11: 50}}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "a", RootPID: 10}, {Key: "b", RootPID: 11}}})
	if err != nil {
		t.Fatal(err)
	}
	u := res.Union("a", "b")
	near(t, "memory", u.Memory, 150)
	if u.Processes != 2 {
		t.Fatalf("processes = %d", u.Processes)
	}
}

func TestProcessesThatExitDuringTheSampleAreLeftOut(t *testing.T) {
	plat := &fakePlatform{listCPU: false, cpus: 1, procs: []procEntry{proc(10, 1, 0), proc(11, 10, 0)},
		mem: map[int]uint64{10: 100}, gone: map[int]bool{11: true}}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "g", RootPID: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	g := res.Groups["g"]
	if g.Usage.Processes != 1 || !g.Usage.Memory.OK {
		t.Fatalf("exited child: %+v", g.Usage)
	}
}

func TestTheMeasuringCapLeavesTheRestMissing(t *testing.T) {
	procs := []procEntry{proc(1, 0, 0)}
	for pid := 2; pid < 2+MaxMeasured+5; pid++ {
		procs = append(procs, proc(pid, 1, 0))
	}
	plat := &fakePlatform{listCPU: false, cpus: 1, procs: procs}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "all", RootPID: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(plat.measured) != MaxMeasured {
		t.Fatalf("measured %d processes, cap %d", len(plat.measured), MaxMeasured)
	}
	if r := res.Groups["all"].Usage.Memory; r.OK || r.Reason != ReasonTooMany {
		t.Fatalf("over the cap: %+v", r)
	}
}

// After a long pause (nobody watched) the next sample gives no rates: an average over minutes is not "now".
func TestAStaleBaselineGivesNoRates(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{proc(10, 1, 0)}}
	clk := &clock{t: t0}
	s := newSampler(plat, &fakeGPU{busy: map[int]map[string]float64{10: {"3d": 5}}}, clk.now)
	req := Request{Groups: []GroupSpec{{Key: "g", RootPID: 10}}, MaxBaselineAge: 15 * time.Second}
	if _, err := s.Sample(req); err != nil {
		t.Fatal(err)
	}
	clk.t = t0.Add(time.Minute)
	res, err := s.Sample(req)
	if err != nil {
		t.Fatal(err)
	}
	u := res.Groups["g"].Usage
	if u.CPU.OK || u.CPU.Reason != ReasonWarmingUp || u.GPU.OK || u.GPU.Reason != ReasonWarmingUp {
		t.Fatalf("stale baseline: %+v", u)
	}
	clk.t = t0.Add(time.Minute + 2*time.Second)
	res, err = s.Sample(req)
	if err != nil {
		t.Fatal(err)
	}
	if u := res.Groups["g"].Usage; !u.CPU.OK || !u.GPU.OK {
		t.Fatalf("the next sample has rates again: %+v", u)
	}
}
