package harness

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// KillConversationShells terminates all running shells owned by `conversationID` (used on `CloseSession`).
func (ps *ProcessSupervisor) KillConversationShells(conversationID string) int {
	conv := strings.TrimSpace(conversationID)
	if conv == "" {
		return 0
	}
	ps.mu.RLock()
	var targets []*managedShell
	for _, ms := range ps.shells {
		if ms.conversationID == conv {
			targets = append(targets, ms)
		}
	}
	ps.mu.RUnlock()

	killed := 0
	for _, ms := range targets {
		ms.mu.Lock()
		exited := ms.exited
		ms.mu.Unlock()
		if exited {
			continue
		}
		ms.requestKill()
		ms.closeStdin()
		ms.cancel()
		if ms.mp != nil {
			_ = ms.mp.KillTree()
		}
		killed++
	}
	return killed
}

// WaitForExit blocks until `shellID` terminates or `ctx` is cancelled.
func (ps *ProcessSupervisor) WaitForExit(ctx context.Context, shellID string) (int, error) {
	ps.mu.RLock()
	ms, ok := ps.shells[shellID]
	ps.mu.RUnlock()
	if !ok {
		return -1, fmt.Errorf("%w: %s", ErrUnknownShell, shellID)
	}
	if err := ms.checkOwnership(ctx); err != nil {
		return -1, err
	}
	select {
	case <-ms.mp.Done():
		ms.mu.Lock()
		code := ms.exitCode
		ms.mu.Unlock()
		return code, nil
	case <-ctx.Done():
		return -1, ctx.Err()
	}
}

// WriteInput writes `input` bytes to `shellID`'s standard input pipe.
func (ps *ProcessSupervisor) WriteInput(shellID string, input string, closeEOF bool) error {
	return ps.writeInputInternal(nil, shellID, input, closeEOF)
}

// WriteInputContext writes `input` bytes to `shellID` while enforcing conversation ownership from `ctx`.
func (ps *ProcessSupervisor) WriteInputContext(ctx context.Context, shellID string, input string, closeEOF bool) error {
	return ps.writeInputInternal(ctx, shellID, input, closeEOF)
}

func (ps *ProcessSupervisor) writeInputInternal(ctx context.Context, shellID string, input string, closeEOF bool) error {
	ps.mu.RLock()
	ms, ok := ps.shells[shellID]
	ps.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownShell, shellID)
	}
	if err := ms.checkOwnership(ctx); err != nil {
		return err
	}
	ms.mu.Lock()
	exited := ms.exited
	ms.mu.Unlock()
	if exited {
		return fmt.Errorf("shell_id %s has already exited", shellID)
	}
	ms.stdinMu.Lock()
	defer ms.stdinMu.Unlock()
	if ms.stdinClosed || ms.stdinW == nil {
		return fmt.Errorf("stdin for shell_id %s is already closed", shellID)
	}
	if input != "" {
		if _, err := io.WriteString(ms.stdinW, input); err != nil {
			return err
		}
	}
	if closeEOF {
		ms.stdinClosed = true
		return ms.stdinW.Close()
	}
	return nil
}

// Kill terminates `shellID`'s entire process tree while retaining its final output buffer for inspection.
func (ps *ProcessSupervisor) Kill(shellID string) error {
	return ps.KillContext(nil, shellID)
}

// KillContext terminates `shellID` while enforcing conversation ownership from `ctx`.
func (ps *ProcessSupervisor) KillContext(ctx context.Context, shellID string) error {
	ps.mu.RLock()
	ms, ok := ps.shells[shellID]
	ps.mu.RUnlock()
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnknownShell, shellID)
	}
	if err := ms.checkOwnership(ctx); err != nil {
		return err
	}
	ms.requestKill()
	ms.closeStdin()
	ms.cancel()
	return ms.mp.KillTree()
}

// Release kills `shellID` (if still running) and removes its buffer handle.
func (ps *ProcessSupervisor) Release(shellID string) error {
	return ps.ReleaseContext(nil, shellID)
}

// ReleaseContext kills and removes `shellID` while enforcing conversation ownership from `ctx`.
func (ps *ProcessSupervisor) ReleaseContext(ctx context.Context, shellID string) error {
	ps.mu.Lock()
	ms, ok := ps.shells[shellID]
	if ok {
		if err := ms.checkOwnership(ctx); err != nil {
			ps.mu.Unlock()
			return err
		}
		delete(ps.shells, shellID)
		ps.compactExitedLocked()
	}
	ps.mu.Unlock()
	if !ok {
		return nil
	}
	ms.closeStdin()
	ms.cancel()
	return ms.mp.KillTree()
}

// CloseConversation kills and removes all shells spawned under `conversationID`.
func (ps *ProcessSupervisor) CloseConversation(conversationID string) {
	ps.mu.Lock()
	var victim []*managedShell
	for id, ms := range ps.shells {
		if ms.conversationID == conversationID {
			victim = append(victim, ms)
			delete(ps.shells, id)
		}
	}
	ps.compactExitedLocked()
	ps.mu.Unlock()
	for _, ms := range victim {
		ms.closeStdin()
		ms.cancel()
		_ = ms.mp.KillTree()
	}
}

// CloseAll kills and reaps every managed process across all conversations.
func (ps *ProcessSupervisor) CloseAll() {
	ps.mu.Lock()
	all := make([]*managedShell, 0, len(ps.shells))
	for _, ms := range ps.shells {
		all = append(all, ms)
	}
	ps.shells = make(map[string]*managedShell)
	ps.exitedFIFO = nil
	ps.mu.Unlock()
	for _, ms := range all {
		ms.closeStdin()
		ms.cancel()
		_ = ms.mp.KillTree()
	}
}

// Detach turns a running foreground command into a background one.
func (ps *ProcessSupervisor) Detach(shellID string) {
	ps.mu.RLock()
	ms, ok := ps.shells[shellID]
	ps.mu.RUnlock()
	if !ok {
		return
	}
	ms.background.Store(true)
}
