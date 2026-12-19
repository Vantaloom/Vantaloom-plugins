package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"vantaloom.dev/sdk/go/proc"
)

const (
	DefaultMaxInMemoryShellBytes = 2 * 1024 * 1024 // 2 MiB bounded in-memory capture per process
	DefaultHeadTailBudgetBytes   = 32 * 1024       // 32 KiB default Head+Tail model return budget
	MaxRetainedExitedShells      = 64              // Maximum FIFO-retained exited shells before eviction
	maxStderrBytes               = 64 * 1024
	stderrBudgetBytes            = 8 * 1024
	processEventOutputBytes      = 2000
)

var (
	ErrUnknownShell              = errors.New("harness: unknown shell_id")
	ErrShellConversationMismatch = errors.New("harness: shell_id belongs to a different conversation")
)

type ctxKeyConversationID struct{}

// WithConversationID attaches a caller conversation ID to `ctx` so `ProcessSupervisor` operations
// strictly enforce shell ownership boundaries across conversations.
func WithConversationID(ctx context.Context, conversationID string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, ctxKeyConversationID{}, strings.TrimSpace(conversationID))
}

// ConversationIDFromContext retrieves a caller conversation ID bound via `WithConversationID`.
func ConversationIDFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	v, ok := ctx.Value(ctxKeyConversationID{}).(string)
	return v, ok
}

// ExecSpec describes a supervised command execution request.
type ExecSpec struct {
	ConversationID string
	ShellID        string
	Command        string
	Purpose        string
	Background     bool
	NotifyAfter    time.Duration
	Args           []string
	Cwd            string
	Env            []string
	ExtraEnv       []string
	PrependPathDir string
	WaitDuration   time.Duration
	MaxReturnBytes int
}

// ExecSnapshot represents a bounded, cursor-aware snapshot of a supervised process.
type ExecSnapshot struct {
	ShellID      string `json:"shellId"`
	Command      string `json:"command,omitempty"`
	Purpose      string `json:"purpose,omitempty"`
	Cwd          string `json:"cwd,omitempty"`
	Background   bool   `json:"background,omitempty"`
	StartedAtMs  int64  `json:"startedAtMs,omitempty"`
	EndedAtMs    int64  `json:"endedAtMs,omitempty"`
	Running      bool   `json:"running"`
	Killed       bool   `json:"killed,omitempty"`
	NotifyAtMs   int64  `json:"notifyAtMs,omitempty"`
	Stderr       string `json:"stderr,omitempty"`
	ExitCode     *int   `json:"exitCode,omitempty"`
	Output       string `json:"output"`
	Truncated    bool   `json:"truncated,omitempty"`
	TotalBytes   uint64 `json:"totalBytes"`
	OmittedBytes uint64 `json:"omittedBytes,omitempty"`
	NextOffset   uint64 `json:"nextOffset"`
}

type managedShell struct {
	id             string
	conversationID string
	command        string
	purpose        string
	cwd            string
	background     atomic.Bool
	startedAt      time.Time
	notifyAt       time.Time
	mp             *proc.ManagedProcess
	stdinW         *io.PipeWriter
	stdinMu        sync.Mutex
	stdinClosed    bool
	cancel         context.CancelFunc
	exitedCh       chan struct{}

	mu            sync.Mutex
	notifyCh      chan struct{}
	buf           []byte
	baseOffset    uint64
	totalBytes    uint64
	exited        bool
	exitCode      int
	endedAt       time.Time
	killRequested bool
	stderr        []byte
}

// stderrWriter tees standard error into the shell's interleaved buffer and its own stderr tail.
type stderrWriter struct{ s *managedShell }

func (w stderrWriter) Write(p []byte) (int, error) {
	w.s.mu.Lock()
	tail := p
	if len(tail) > maxStderrBytes {
		tail = tail[len(tail)-maxStderrBytes:]
	}
	if over := len(w.s.stderr) + len(tail) - maxStderrBytes; over > 0 {
		w.s.stderr = append(w.s.stderr[:0], w.s.stderr[over:]...)
	}
	w.s.stderr = append(w.s.stderr, tail...)
	w.s.mu.Unlock()
	return w.s.Write(p)
}

func (s *managedShell) requestKill() {
	s.mu.Lock()
	if !s.exited {
		s.killRequested = true
	}
	s.mu.Unlock()
}

func (s *managedShell) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	s.mu.Lock()
	s.totalBytes += uint64(len(p))
	if len(p) >= DefaultMaxInMemoryShellBytes {
		tail := p[len(p)-DefaultMaxInMemoryShellBytes:]
		s.buf = append(s.buf[:0], tail...)
		s.baseOffset = s.totalBytes - uint64(len(s.buf))
	} else {
		if len(s.buf)+len(p) > DefaultMaxInMemoryShellBytes {
			drop := len(s.buf) + len(p) - DefaultMaxInMemoryShellBytes
			s.buf = append(s.buf[:0], s.buf[drop:]...)
			s.baseOffset += uint64(drop)
		}
		s.buf = append(s.buf, p...)
	}
	ch := s.notifyCh
	s.notifyCh = make(chan struct{})
	s.mu.Unlock()
	close(ch)
	return len(p), nil
}

func (s *managedShell) markExited(code int) {
	s.mu.Lock()
	already := s.exited
	s.exited = true
	s.exitCode = code
	if s.endedAt.IsZero() {
		s.endedAt = time.Now()
	}
	ch := s.notifyCh
	s.notifyCh = make(chan struct{})
	s.mu.Unlock()
	close(ch)
	if !already {
		close(s.exitedCh)
	}
}

func (s *managedShell) checkOwnership(ctx context.Context) error {
	if s.conversationID == "" {
		return nil
	}
	if callerConv, hasCaller := ConversationIDFromContext(ctx); hasCaller && callerConv != s.conversationID {
		return fmt.Errorf("%w: shell_id %s", ErrShellConversationMismatch, s.id)
	}
	return nil
}

func (s *managedShell) describe(exited bool, code int, endedAt time.Time, killed bool) ExecSnapshot {
	snap := ExecSnapshot{
		ShellID:     s.id,
		Command:     s.command,
		Purpose:     s.purpose,
		Cwd:         s.cwd,
		Background:  s.background.Load(),
		StartedAtMs: s.startedAt.UnixMilli(),
		Running:     !exited,
	}
	if !s.notifyAt.IsZero() {
		snap.NotifyAtMs = s.notifyAt.UnixMilli()
	}
	if exited {
		c := code
		snap.ExitCode = &c
		snap.Killed = killed
		if !endedAt.IsZero() {
			snap.EndedAtMs = endedAt.UnixMilli()
		}
	}
	return snap
}

func (s *managedShell) closeStdin() {
	s.stdinMu.Lock()
	if !s.stdinClosed && s.stdinW != nil {
		s.stdinClosed = true
		_ = s.stdinW.Close()
	}
	s.stdinMu.Unlock()
}

// FormatBoundedOutput preserves Head (40% — startup config/errors) + Tail (60% — final stacktrace/exit status)
// when `raw` exceeds `maxBytes`, normalizing line endings to LF.
func FormatBoundedOutput(raw []byte, maxBytes int) (text string, truncated bool, omittedBytes uint64) {
	lf := []byte(NormalizeLF([]byte(decodeProcessOutput(raw))))
	if maxBytes <= 0 || len(lf) <= maxBytes {
		return string(lf), false, 0
	}
	headLen := (maxBytes * 2) / 5
	tailLen := maxBytes - headLen
	for headLen > 0 && (lf[headLen]&0xC0) == 0x80 {
		headLen--
	}
	tailStart := len(lf) - tailLen
	for tailStart < len(lf) && (lf[tailStart]&0xC0) == 0x80 {
		tailStart++
	}
	omitted := uint64(tailStart - headLen)
	var b bytes.Buffer
	b.Grow(headLen + (len(lf) - tailStart) + 96)
	b.Write(lf[:headLen])
	fmt.Fprintf(&b, "\n... [truncated %d bytes; call process_output with nextOffset for incremental logs] ...\n", omitted)
	b.Write(lf[tailStart:])
	return b.String(), true, omitted
}

func notifyTime(after time.Duration) time.Time {
	if after <= 0 {
		return time.Time{}
	}
	return time.Now().Add(after)
}
