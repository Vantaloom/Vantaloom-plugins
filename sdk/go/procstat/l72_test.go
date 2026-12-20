package procstat

import (
	"errors"
	"io/fs"
	"slices"
	"testing"
	"time"
)

// L72: claiming tiers — a lower tier takes its processes first; a higher tier's group leaves them out; Self is what no
// group claimed.
func TestTiersClaimInOrder(t *testing.T) {
	// kernel 1 → plugin 10 → (agent 20 → its child 21), (chromium 30 → 31); plugin 11 → mcp 40.
	plat := &fakePlatform{listCPU: true, cpus: 2, procs: []procEntry{
		proc(1, 0, 0), proc(10, 1, 0), proc(20, 10, 0), proc(21, 20, 0), proc(30, 10, 0), proc(31, 30, 0),
		proc(11, 1, 0), proc(40, 11, 0),
	}}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{
		Groups: []GroupSpec{
			{Key: "plugin:10", RootPID: 10, Tier: 2},
			{Key: "agent", RootPID: 20, Tier: 0},
			{Key: "chromium", RootPID: 30, Tier: 1},
			{Key: "plugin:11", RootPID: 11, Tier: 2},
			{Key: "mcp", RootPID: 40, Tier: 1},
		},
		SelfRoots: []int{1},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][]int{"agent": {20, 21}, "chromium": {30, 31}, "mcp": {40}, "plugin:10": {10}, "plugin:11": {11}}
	for key, pids := range want {
		if got := res.Groups[key].PIDs; !slices.Equal(got, pids) {
			t.Errorf("%s = %v, want %v", key, got, pids)
		}
	}
	if !slices.Equal(res.SelfPIDs, []int{1}) {
		t.Errorf("self = %v, want only the kernel", res.SelfPIDs)
	}
}

func TestSameTierGroupsStillShareAProcess(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{proc(1, 0, 0), proc(5, 1, 0)}}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "a", RootPID: 5}, {Key: "b", RootPID: 5}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Groups["a"].PIDs) != 1 || len(res.Groups["b"].PIDs) != 1 {
		t.Fatalf("a terminal in two conversations counts in both: %+v", res.Groups)
	}
}

func TestDiskIsARateOfStorageBytesAndNetworkIsMissingWithItsReason(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{proc(10, 1, 0)}, mem: map[int]uint64{10: 1}, disk: map[int]uint64{10: 1000}}
	clk := &clock{t: t0}
	s := newSampler(plat, &fakeGPU{}, clk.now)
	req := Request{Groups: []GroupSpec{{Key: "g", RootPID: 10}}}
	first, err := s.Sample(req)
	if err != nil {
		t.Fatal(err)
	}
	if r := first.Groups["g"].Usage.Disk; r.OK || r.Reason != ReasonWarmingUp {
		t.Fatalf("first disk reading has no rate: %+v", r)
	}
	plat.disk[10] = 5000
	clk.t = t0.Add(2 * time.Second)
	second, err := s.Sample(req)
	if err != nil {
		t.Fatal(err)
	}
	u := second.Groups["g"].Usage
	near(t, "disk", u.Disk, 2000)
	if u.Network.OK || u.Network.Reason != ReasonNetNoPerProcess {
		t.Fatalf("network per process: %+v", u.Network)
	}
}

func TestAPlatformWithoutPerProcessDiskSaysWhy(t *testing.T) {
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{proc(10, 1, 0)}, mem: map[int]uint64{10: 1}, diskWhy: ReasonDiskNeedsETW}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "g", RootPID: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	if r := res.Groups["g"].Usage.Disk; r.OK || r.Reason != ReasonDiskNeedsETW {
		t.Fatalf("disk on Windows: %+v", r)
	}
}

func TestProcessUsageCarriesWhoItIs(t *testing.T) {
	e := proc(10, 1, 0)
	e.Name = "node.exe"
	plat := &fakePlatform{listCPU: true, cpus: 1, procs: []procEntry{e}, mem: map[int]uint64{10: 1}}
	s := newSampler(plat, &fakeGPU{}, (&clock{t: t0}).now)
	res, err := s.Sample(Request{Groups: []GroupSpec{{Key: "g", RootPID: 10}}})
	if err != nil {
		t.Fatal(err)
	}
	p := res.Processes[10]
	if p.Name != "node.exe" || p.PPID != 1 || p.StartKey != 10 || p.Start.IsZero() {
		t.Fatalf("who: %+v", p)
	}
}

func TestCommandLinesAreCachedPerProcessAndBounded(t *testing.T) {
	s := newSampler(&fakePlatform{}, &fakeGPU{}, (&clock{t: t0}).now)
	reads := 0
	s.readCmdLine = func(pid int) (string, error) {
		reads++
		if pid == 2 {
			return "", errPermission
		}
		if pid == 3 {
			return "", errors.New("boom")
		}
		return "node server.js", nil
	}
	got := s.CommandLines(map[int]int64{1: 100, 2: 200, 3: 300})
	if got[1].Text != "node server.js" || got[2].Problem != ReasonAccessDenied || got[3].Problem != "read-failed: boom" {
		t.Fatalf("got %+v", got)
	}
	s.CommandLines(map[int]int64{1: 100})
	if reads != 3 {
		t.Fatalf("a known process was read again: %d reads", reads)
	}
	if len(s.cmdLines) != 1 {
		t.Fatalf("cache keeps only what was asked for: %d", len(s.cmdLines))
	}
	s.CommandLines(map[int]int64{1: 101}) // pid reused by a new process
	if reads != 4 {
		t.Fatalf("a reused pid is a new process: %d reads", reads)
	}
	if !errors.Is(errPermission, fs.ErrPermission) {
		t.Fatal("errPermission")
	}
}

func TestCounterAndBusyRates(t *testing.T) {
	var c counterRate
	if r := c.next(100, t0); r.OK || r.Reason != ReasonWarmingUp {
		t.Fatalf("first: %+v", r)
	}
	near(t, "rate", c.next(1100, t0.Add(2*time.Second)), 500)
	near(t, "wrap", c.next(50, t0.Add(3*time.Second)), 0)

	var b busyRate
	if r := b.next(10, 100); r.OK {
		t.Fatalf("first busy: %+v", r)
	}
	near(t, "busy", b.next(40, 200), 30)
	if r := b.next(40, 200); r.OK {
		t.Fatalf("no time passed: %+v", r)
	}
}

func TestBusiestEngineForTheWholeMachine(t *testing.T) {
	near(t, "gpu", busiestEngine(map[string]float64{"3d": 40, "copy": 70}, "", true), 70)
	if r := busiestEngine(nil, ReasonWarmingUp, false); r.OK || r.Reason != ReasonWarmingUp {
		t.Fatalf("gpu err: %+v", r)
	}
	if r := busiestEngine(nil, "", false); r.OK || r.Reason != ReasonGPUNoSystemCounter {
		t.Fatalf("no totals: %+v", r)
	}
}

func TestLinuxSystemParsers(t *testing.T) {
	busy, total, ok := parseCPULine("cpu  100 5 50 800 20 3 2 0 0 0\ncpu0 1 2 3 4\n")
	if !ok || busy != 160 || total != 980 {
		t.Fatalf("cpu line: %d %d %v", busy, total, ok)
	}
	tot, avail, ok := parseMeminfo("MemTotal:       16000000 kB\nMemFree:  1 kB\nMemAvailable:    4000000 kB\n")
	if !ok || tot != 16000000*1024 || avail != 4000000*1024 {
		t.Fatalf("meminfo: %d %d %v", tot, avail, ok)
	}
	diskstats := `   8       0 sda 100 0 2000 0 50 0 4000 0 0 0 0
   8       1 sda1 90 0 1800 0 40 0 3500 0 0 0 0
 253       0 dm-0 1 0 99999 0 1 0 99999 0 0 0 0`
	r, w := parseDiskstats(diskstats, func(name string) bool { return name == "sda" })
	if r != 2000*512 || w != 4000*512 {
		t.Fatalf("diskstats: %d %d", r, w)
	}
	netdev := `Inter-|   Receive                                                |  Transmit
 face |bytes    packets errs drop fifo frame compressed multicast|bytes    packets errs drop fifo colls carrier compressed
    lo: 9999 1 0 0 0 0 0 0 9999 1 0 0 0 0 0 0
  eth0: 1500 10 0 0 0 0 0 0 700 5 0 0 0 0 0 0
docker0: 50 1 0 0 0 0 0 0 60 1 0 0 0 0 0 0`
	rx, tx := parseNetDev(netdev, func(name string) bool { return name == "eth0" })
	if rx != 1500 || tx != 700 {
		t.Fatalf("netdev: %d %d", rx, tx)
	}
	io, err := parseProcIO("rchar: 1\nwchar: 2\nsyscr: 3\nsyscw: 4\nread_bytes: 4096\nwrite_bytes: 8192\ncancelled_write_bytes: 0\n")
	if err != nil || io != 12288 {
		t.Fatalf("io: %d %v", io, err)
	}
	if _, err := parseProcIO("rchar: 1\n"); err == nil {
		t.Fatal("io without read_bytes accepted")
	}
	if got := parseProcStatName([]byte("42 (node (worker)) S 1 1")); got != "node (worker)" {
		t.Fatalf("name: %q", got)
	}
	if got := splitCmdline([]byte("node\x00/srv/my app.js\x00--port\x003000\x00")); got != `node "/srv/my app.js" --port 3000` {
		t.Fatalf("cmdline: %q", got)
	}
	args := append([]byte{2, 0, 0, 0}, []byte("/usr/bin/node\x00\x00\x00node\x00server.js\x00PATH=/bin\x00")...)
	if got, ok := parseProcArgs2(args); !ok || got != "node server.js" {
		t.Fatalf("procargs2: %q %v", got, ok)
	}
}
