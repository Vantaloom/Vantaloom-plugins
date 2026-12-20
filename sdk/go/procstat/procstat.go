// Package procstat measures what groups of processes use right now — CPU, private memory and GPU — the way the
// operating system's own monitor shows it (L50 conversation resources, L51 watchdog).
//
// One Sample is one pass over the system: list every process (parent, process group, start time), resolve each
// requested group to its process set (root ∪ members the owner knows ∪ on Unix the root's process group ∪ all their
// descendants), measure only the processes that belong to some group or to "Vantaloom itself", and turn cumulative CPU
// / GPU time into rates against the previous sample. A value that cannot be read is reported as missing with a reason
// code; nothing is estimated and a partial sum is never passed off as the whole.
//
// The platform layer (process listing, per-process measuring, GPU engines) sits behind small interfaces so the rules
// here are tested with fakes; the real implementations are platform_*.go and gpu_*.go.
package procstat

import (
	"errors"
	"maps"
	"sort"
	"sync"
	"time"
)

// Reason codes for a missing reading (Reading.Reason is "code" or "code: detail"; the workbench words them).
const (
	// ReasonWarmingUp: a rate needs two samples; the next one has the value.
	ReasonWarmingUp = "warming-up"
	// ReasonAccessDenied: the operating system does not let this process read that one.
	ReasonAccessDenied = "access-denied"
	// ReasonTooMany: the group has more processes than one sample measures (MaxMeasured).
	ReasonTooMany = "too-many-processes"
	// ReasonPlatform: no collector for this operating system.
	ReasonPlatform = "platform-unsupported"
	// ReasonGPUNoAPI: the platform has no public per-process GPU interface (macOS).
	ReasonGPUNoAPI = "gpu-no-per-process-api"
	// ReasonGPUCounters: the GPU engine counters cannot be read (Windows PDH without `GPU Engine`).
	ReasonGPUCounters = "gpu-counters-unavailable"
	// ReasonGPUNvidia: the process uses the NVIDIA proprietary driver, which reports no per-process engine time.
	ReasonGPUNvidia = "gpu-nvidia-proprietary"
	// ReasonGPUNoEngineData: the process holds a GPU device whose driver reports no engine time (DRM fdinfo).
	ReasonGPUNoEngineData = "gpu-no-engine-data"
	// ReasonReadFailed: reading failed for another reason (the detail says which).
	ReasonReadFailed = "read-failed"
	// ReasonDiskNeedsETW: Windows gives per-process I/O counts that include pipes (plugins talk over pipes), so they
	// are not disk; per-process disk bytes need an ETW kernel trace (administrator).
	ReasonDiskNeedsETW = "disk-needs-etw"
	// ReasonNetNoPerProcess: no platform gives per-process network bytes without ETW / eBPF / a private framework.
	ReasonNetNoPerProcess = "net-no-per-process-api"
	// ReasonSystemNoAPI: this whole-machine reading has no interface reachable without cgo on this platform (macOS
	// CPU, used memory, disk and network need mach / IOKit).
	ReasonSystemNoAPI = "system-no-api"
	// ReasonGPUNoSystemCounter: no whole-machine GPU busy counter (Linux without amdgpu's gpu_busy_percent).
	ReasonGPUNoSystemCounter = "gpu-no-system-counter"
)

// MaxMeasured bounds how many processes one sample measures (memory / GPU reads are per process).
const MaxMeasured = 1024

func withDetail(code, detail string) string {
	if detail == "" {
		return code
	}
	return code + ": " + detail
}

// Reading is one measured value, or why there is none.
type Reading struct {
	OK     bool
	Value  float64
	Reason string
}

func measured(v float64) Reading { return Reading{OK: true, Value: v} }
func missing(reason string) Reading {
	return Reading{Reason: reason}
}

// Usage is what a set of processes uses: CPU in percent of the whole machine (all logical CPUs = 100), memory in
// bytes of private memory, GPU in percent of the busiest engine, disk and network in bytes per second.
type Usage struct {
	CPU       Reading
	Memory    Reading
	GPU       Reading
	Disk      Reading
	Network   Reading
	Processes int
}

// GroupSpec is one group of processes to measure.
type GroupSpec struct {
	Key        string
	RootPID    int
	MemberPIDs []int
	// Tier orders claiming (L72): groups of a lower tier claim their processes first and a higher tier's group leaves
	// out every process a lower tier claimed. Groups of the same tier may share processes. 0 for all = no claiming.
	Tier int
}

// Request says what one sample measures.
type Request struct {
	Groups []GroupSpec
	// SelfRoots are the roots of "Vantaloom itself" (the kernel, resident services outside its tree): their trees,
	// minus every process that belongs to a group.
	SelfRoots []int
	// MaxBaselineAge: a previous sample older than this gives no rates (CPU, GPU) — an average over minutes is not
	// "now". 0 = any age.
	MaxBaselineAge time.Duration
}

// Group is one group's result.
type Group struct {
	Usage Usage
	PIDs  []int
}

// Result is one sample.
type Result struct {
	At     time.Time
	Groups map[string]Group
	Self   Usage
	// SelfPIDs are the processes Self was added up from.
	SelfPIDs []int
	// Processes are the per-process readings the groups and Self were added up from.
	Processes map[int]ProcessUsage
	// System is the whole machine at the same moment.
	System SystemUsage
}

// Union is the usage of several groups together, each process counted once.
func (r *Result) Union(keys ...string) Usage {
	seen := map[int]bool{}
	var pids []int
	for _, k := range keys {
		for _, pid := range r.Groups[k].PIDs {
			if !seen[pid] {
				seen[pid] = true
				pids = append(pids, pid)
			}
		}
	}
	return r.Aggregate(pids)
}

// ProcessUsage is one process's readings: GPU as busy percent per engine (summed per engine across a set, then the
// busiest engine taken), or the reason it cannot be read.
type ProcessUsage struct {
	CPU        Reading
	Memory     Reading
	Disk       Reading
	GPUEngines map[string]float64
	GPUReason  string

	// Who it is (from the listing).
	Name     string
	PPID     int
	Start    time.Time
	StartKey int64
}

// procEntry is one process of a listing, filled in by the platform.
type procEntry struct {
	PID, PPID, PGID int
	// StartKey identifies the process together with its pid across samples (the platform's own start stamp).
	StartKey int64
	// Start is when it started (zero = unknown).
	Start time.Time

	CPU        time.Duration // user + system
	HasCPU     bool
	CPUProblem string
	Memory     uint64 // private bytes
	HasMemory  bool
	MemProblem string
	// Disk is the bytes it read from and wrote to storage so far (cumulative).
	Disk        uint64
	HasDisk     bool
	DiskProblem string
	// Name is the image / command name.
	Name string
	// Gone: it exited between the listing and the measuring.
	Gone bool
}

type platform interface {
	// list lists every process; what it can fill cheaply for all of them it fills (Windows: CPU and memory, Linux: CPU).
	list() ([]procEntry, error)
	// listsCPU: list gives every process's CPU time, so a process missing from the previous listing is new since then.
	listsCPU() bool
	// processGroups: PGID means something (Unix).
	processGroups() bool
	// measure fills what list left out, for one process that is watched (disk included where the platform has it).
	measure(e *procEntry)
	// diskUnavailable is the reason no process gets a disk reading on this platform ("" = measure fills it).
	diskUnavailable() string
	logicalCPUs() int
	totalMemory() (uint64, error)
}

type gpuSource interface {
	// sample gives, for the processes asked about, each one's busy percent per engine since the previous call, and a
	// reason for those whose use cannot be read. err: the source cannot read anything (its reason applies to all).
	sample(pids []int, at time.Time) (busy map[int]map[string]float64, reasons map[int]string, err error)
}

type procKey struct {
	pid   int
	start int64
}

// gpuTotals is a GPU source that also sees every process's engines (Windows PDH): the busiest engine of the whole
// machine, summed over all processes, from the last sample.
type gpuTotals interface {
	totals() map[string]float64
}

// Sampler takes samples; it keeps the previous one's CPU times to turn them into rates. Safe for concurrent use
// (samples are taken one at a time).
type Sampler struct {
	mu       sync.Mutex
	plat     platform
	gpu      gpuSource
	gpuError string // the GPU source could not be set up: the reason for every process
	now      func() time.Time

	prev         map[procKey]time.Duration
	prevDisk     map[procKey]uint64
	prevAt       time.Time
	prevComplete bool

	sys         systemSource
	cmdLines    map[procKey]CommandLine
	readCmdLine func(pid int) (string, error)

	memOnce  sync.Once
	memTotal uint64
	memErr   error
}

// New returns a sampler for this machine.
func New() *Sampler {
	gpu, err := newGPUSource()
	s := newSampler(newPlatform(), gpu, time.Now)
	if err != nil {
		s.gpuError = err.Error()
	}
	s.sys = newSystemSource()
	return s
}

func newSampler(p platform, g gpuSource, now func() time.Time) *Sampler {
	return &Sampler{plat: p, gpu: g, now: now, cmdLines: map[procKey]CommandLine{}, readCmdLine: readCommandLine}
}

// TotalMemory is the machine's physical memory in bytes.
func (s *Sampler) TotalMemory() (uint64, error) {
	s.memOnce.Do(func() { s.memTotal, s.memErr = s.plat.totalMemory() })
	return s.memTotal, s.memErr
}

// errGPUNotSetUp is what a sampler without a GPU source reports.
var errGPUNotSetUp = errors.New(ReasonGPUCounters)

// Sample takes one sample of the requested groups and of Vantaloom itself.
func (s *Sampler) Sample(req Request) (*Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries, err := s.plat.list()
	if err != nil {
		return nil, err
	}
	at := s.now()
	t := newTree(entries, s.plat.processGroups())

	groupSets := make([][]int, len(req.Groups))
	claimed := map[int]bool{}
	tiers := map[int]bool{}
	for _, g := range req.Groups {
		tiers[g.Tier] = true
	}
	order := make([]int, 0, len(tiers))
	for tier := range tiers {
		order = append(order, tier)
	}
	sort.Ints(order)
	for _, tier := range order {
		claimedBefore := maps.Clone(claimed)
		for i, g := range req.Groups {
			if g.Tier != tier {
				continue
			}
			set := t.resolve([]int{g.RootPID}, g.MemberPIDs, true)
			kept := set[:0]
			for _, pid := range set {
				if !claimedBefore[pid] {
					kept = append(kept, pid)
				}
			}
			groupSets[i] = kept
			for _, pid := range kept {
				claimed[pid] = true
			}
		}
	}
	var selfSet []int
	for _, pid := range t.resolve(req.SelfRoots, nil, false) {
		if !claimed[pid] {
			selfSet = append(selfSet, pid)
		}
	}

	// Watched processes, groups first: the cap leaves Vantaloom's own tail unmeasured before any group.
	seen := map[int]bool{}
	var watched []int
	for _, set := range append(groupSets, selfSet) {
		for _, pid := range set {
			if !seen[pid] {
				seen[pid] = true
				watched = append(watched, pid)
			}
		}
	}
	measuredPIDs, skipped := watched, []int(nil)
	if len(watched) > MaxMeasured {
		measuredPIDs, skipped = watched[:MaxMeasured], watched[MaxMeasured:]
	}
	for _, pid := range measuredPIDs {
		e := t.byPID[pid]
		if !e.HasCPU || !e.HasMemory {
			s.plat.measure(e)
		}
	}
	var live []int
	for _, pid := range measuredPIDs {
		if !t.byPID[pid].Gone {
			live = append(live, pid)
		}
	}

	stale := req.MaxBaselineAge > 0 && !s.prevAt.IsZero() && at.Sub(s.prevAt) > req.MaxBaselineAge

	var busy map[int]map[string]float64
	var gpuReasons map[int]string
	gpuErr := s.gpuError
	if s.gpu == nil {
		if gpuErr == "" {
			gpuErr = errGPUNotSetUp.Error()
		}
	} else if gpuErr == "" {
		b, r, err := s.gpu.sample(live, at)
		if err != nil {
			gpuErr = err.Error()
		}
		busy, gpuReasons = b, r
		if stale && gpuErr == "" {
			gpuErr = ReasonWarmingUp
		}
	}

	res := &Result{At: at, Groups: make(map[string]Group, len(req.Groups)), Processes: make(map[int]ProcessUsage, len(watched))}
	diskWhy := s.plat.diskUnavailable()
	nextDisk := make(map[procKey]uint64, len(live))
	for _, pid := range live {
		e := t.byPID[pid]
		u := ProcessUsage{CPU: s.cpuRate(e, at), Name: e.Name, PPID: e.PPID, Start: e.Start, StartKey: e.StartKey}
		if stale && u.CPU.OK {
			u.CPU = missing(ReasonWarmingUp)
		}
		switch {
		case diskWhy != "":
			u.Disk = missing(diskWhy)
		case !e.HasDisk:
			u.Disk = missing(orRead(e.DiskProblem))
		default:
			nextDisk[procKey{e.PID, e.StartKey}] = e.Disk
			u.Disk = s.diskRate(e, at)
			if stale && u.Disk.OK {
				u.Disk = missing(ReasonWarmingUp)
			}
		}
		if e.HasMemory {
			u.Memory = measured(float64(e.Memory))
		} else {
			u.Memory = missing(orRead(e.MemProblem))
		}
		switch {
		case gpuErr != "":
			u.GPUReason = gpuErr
		case gpuReasons[pid] != "":
			u.GPUReason = gpuReasons[pid]
		default:
			u.GPUEngines = busy[pid]
		}
		res.Processes[pid] = u
	}
	for _, pid := range skipped {
		e := t.byPID[pid]
		res.Processes[pid] = ProcessUsage{CPU: missing(ReasonTooMany), Memory: missing(ReasonTooMany), Disk: missing(ReasonTooMany),
			GPUReason: ReasonTooMany, Name: e.Name, PPID: e.PPID, Start: e.Start, StartKey: e.StartKey}
	}

	var totals map[string]float64
	if gt, ok := s.gpu.(gpuTotals); ok && gpuErr == "" {
		totals = gt.totals()
	}
	if s.sys != nil {
		res.System = s.sys.sample(at, totals, gpuErr)
	}

	next := make(map[procKey]time.Duration, len(entries))
	for i := range entries {
		e := &entries[i]
		if e.HasCPU && !e.Gone {
			next[procKey{e.PID, e.StartKey}] = e.CPU
		}
	}
	s.prev, s.prevDisk, s.prevAt, s.prevComplete = next, nextDisk, at, s.plat.listsCPU()

	alive := func(set []int) []int {
		out := set[:0:0]
		for _, pid := range set {
			if e := t.byPID[pid]; e != nil && !e.Gone {
				out = append(out, pid)
			}
		}
		return out
	}
	for i, g := range req.Groups {
		pids := alive(groupSets[i])
		res.Groups[g.Key] = Group{Usage: res.Aggregate(pids), PIDs: pids}
	}
	res.SelfPIDs = alive(selfSet)
	res.Self = res.Aggregate(res.SelfPIDs)
	return res, nil
}

// diskRate is a process's disk bytes per second since the previous sample (a process that started since then counts
// all of its bytes; one watched for the first time has no baseline yet).
func (s *Sampler) diskRate(e *procEntry, at time.Time) Reading {
	if s.prevAt.IsZero() || !at.After(s.prevAt) {
		return missing(ReasonWarmingUp)
	}
	secs := at.Sub(s.prevAt).Seconds()
	if prev, ok := s.prevDisk[procKey{e.PID, e.StartKey}]; ok {
		if e.Disk < prev {
			return measured(0)
		}
		return measured(float64(e.Disk-prev) / secs)
	}
	if !e.Start.IsZero() && !e.Start.Before(s.prevAt) {
		return measured(float64(e.Disk) / secs)
	}
	return missing(ReasonWarmingUp)
}

func orRead(problem string) string {
	if problem == "" {
		return ReasonReadFailed
	}
	return problem
}

// cpuRate is a process's CPU use since the previous sample, in percent of the whole machine.
func (s *Sampler) cpuRate(e *procEntry, at time.Time) Reading {
	if !e.HasCPU {
		return missing(orRead(e.CPUProblem))
	}
	if s.prevAt.IsZero() || !at.After(s.prevAt) {
		return missing(ReasonWarmingUp)
	}
	n := s.plat.logicalCPUs()
	if n < 1 {
		n = 1
	}
	capacity := at.Sub(s.prevAt).Seconds() * float64(n)
	if prev, ok := s.prev[procKey{e.PID, e.StartKey}]; ok {
		d := e.CPU - prev
		if d < 0 {
			d = 0
		}
		return measured(d.Seconds() / capacity * 100)
	}
	// No baseline: a process that did not exist at the previous sample spent all of its CPU time since then.
	if s.prevComplete || (!e.Start.IsZero() && !e.Start.Before(s.prevAt)) {
		return measured(e.CPU.Seconds() / capacity * 100)
	}
	return missing(ReasonWarmingUp)
}

// Aggregate adds up a set of processes: CPU and memory summed, GPU summed per engine and the busiest engine taken.
// One process that cannot be read makes that reading missing for the whole set.
func (r *Result) Aggregate(pids []int) Usage {
	u := Usage{Processes: len(pids), Network: missing(ReasonNetNoPerProcess)}
	var cpu, mem, disk float64
	var cpuWhy, memWhy, gpuWhy, diskWhy string
	engines := map[string]float64{}
	for _, pid := range pids {
		p, ok := r.Processes[pid]
		if !ok {
			continue
		}
		if p.CPU.OK {
			cpu += p.CPU.Value
		} else if cpuWhy == "" {
			cpuWhy = p.CPU.Reason
		}
		if p.Memory.OK {
			mem += p.Memory.Value
		} else if memWhy == "" {
			memWhy = p.Memory.Reason
		}
		if p.Disk.OK {
			disk += p.Disk.Value
		} else if diskWhy == "" {
			diskWhy = orRead(p.Disk.Reason)
		}
		if p.GPUReason != "" {
			if gpuWhy == "" {
				gpuWhy = p.GPUReason
			}
			continue
		}
		for eng, v := range p.GPUEngines {
			engines[eng] += v
		}
	}
	if cpuWhy != "" {
		u.CPU = missing(cpuWhy)
	} else {
		u.CPU = measured(clampPercent(cpu))
	}
	if memWhy != "" {
		u.Memory = missing(memWhy)
	} else {
		u.Memory = measured(mem)
	}
	if diskWhy != "" {
		u.Disk = missing(diskWhy)
	} else {
		u.Disk = measured(disk)
	}
	if gpuWhy != "" {
		u.GPU = missing(gpuWhy)
	} else {
		busiest := 0.0
		for _, v := range engines {
			busiest = max(busiest, v)
		}
		u.GPU = measured(clampPercent(busiest))
	}
	return u
}

func clampPercent(v float64) float64 {
	return min(max(v, 0), 100)
}

// tree indexes a listing by pid, parent and process group.
type tree struct {
	byPID    map[int]*procEntry
	children map[int][]*procEntry
	byPGID   map[int][]int
}

func newTree(entries []procEntry, groups bool) *tree {
	t := &tree{byPID: make(map[int]*procEntry, len(entries)), children: map[int][]*procEntry{}}
	if groups {
		t.byPGID = map[int][]int{}
	}
	for i := range entries {
		e := &entries[i]
		t.byPID[e.PID] = e
		if e.PPID != e.PID {
			t.children[e.PPID] = append(t.children[e.PPID], e)
		}
		if groups && e.PGID > 0 {
			t.byPGID[e.PGID] = append(t.byPGID[e.PGID], e.PID)
		}
	}
	return t
}

// resolve is roots ∪ members ∪ (withGroup, Unix) the roots' process groups ∪ every descendant of those, sorted.
// A child that claims to have started before its parent is not the parent's (the parent's pid was reused).
func (t *tree) resolve(roots, members []int, withGroup bool) []int {
	in := map[int]bool{}
	var queue []int
	add := func(pid int) {
		if pid <= 0 || in[pid] || t.byPID[pid] == nil {
			return
		}
		in[pid] = true
		queue = append(queue, pid)
	}
	for _, pid := range roots {
		add(pid)
		if withGroup && t.byPGID != nil && pid > 0 {
			for _, member := range t.byPGID[pid] {
				add(member)
			}
		}
	}
	for _, pid := range members {
		add(pid)
	}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		parent := t.byPID[pid]
		for _, c := range t.children[pid] {
			if !parent.Start.IsZero() && !c.Start.IsZero() && c.Start.Before(parent.Start) {
				continue
			}
			add(c.PID)
		}
	}
	out := make([]int, 0, len(in))
	for pid := range in {
		out = append(out, pid)
	}
	sort.Ints(out)
	return out
}
