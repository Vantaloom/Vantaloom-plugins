package procstat

import (
	"math"
	"strings"
	"testing"
	"time"
)

func TestParseProcStatHandlesParenthesesInTheName(t *testing.T) {
	raw := []byte("4242 (node (worker) 1) S 4200 4200 4200 0 -1 4194560 100 0 0 0 250 150 0 0 20 0 11 0 987654 0 0")
	e, ok := parseProcStat(4242, raw)
	if !ok {
		t.Fatal("not parsed")
	}
	if e.PPID != 4200 || e.PGID != 4200 || e.StartKey != 987654 {
		t.Fatalf("got %+v", e)
	}
	if !e.HasCPU || e.CPU != 4*time.Second { // (250 + 150) / USER_HZ
		t.Fatalf("cpu = %v", e.CPU)
	}
}

func TestParseSmapsRollupAddsPrivatePages(t *testing.T) {
	text := `55d0c4a00000-7ffd5c1fe000 ---p 00000000 00:00 0                          [rollup]
Rss:              120000 kB
Pss:               90000 kB
Shared_Clean:      30000 kB
Shared_Dirty:          0 kB
Private_Clean:     10000 kB
Private_Dirty:     80000 kB
`
	got, err := parseSmapsRollup(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if got != 90000*1024 {
		t.Fatalf("private = %d", got)
	}
	if _, err := parseSmapsRollup(strings.NewReader("Rss: 1 kB\n")); err == nil {
		t.Fatal("a file without Private_* lines must not read as 0")
	}
}

func TestParseGPUEngineInstance(t *testing.T) {
	pid, engine, ok := parseGPUEngineInstance("pid_1234_luid_0x00000000_0x0000D1F4_phys_0_eng_3_engtype_VideoDecode")
	if !ok || pid != 1234 || engine != "luid_0x00000000_0x0000D1F4_phys_0_eng_3" {
		t.Fatalf("got %d %q %v", pid, engine, ok)
	}
	for _, bad := range []string{"", "_Total", "pid_x_luid_0_eng_1", "pid_12_nothing"} {
		if _, _, ok := parseGPUEngineInstance(bad); ok {
			t.Fatalf("%q parsed", bad)
		}
	}
}

const i915Fdinfo = `pos:	0
flags:	02100002
drm-driver:	i915
drm-pdev:	0000:00:02.0
drm-client-id:	7
drm-engine-render:	1000000000 ns
drm-engine-copy:	0 ns
drm-engine-video:	400000000 ns
drm-engine-capacity-video:	2
`

func TestDRMFdinfoRatesPerEngine(t *testing.T) {
	c, ok := parseDRMFdinfo(i915Fdinfo)
	if !ok || c.key != "0000:00:02.0/7" || len(c.engines) != 3 {
		t.Fatalf("parsed %+v %v", c, ok)
	}
	if c.engines["video"].capacity != 2 {
		t.Fatalf("capacity = %d", c.engines["video"].capacity)
	}
	later := strings.NewReplacer("1000000000 ns", "1500000000 ns", "400000000 ns", "800000000 ns").Replace(i915Fdinfo)
	c2, _ := parseDRMFdinfo(later)
	busy := drmBusy(c, c2, time.Second)
	if v := busy["0000:00:02.0/render"]; math.Abs(v-50) > 1e-9 {
		t.Fatalf("render = %v", v)
	}
	// 0.4 s over 1 s on a 2-instance engine.
	if v := busy["0000:00:02.0/video"]; math.Abs(v-20) > 1e-9 {
		t.Fatalf("video = %v", v)
	}
}

func TestDRMCyclesBasedDrivers(t *testing.T) {
	a, _ := parseDRMFdinfo("drm-driver: xe\ndrm-pdev: 0000:03:00.0\ndrm-client-id: 3\ndrm-cycles-rcs: 100\ndrm-total-cycles-rcs: 1000\n")
	b, _ := parseDRMFdinfo("drm-driver: xe\ndrm-pdev: 0000:03:00.0\ndrm-client-id: 3\ndrm-cycles-rcs: 400\ndrm-total-cycles-rcs: 2000\n")
	if v := drmBusy(a, b, time.Second)["0000:03:00.0/rcs"]; math.Abs(v-30) > 1e-9 {
		t.Fatalf("rcs = %v", v)
	}
}

func TestDRMTrackerCountsASharedClientOnceAndWarmsUp(t *testing.T) {
	var tr drmTracker
	c, _ := parseDRMFdinfo(i915Fdinfo)
	empty, ok := parseDRMFdinfo("drm-driver: foo\ndrm-client-id: 1\n")
	if !ok {
		t.Fatal("a DRM client without engines is still a client")
	}
	busy, reasons := tr.update(t0, map[int][]drmClient{10: {c}, 11: {c}, 12: {empty}}, nil)
	if len(busy) != 0 || reasons[10] != ReasonWarmingUp {
		t.Fatalf("first sample: %v %v", busy, reasons)
	}
	if reasons[12] != ReasonGPUNoEngineData {
		t.Fatalf("no engine data: %v", reasons)
	}
	later, _ := parseDRMFdinfo(strings.Replace(i915Fdinfo, "1000000000 ns", "1250000000 ns", 1))
	busy, reasons = tr.update(t0.Add(time.Second), map[int][]drmClient{10: {later}, 11: {later}}, nil)
	if reasons[10] != "" || math.Abs(busy[10]["0000:00:02.0/render"]-25) > 1e-9 {
		t.Fatalf("second sample: %v %v", busy, reasons)
	}
	if _, counted := busy[11]; counted {
		t.Fatal("the inherited fd of process 11 is the same client: counted with process 10 only")
	}
}

func TestUntruncatedPosixExecutableNameParsers(t *testing.T) {
	if got := parseLinuxExeLinkName("/home/ubuntu/.vantaloom/bin-cache/vantaloom-builtin-acp-vantaloom"); got != "vantaloom-builtin-acp-vantaloom" {
		t.Fatalf("linux exe link: %q", got)
	}
	if got := parseLinuxExeLinkName("/usr/local/bin/vantaloom-builtin-task-manager (deleted)"); got != "vantaloom-builtin-task-manager" {
		t.Fatalf("linux deleted exe link: %q", got)
	}
	if got := parseCmdlineExeName([]byte("/opt/google/chrome/Google Chrome Helper\x00--type=renderer\x00")); got != "Google Chrome Helper" {
		t.Fatalf("linux cmdline argv0: %q", got)
	}
	// macOS kern.procargs2: int32(argc=2) + exec_path\0 + padding\0 + argv[0]\0 + argv[1]\0
	procArgs2 := append([]byte{2, 0, 0, 0}, []byte("/Applications/Google Chrome.app/Contents/Frameworks/Google Chrome Helper.app/Contents/MacOS/Google Chrome Helper\x00\x00Google Chrome Helper\x00--type=gpu-process\x00")...)
	if got := parseProcArgs2ExecName(procArgs2); got != "Google Chrome Helper" {
		t.Fatalf("darwin kern.procargs2 exec name: %q", got)
	}
}

func TestComputeDarwinMemoryUsedMatchesActivityMonitorFormula(t *testing.T) {
	const pageSize = 16384
	const total = 16 * 1024 * 1024 * 1024 // 16 GiB
	// App = (200000 - 10000), Wire = 80000, Compressor = 30000 => 300000 pages = 4,915,200,000 bytes
	got := computeDarwinMemoryUsed(pageSize, total, 200_000, 10_000, 80_000, 30_000)
	want := uint64(300_000) * pageSize
	if got != want {
		t.Fatalf("darwin memory used = %d, want %d", got, want)
	}
	// Clamps cleanly when purgeable > internal or sum > total
	if clamped := computeDarwinMemoryUsed(pageSize, 1024, 5, 10, 100, 100); clamped != 1024 {
		t.Fatalf("expected clamp to total 1024, got %d", clamped)
	}
}
