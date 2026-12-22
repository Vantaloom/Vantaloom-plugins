package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"vantaloom.dev/sdk/go/proc"
)

// ProcessSupervisor manages background & foreground tool commands via `sdk/go/proc` (0 raw `os/exec`,
// non-breakaway JobObjects on Windows, `-pgid` + FD-3 parent-death watchdog on Unix).
type ProcessSupervisor struct {
	seq        atomic.Uint64
	mu         sync.RWMutex
	shells     map[string]*managedShell
	exitedFIFO []*managedShell
	onEvent    atomic.Pointer[func(ProcessEvent)]
}

// ProcessEvent reports what a background process did on its own: it exited, or it is still running at the
// time its caller asked to hear back (ExecSpec.NotifyAfter). Foreground commands produce no events.
type ProcessEvent struct {
	Kind           string // "exited" | "notify"
	ConversationID string
	Snapshot       ExecSnapshot
}

// SetEventHandler installs the callback for ProcessEvent (called on its own goroutine). nil removes it.
func (ps *ProcessSupervisor) SetEventHandler(fn func(ProcessEvent)) {
	if fn == nil {
		ps.onEvent.Store(nil)
		return
	}
	ps.onEvent.Store(&fn)
}

func (ps *ProcessSupervisor) emit(kind string, ms *managedShell) {
	fn := ps.onEvent.Load()
	if fn == nil {
		return
	}
	snap, err := ps.ReadOutput(context.Background(), ms.id, 0, 0, processEventOutputBytes)
	if err != nil {
		return
	}
	(*fn)(ProcessEvent{Kind: kind, ConversationID: ms.conversationID, Snapshot: snap})
}

func NewProcessSupervisor() *ProcessSupervisor {
	return &ProcessSupervisor{
		shells: make(map[string]*managedShell),
	}
}

func sanitizeUnboundExecDir(conversationID, shellID string) (string, error) {
	raw := strings.TrimSpace(conversationID)
	if raw == "" {
		raw = strings.TrimSpace(shellID)
	}
	sum := sha256.Sum256([]byte(raw))
	safeToken := hex.EncodeToString(sum[:8])
	dir := filepath.Join(os.TempDir(), "vantaloom-unbound-exec", safeToken)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("failed to create isolated unbound exec dir: %w", err)
	}
	return dir, nil
}

func (ps *ProcessSupervisor) compactExitedLocked() {
	if len(ps.exitedFIFO) == 0 {
		return
	}
	kept := ps.exitedFIFO[:0]
	for _, item := range ps.exitedFIFO {
		if cur, ok := ps.shells[item.id]; ok && cur == item {
			kept = append(kept, item)
		}
	}
	for i := len(kept); i < len(ps.exitedFIFO); i++ {
		ps.exitedFIFO[i] = nil
	}
	ps.exitedFIFO = kept
}

func (ps *ProcessSupervisor) recordExitedShell(ms *managedShell) {
	ps.mu.Lock()
	defer ps.mu.Unlock()
	if cur, ok := ps.shells[ms.id]; !ok || cur != ms {
		return
	}
	ps.exitedFIFO = append(ps.exitedFIFO, ms)
	ps.compactExitedLocked()
	for len(ps.exitedFIFO) > MaxRetainedExitedShells {
		evicted := ps.exitedFIFO[0]
		ps.exitedFIFO[0] = nil
		ps.exitedFIFO = ps.exitedFIFO[1:]
		if cur, ok := ps.shells[evicted.id]; ok && cur == evicted {
			delete(ps.shells, evicted.id)
		}
	}
}

func resolveShellCommand(command string, args []string) (string, []string) {
	if len(args) > 0 {
		return command, args
	}
	return shellInvocation(command)
}

func scrubSensitiveEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if strings.EqualFold(strings.TrimSpace(k), "VTL_INTERNAL_TOKEN") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// Start launches a supervised command and waits up to `spec.WaitDuration`.
func (ps *ProcessSupervisor) Start(parentCtx context.Context, spec ExecSpec) (ExecSnapshot, error) {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	specConv := strings.TrimSpace(spec.ConversationID)
	if callerConv, hasCaller := ConversationIDFromContext(parentCtx); hasCaller {
		if specConv == "" {
			specConv = callerConv
		} else if callerConv != specConv {
			return ExecSnapshot{}, fmt.Errorf("%w: spec conversation %q != context conversation %q", ErrShellConversationMismatch, specConv, callerConv)
		}
	}

	shellID := strings.TrimSpace(spec.ShellID)
	if shellID == "" {
		shellID = "sh-" + strconv.FormatUint(ps.seq.Add(1), 10)
	} else {
		ps.mu.RLock()
		prev := ps.shells[shellID]
		ps.mu.RUnlock()
		if prev != nil && prev.conversationID != "" && prev.conversationID != specConv {
			return ExecSnapshot{}, fmt.Errorf("%w: shell_id %s", ErrShellConversationMismatch, shellID)
		}
	}

	execDir := strings.TrimSpace(spec.Cwd)
	if execDir == "" {
		var dirErr error
		execDir, dirErr = sanitizeUnboundExecDir(specConv, shellID)
		if dirErr != nil {
			return ExecSnapshot{}, dirErr
		}
	}

	bin, args := resolveShellCommand(spec.Command, spec.Args)
	env := os.Environ()
	if len(spec.Env) > 0 {
		env = append(env, spec.Env...)
	}
	if len(spec.ExtraEnv) > 0 {
		env = proc.MergeLaunchEnv(env, spec.ExtraEnv)
	}
	if dir := strings.TrimSpace(spec.PrependPathDir); dir != "" {
		env = proc.PrependPathEnv(env, dir)
	}
	env = scrubSensitiveEnv(utf8ChildEnv(env))

	procCtx, cancel := context.WithCancel(context.Background())
	inR, inW := io.Pipe()
	ms := &managedShell{
		id:             shellID,
		conversationID: specConv,
		command:        spec.Command,
		purpose:        strings.TrimSpace(spec.Purpose),
		cwd:            execDir,
		startedAt:      time.Now(),
		notifyAt:       notifyTime(spec.NotifyAfter),
		stdinW:         inW,
		cancel:         cancel,
		exitedCh:       make(chan struct{}),
		notifyCh:       make(chan struct{}),
	}
	ms.background.Store(spec.Background)

	mp, err := proc.Start(procCtx, proc.Spec{
		Path:           bin,
		Args:           args,
		Dir:            execDir,
		Env:            env,
		AllowBreakaway: false,
		Stdin:          inR,
		Stdout:         ms,
		Stderr:         stderrWriter{s: ms},
	})
	if err != nil {
		_ = inR.Close()
		_ = inW.Close()
		cancel()
		return ExecSnapshot{}, err
	}
	ms.mp = mp

	ps.mu.Lock()
	if prev := ps.shells[shellID]; prev != nil {
		if prev.conversationID != "" && prev.conversationID != specConv {
			ps.mu.Unlock()
			ms.closeStdin()
			_ = inR.Close()
			cancel()
			_ = mp.KillTree()
			return ExecSnapshot{}, fmt.Errorf("%w: shell_id %s", ErrShellConversationMismatch, shellID)
		}
		prev.closeStdin()
		prev.cancel()
		_ = prev.mp.KillTree()
	}
	ps.shells[shellID] = ms
	ps.compactExitedLocked()
	ps.mu.Unlock()

	go func() {
		waitErr := mp.Wait()
		ms.closeStdin()
		_ = inR.Close()
		code := 0
		if waitErr != nil {
			var exitCodeProvider interface{ ExitCode() int }
			if errors.As(waitErr, &exitCodeProvider) {
				code = exitCodeProvider.ExitCode()
			} else {
				code = 1
			}
		}
		ms.markExited(code)
		ps.recordExitedShell(ms)
		if ms.background.Load() {
			ps.emit("exited", ms)
		}
	}()
	if !ms.notifyAt.IsZero() {
		time.AfterFunc(time.Until(ms.notifyAt), func() {
			ms.mu.Lock()
			running := !ms.exited
			ms.mu.Unlock()
			if running && ms.background.Load() {
				ps.emit("notify", ms)
			}
		})
	}

	waitDur := spec.WaitDuration
	if waitDur <= 0 {
		waitDur = 10 * time.Second
	}
	timer := time.NewTimer(waitDur)
	defer timer.Stop()

	select {
	case <-ms.exitedCh:
	case <-timer.C:
	case <-parentCtx.Done():
		cancel()
		_ = mp.KillTree()
		select {
		case <-ms.exitedCh:
		case <-time.After(150 * time.Millisecond):
		}
		partial, _ := ps.ReadOutput(context.Background(), shellID, 0, 0, spec.MaxReturnBytes)
		return partial, parentCtx.Err()
	}

	return ps.ReadOutput(parentCtx, shellID, 0, 0, spec.MaxReturnBytes)
}

// ReadOutput reads incremental output from `fromOffset`.
func (ps *ProcessSupervisor) ReadOutput(ctx context.Context, shellID string, fromOffset uint64, waitDuration time.Duration, maxReturnBytes int) (ExecSnapshot, error) {
	ps.mu.RLock()
	ms, ok := ps.shells[shellID]
	ps.mu.RUnlock()
	if !ok {
		return ExecSnapshot{}, fmt.Errorf("%w: %s", ErrUnknownShell, shellID)
	}
	if err := ms.checkOwnership(ctx); err != nil {
		return ExecSnapshot{}, err
	}

	if waitDuration > 0 {
		deadline := time.NewTimer(waitDuration)
		defer deadline.Stop()
		for {
			ms.mu.Lock()
			hasNew := ms.totalBytes > fromOffset || ms.exited
			ch := ms.notifyCh
			ms.mu.Unlock()
			if hasNew {
				break
			}
			select {
			case <-ch:
			case <-deadline.C:
				goto SNAPSHOT
			case <-ctx.Done():
				return ExecSnapshot{}, ctx.Err()
			}
		}
	}

SNAPSHOT:
	ms.mu.Lock()
	total := ms.totalBytes
	base := ms.baseOffset
	exited := ms.exited
	code := ms.exitCode
	endedAt := ms.endedAt
	killed := ms.killRequested
	stderrTail := append([]byte(nil), ms.stderr...)

	var slice []byte
	ringDropped := uint64(0)
	if fromOffset < total {
		start := fromOffset
		if start < base {
			ringDropped = base - start
			start = base
		}
		rel := start - base
		if rel < uint64(len(ms.buf)) {
			slice = append([]byte(nil), ms.buf[rel:]...)
		}
	}
	ms.mu.Unlock()

	if maxReturnBytes <= 0 {
		maxReturnBytes = DefaultHeadTailBudgetBytes
	}
	text, truncated, omitted := FormatBoundedOutput(slice, maxReturnBytes)
	totalOmitted := omitted + ringDropped
	if ringDropped > 0 {
		truncated = true
	}

	snap := ms.describe(exited, code, endedAt, killed)
	if len(stderrTail) > 0 {
		snap.Stderr, _, _ = FormatBoundedOutput(stderrTail, stderrBudgetBytes)
	}
	snap.Output = text
	snap.Truncated = truncated
	snap.TotalBytes = total
	snap.OmittedBytes = totalOmitted
	snap.NextOffset = total
	return snap, nil
}

// ListConversation returns output-less snapshots of every retained shell owned by `conversationID`.
func (ps *ProcessSupervisor) ListConversation(conversationID string) []ExecSnapshot {
	conv := strings.TrimSpace(conversationID)
	if conv == "" {
		return nil
	}
	ps.mu.RLock()
	var owned []*managedShell
	for _, ms := range ps.shells {
		if ms.conversationID == conv {
			owned = append(owned, ms)
		}
	}
	ps.mu.RUnlock()
	out := make([]ExecSnapshot, 0, len(owned))
	for _, ms := range owned {
		ms.mu.Lock()
		exited, code, endedAt, killed := ms.exited, ms.exitCode, ms.endedAt, ms.killRequested
		ms.mu.Unlock()
		out = append(out, ms.describe(exited, code, endedAt, killed))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartedAtMs != out[j].StartedAtMs {
			return out[i].StartedAtMs < out[j].StartedAtMs
		}
		return out[i].ShellID < out[j].ShellID
	})
	return out
}

// RunningProcess is one command still running, with the processes it holds (resource usage, L50 / L51).
type RunningProcess struct {
	ShellID        string
	ConversationID string
	Command        string
	Background     bool
	PID            int
	// MemberPIDs: the command's job members on Windows (proc.ManagedProcess.MemberPIDs); nil elsewhere.
	MemberPIDs []int
}

// RunningProcesses lists every command still running, across conversations. A command whose job cannot be listed
// is still reported (root pid only) and counted in failed.
func (ps *ProcessSupervisor) RunningProcesses() (out []RunningProcess, failed int) {
	ps.mu.RLock()
	shells := make([]*managedShell, 0, len(ps.shells))
	for _, ms := range ps.shells {
		shells = append(shells, ms)
	}
	ps.mu.RUnlock()
	for _, ms := range shells {
		ms.mu.Lock()
		exited := ms.exited
		ms.mu.Unlock()
		if exited || ms.mp == nil {
			continue
		}
		members, err := ms.mp.MemberPIDs()
		if err != nil {
			failed++
		}
		out = append(out, RunningProcess{
			ShellID:        ms.id,
			ConversationID: ms.conversationID,
			Command:        ms.command,
			Background:     ms.background.Load(),
			PID:            ms.mp.PID(),
			MemberPIDs:     members,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ShellID < out[j].ShellID })
	return out, failed
}
