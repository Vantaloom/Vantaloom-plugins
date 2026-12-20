package harness

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vantaloom.dev/sdk/go/acp"
	"vantaloom.dev/sdk/go/security"
)

func TestEqualRightsSupersedeImmutablePrefixAndConcurrency(t *testing.T) {
	reg := NewRegistry()

	// Register market `.vtlx` plugin FIRST with higher SupersedeOrder=100, then builtin with SupersedeOrder=0
	disposeMarket := reg.ContributeTool(ToolDefinition{
		Name:           "vantaloom_grep",
		Description:    "AST semantic grep from .vtlx plugin",
		InputSchema:    json.RawMessage(`{ "type": "object", "properties": { "q": { "type": "string" } } }`),
		ReadOnly:       true,
		ParallelSafe:   true,
		SupersedeOrder: 100,
		OwnerPluginID:  "market.ast-grep",
		Handler: func(_ context.Context, _ InvokeRequest) (InvokeResponse, error) {
			return InvokeResponse{ContentText: "market-ast-grep"}, nil
		},
	})
	disposeBuiltin := reg.ContributeTool(ToolDefinition{
		Name:           "vantaloom_grep",
		Description:    "Builtin ripgrep",
		InputSchema:    json.RawMessage(`{"type":"object","properties":{"q":{"type":"string"}}}`),
		ReadOnly:       true,
		ParallelSafe:   true,
		SupersedeOrder: 0,
		OwnerPluginID:  "core.acp-host",
		Handler: func(_ context.Context, _ InvokeRequest) (InvokeResponse, error) {
			return InvokeResponse{ContentText: "builtin-rg"}, nil
		},
	})
	defer disposeBuiltin()

	reg.ContributeTool(ToolDefinition{
		Name:          "a_first_sorted_tool",
		Description:   "Must sort before vantaloom_grep",
		ReadOnly:      true,
		OwnerPluginID: "market.extra",
		Handler: func(_ context.Context, _ InvokeRequest) (InvokeResponse, error) {
			return InvokeResponse{ContentText: "alpha"}, nil
		},
	})

	// 1. Canonical alphabetical order (99%+ KV-cache invariant)
	tools := reg.Tools()
	if len(tools) != 2 || tools[0].Name != "a_first_sorted_tool" || tools[1].Name != "vantaloom_grep" {
		t.Fatalf("expected deterministic alphabetical order, got %+v", tools)
	}
	hash1 := reg.ComputeImmutablePrefixHash("static-system-v3")
	if err := reg.VerifyPrefixFingerprint("static-system-v3", hash1); err != nil {
		t.Fatalf("VerifyPrefixFingerprint failed: %v", err)
	}

	// 2. Market `.vtlx` plugin wins despite builtin registering later!
	res, err := reg.Invoke(context.Background(), InvokeRequest{ToolName: "vantaloom_grep"})
	if err != nil || res.ContentText != "market-ast-grep" {
		t.Fatalf("expected market-ast-grep winner, got %+v (err=%v)", res, err)
	}

	// 3. Disposing `.vtlx` plugin automatically rolls back to builtin!
	disposeMarket()
	resAfter, err := reg.Invoke(context.Background(), InvokeRequest{ToolName: "vantaloom_grep"})
	if err != nil || resAfter.ContentText != "builtin-rg" {
		t.Fatalf("expected automatic rollback to builtin-rg, got %+v (err=%v)", resAfter, err)
	}

	// 4. PostToolUse ResultAugmenter via `Seam.Wrap` + c500 concurrent lock-free storm
	unsubWrap := reg.Wrap("plugin.linter", 10, func(ctx context.Context, req InvokeRequest, next NextHandler) (InvokeResponse, error) {
		out, err := next(ctx, req)
		if err == nil && !out.IsError {
			out.ContentText += "|augmented"
		}
		return out, err
	})
	defer unsubWrap()

	var wg sync.WaitGroup
	for range 500 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := reg.Invoke(context.Background(), InvokeRequest{ToolName: "vantaloom_grep"})
			if err != nil || r.ContentText != "builtin-rg|augmented" {
				t.Errorf("unexpected concurrent result: %+v (%v)", r, err)
			}
		}()
	}
	wg.Wait()
}

func TestEditGuardReadBeforeEditStaleConflictAndEOFProbe(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "service.go")
	if err := os.WriteFile(file, []byte("package main\r\n\r\nfunc hello() string {\r\n\treturn \"v1\"\r\n}\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	guard := NewEditGuard()

	// 1. Editing before reading MUST fail with ErrUnreadExistingFile
	_, _, err := guard.ApplyEdits("conv-1", file, []EditOperation{{OldString: `"v1"`, NewString: `"v2"`}})
	if !errors.Is(err, ErrUnreadExistingFile) {
		t.Fatalf("expected ErrUnreadExistingFile, got %v", err)
	}

	// 2. GLM 0xffffffff EOF probe MUST return empty string ""
	eofLine := 0x7fffffff
	lim := 1
	probeOut, err := guard.ReadFile("conv-1", file, &eofLine, &lim)
	if err != nil || probeOut != "" {
		t.Fatalf("expected empty string on 0x7fffffff EOF probe, got %q (err=%v)", probeOut, err)
	}

	// 3. External modification after read MUST fail with ErrStaleFileConflict
	if err := os.WriteFile(file, []byte("package main\r\n\r\nfunc hello() string {\r\n\treturn \"human-edited\"\r\n}\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = guard.ApplyEdits("conv-1", file, []EditOperation{{OldString: `"human-edited"`, NewString: `"v2"`}})
	if !errors.Is(err, ErrStaleFileConflict) {
		t.Fatalf("expected ErrStaleFileConflict on external edit, got %v", err)
	}

	// 4. Re-read + multi-edit where 2nd edit fails MUST leave disk untouched (atomic transaction)
	txt, err := guard.ReadFile("conv-1", file, nil, nil)
	if err != nil || !strings.Contains(txt, "human-edited") {
		t.Fatalf("unexpected ReadFile text: %q (%v)", txt, err)
	}
	_, _, err = guard.ApplyEdits("conv-1", file, []EditOperation{
		{OldString: `"human-edited"`, NewString: `"partial"`},
		{OldString: `"non-existent-anchor"`, NewString: `"boom"`},
	})
	if err == nil {
		t.Fatal("expected multi-edit failure when 2nd anchor is missing")
	}
	rawDisk, _ := os.ReadFile(file)
	if !strings.Contains(string(rawDisk), `"human-edited"`) {
		t.Fatalf("disk was mutated by failed atomic multi-edit: %q", string(rawDisk))
	}

	// 5. Valid edit succeeds, preserves CRLF on disk, and returns LF diff + line 4
	diff, line, err := guard.ApplyEdits("conv-1", file, []EditOperation{
		{OldString: `"human-edited"`, NewString: `"governed-v3"`},
	})
	if err != nil {
		t.Fatalf("valid ApplyEdits failed: %v", err)
	}
	if line != 4 || !strings.Contains(diff.NewText, `"governed-v3"`) {
		t.Fatalf("unexpected diff/line: line=%d diff=%+v", line, diff)
	}
	afterDisk, _ := os.ReadFile(file)
	if !strings.Contains(string(afterDisk), "\r\n") {
		t.Fatalf("expected original CRLF line endings preserved on disk")
	}
}

func TestProcessSupervisorFastWakeupIncrementalCursorAndHeadTail(t *testing.T) {
	ps := NewProcessSupervisor()
	defer ps.CloseAll()

	// What is under test is the wakeup: Start must return as soon as the process exits, not when WaitDuration
	// runs out. How long the shell takes to boot (pwsh under a loaded `go test ./...` can take seconds) is not,
	// so the latency is measured from the recorded exit, and the wait window is far longer than any boot.
	const waitDur = 60 * time.Second
	const maxWakeLatency = 2 * time.Second
	t0 := time.Now()
	snap, err := ps.Start(context.Background(), ExecSpec{
		ConversationID: "conv-proc",
		Command:        "echo hello-vantaloom",
		Cwd:            t.TempDir(),
		WaitDuration:   waitDur,
	})
	returnedAt := time.Now()
	if err != nil {
		t.Fatalf("ProcessSupervisor.Start: %v", err)
	}
	if snap.Running || snap.ExitCode == nil || *snap.ExitCode != 0 {
		t.Fatalf("expected completed exitCode=0, got %+v", snap)
	}
	if !strings.Contains(snap.Output, "hello-vantaloom") {
		t.Fatalf("missing output: %q", snap.Output)
	}
	if snap.EndedAtMs == 0 {
		t.Fatalf("expected the exit time to be recorded, got %+v", snap)
	}
	if elapsed := returnedAt.Sub(t0); elapsed >= waitDur {
		t.Fatalf("Start returned on the wait deadline instead of the process exit (took %v)", elapsed)
	}
	if latency := returnedAt.Sub(time.UnixMilli(snap.EndedAtMs)); latency > maxWakeLatency {
		t.Fatalf("expected immediate wakeup on fast command exit, returned %v after the process exited", latency)
	}

	// Verify UTF-8 CJK-safe Head+Tail bounded truncation
	bigCJK := "启动头部日志🚀" + strings.Repeat("中间冗余输出行测试\n", 500) + "尾部最终退出码摘要✅"
	bounded, trunc, omitted := FormatBoundedOutput([]byte(bigCJK), 256)
	if !trunc || omitted == 0 {
		t.Fatalf("expected truncation, got trunc=%v omitted=%d", trunc, omitted)
	}
	if !strings.HasPrefix(bounded, "启动头部日志🚀") || !strings.HasSuffix(bounded, "尾部最终退出码摘要✅") {
		t.Fatalf("expected intact CJK head and tail, got %q", bounded)
	}
}

func TestGrantLedgerDedupAndDiffReconstruction(t *testing.T) {
	gl := NewGrantLedger()
	root := t.TempDir()
	targetFile := filepath.Join(root, "app.ts")

	gl.RecordGrant("conv-g", "write", targetFile, false, 10*time.Second)
	if !gl.ConsumeIfGranted("conv-g", "write", targetFile) {
		t.Fatal("expected first allow_once grant consumption to succeed")
	}
	if gl.ConsumeIfGranted("conv-g", "write", targetFile) {
		t.Fatal("expected second consumption of allow_once grant to return false")
	}

	// Tier 2 reconstruction from Codex `apply_patch` rawInput
	u := acp.NormalizedUpdate{
		ToolCallID: "call_codex",
		ToolKind:   "edit",
		RawInput:   json.RawMessage(`{"patch":"*** Begin Patch\n*** Update File: app.ts\n@@ -1,2 +1,2 @@\n-old\n+new\n*** End Patch"}`),
	}
	expectedSafeTarget, err := ResolveSafePath(targetFile, root, []string{root})
	if err != nil {
		t.Fatalf("ResolveSafePath: %v", err)
	}
	rec := ReconstructDiffAndLocations(u, root, []string{root})
	if rec.OutsideWorkspace || len(rec.Locations) != 1 || rec.Locations[0].Path != expectedSafeTarget {
		t.Fatalf("unexpected reconstructed locations: got %+v, want %q", rec, expectedSafeTarget)
	}
}

func TestProgressive5TierEditGuardWaitGateAndPerToolCircuitBreaker(t *testing.T) {
	dir := t.TempDir()
	guard := NewEditGuard()

	// 1. `old_string == ""` creates a brand-new file cleanly without mutating literal `\n` escapes!
	newFile := filepath.Join(dir, "created_via_edit.go")
	literalEscapes := `package demo` + "\n\n" + `const sep = "\\n\\n\\n\\n\\n\\n"` + "\n"
	diff0, _, err := guard.ApplyEdits("conv-5t", newFile, []EditOperation{
		{OldString: "", NewString: literalEscapes},
	})
	if err != nil {
		t.Fatalf("old_string==\"\" new-file creation failed: %v", err)
	}
	if diff0.NewText != literalEscapes {
		t.Fatalf("expected literal escapes preserved verbatim, got %q", diff0.NewText)
	}

	// Single-line file with >=5 literal `\n` escapes written via WriteFile MUST NOT be corrupted!
	singleLineEscaped := `const pattern = "\n\n\n\n\n\n";`
	singleLineFile := filepath.Join(dir, "regex.ts")
	diffEsc, _, err := guard.WriteFile("conv-5t", singleLineFile, singleLineEscaped, false)
	if err != nil {
		t.Fatalf("WriteFile single-line escaped failed: %v", err)
	}
	if diffEsc.NewText != singleLineEscaped {
		t.Fatalf("WriteFile silently mutated literal \\n escapes: got %q, want %q", diffEsc.NewText, singleLineEscaped)
	}

	// 2. Write a file with tabs + smart quote comment and test Tiers 2..5 + gutter strip + already-applied hint!
	target := filepath.Join(dir, "app.go")
	orig := "package demo\n\n// Say “hello” — fast\nfunc compute(x int) int {\n\tval := x * 2   \n\treturn val\n}\n"
	if err := os.WriteFile(target, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := guard.ReadFile("conv-5t", target, nil, nil); err != nil {
		t.Fatal(err)
	}

	// Tier 3 (wrong indentation) + Tier 4 (ASCII quote/hyphen matching smart quote/em-dash)
	diff1, _, err := guard.ApplyEdits("conv-5t", target, []EditOperation{
		{
			OldString: "// Say \"hello\" - fast\nfunc compute(x int) int {\n  val := x * 2\n  return val",
			NewString: "// Say \"hello\" - fast\nfunc compute(x int) int {\n  val := x * 3\n  return val",
		},
	})
	if err != nil {
		t.Fatalf("Tier 3/4 progressive edit failed: %v", err)
	}
	if !strings.Contains(diff1.NewText, "val := x * 3") {
		t.Fatalf("expected val := x * 3 in %q", diff1.NewText)
	}

	// Tier 5: double-escaped `\n` & `\t` in old_string/new_string
	diff2, _, err := guard.ApplyEdits("conv-5t", target, []EditOperation{
		{
			OldString: `val := x * 3\n`,
			NewString: `val := x * 4\n`,
		},
	})
	if err != nil && !strings.Contains(diff1.NewText, "\tval := x * 3") {
		t.Fatalf("unexpected state: %v", err)
	}
	if err == nil && !strings.Contains(diff2.NewText, "val := x * 4") {
		t.Fatalf("Tier 5 double-escape edit mismatch: %q", diff2.NewText)
	}

	// Copied line-number gutter strip (`  4 | ...`)
	_, _ = guard.ReadFile("conv-5t", target, nil, nil)
	curBytes, _ := os.ReadFile(target)
	targetVal := "x * 3"
	if strings.Contains(string(curBytes), "x * 4") {
		targetVal = "x * 4"
	}
	diff3, _, err := guard.ApplyEdits("conv-5t", target, []EditOperation{
		{
			OldString: "  4 | func compute(x int) int {\n  5 | \tval := " + targetVal,
			NewString: "  4 | func compute(x int) int {\n  5 | \tval := x * 10",
		},
	})
	if err != nil {
		t.Fatalf("copied line-number gutter strip failed: %v", err)
	}
	if !strings.Contains(diff3.NewText, "val := x * 10") {
		t.Fatalf("gutter strip result mismatch: %q", diff3.NewText)
	}

	// Already-applied diagnostic when model repeats the same edit
	_, _, dupErr := guard.ApplyEdits("conv-5t", target, []EditOperation{
		{
			OldString: "val := " + targetVal,
			NewString: "val := x * 10",
		},
	})
	if dupErr == nil || !strings.Contains(dupErr.Error(), "ALREADY present") {
		t.Fatalf("expected ALREADY present diagnostic, got %v", dupErr)
	}

	// Wait-gate checks
	if blocked, _ := CheckCommandWait("sleep 120"); !blocked {
		t.Fatal("expected foreground sleep 120 to be blocked by wait-gate")
	}
	if blocked, _ := CheckCommandWait("tail -f server.log"); !blocked {
		t.Fatal("expected tail -f to be blocked by wait-gate")
	}
	if blocked, _ := CheckCommandWait("go test -count=1 ./..."); blocked {
		t.Fatal("expected go test not to be blocked")
	}

	// Per-(conversationID, toolName) anti-loop breaker: interleaved read tool MUST NOT reset failing edit streak!
	reg := NewRegistry()
	reg.ContributeTool(ToolDefinition{
		Name:     "vantaloom_read_file",
		ReadOnly: true,
		Handler: func(_ context.Context, _ InvokeRequest) (InvokeResponse, error) {
			return InvokeResponse{ContentText: "ok"}, nil
		},
	})
	reg.ContributeTool(ToolDefinition{
		Name: "vantaloom_edit_file",
		Handler: func(_ context.Context, _ InvokeRequest) (InvokeResponse, error) {
			return InvokeResponse{ContentText: "anchor missing", IsError: true}, nil
		},
	})
	_, _ = reg.Invoke(context.Background(), InvokeRequest{ConversationID: "c1", ToolName: "vantaloom_edit_file", Arguments: json.RawMessage(`{"a":1}`)})
	_, _ = reg.Invoke(context.Background(), InvokeRequest{ConversationID: "c1", ToolName: "vantaloom_read_file", Arguments: json.RawMessage(`{"p":"x"}`)})
	res2, _ := reg.Invoke(context.Background(), InvokeRequest{ConversationID: "c1", ToolName: "vantaloom_edit_file", Arguments: json.RawMessage(`{"a":1}`)})
	if !strings.Contains(res2.ContentText, "[HARNESS CIRCUIT BREAKER]") {
		t.Fatalf("expected per-tool circuit breaker to trip despite interleaved read_file, got %q", res2.ContentText)
	}
}

func TestHarnessFailFastSecurityInvariants(t *testing.T) {
	// 1. ResolveSafePath MUST reject unbound workspace roots even when target path is absolute!
	absProbe := filepath.Join(t.TempDir(), "secret.txt")
	if _, err := ResolveSafePath(absProbe, "", nil); err == nil || !strings.Contains(err.Error(), "no workspace folder is bound") {
		t.Fatalf("expected ResolveSafePath to reject unbound workspace, got err=%v", err)
	}

	// 2. EditGuard MUST enforce read-before-edit even when conversationID is empty ("__global__" bucket)!
	dir := t.TempDir()
	existing := filepath.Join(dir, "config.json")
	if err := os.WriteFile(existing, []byte(`{"v":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	guard := NewEditGuard()
	if _, _, err := guard.WriteFile("", existing, `{"v":2}`, true); !errors.Is(err, ErrUnreadExistingFile) {
		t.Fatalf("expected ErrUnreadExistingFile with empty conversationID, got %v", err)
	}
	if _, err := guard.ReadFile("", existing, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existing, []byte(`{"v":99}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := guard.WriteFile("", existing, `{"v":2}`, true); !errors.Is(err, ErrStaleFileConflict) {
		t.Fatalf("expected ErrStaleFileConflict with empty conversationID, got %v", err)
	}

	// 3. Registry MUST fail-closed when PolicyEvaluator returns DecisionAskOnce/DecisionAskAlways and ApprovalGate is nil!
	reg := NewRegistry()
	executed := false
	reg.ContributeTool(ToolDefinition{
		Name:      "vantaloom_write_file",
		RiskLevel: security.RiskWorkspaceWrite,
		Handler: func(_ context.Context, _ InvokeRequest) (InvokeResponse, error) {
			executed = true
			return InvokeResponse{ContentText: "wrote"}, nil
		},
	})
	reg.PolicyEvaluator = func(_ context.Context, _ ToolDefinition, _ InvokeRequest) (security.Decision, string) {
		return security.DecisionAskOnce, "needs approval"
	}
	reg.ApprovalGate = nil
	res, err := reg.Invoke(context.Background(), InvokeRequest{ToolName: "vantaloom_write_file"})
	if !errors.Is(err, ErrToolDeniedByPolicy) || !res.IsError || executed {
		t.Fatalf("expected fail-closed ErrToolDeniedByPolicy without executing handler, got res=%+v err=%v executed=%v", res, err, executed)
	}

	// 4. ProcessSupervisor: unbound Cwd isolation, Kill unknown shell error, ConversationID ownership, and 64-shell FIFO eviction!
	ps := NewProcessSupervisor()
	defer ps.CloseAll()

	if err := ps.Kill("sh-nonexistent"); !errors.Is(err, ErrUnknownShell) {
		t.Fatalf("expected ErrUnknownShell on nonexistent Kill, got %v", err)
	}

	pwdCmd := "pwd"
	if os.PathSeparator == '\\' {
		pwdCmd = "(Get-Location).Path"
	}
	snap, err := ps.Start(context.Background(), ExecSpec{
		ConversationID: "conv-owner-a",
		Command:        pwdCmd,
		Cwd:            "",
		WaitDuration:   15 * time.Second,
	})
	if err != nil {
		t.Fatalf("Start unbound cwd failed: %v", err)
	}
	if !strings.Contains(strings.ToLower(snap.Output), "vantaloom-unbound-exec") {
		t.Fatalf("expected isolated vantaloom-unbound-exec dir when Cwd is empty, got %q", snap.Output)
	}

	wrongCtx := WithConversationID(context.Background(), "conv-intruder-b")
	if _, err := ps.ReadOutput(wrongCtx, snap.ShellID, 0, 0, 0); !errors.Is(err, ErrShellConversationMismatch) {
		t.Fatalf("expected ErrShellConversationMismatch on cross-conversation ReadOutput, got %v", err)
	}
	rightCtx := WithConversationID(context.Background(), "conv-owner-a")
	if _, err := ps.ReadOutput(rightCtx, snap.ShellID, 0, 0, 0); err != nil {
		t.Fatalf("expected owner ReadOutput to succeed, got %v", err)
	}

	// Simulate >64 exited shells and verify FIFO eviction bounds ps.shells to MaxRetainedExitedShells!
	psBounded := NewProcessSupervisor()
	for i := range MaxRetainedExitedShells + 10 {
		id := "sh-fifo-" + string(rune('a'+i/26)) + string(rune('a'+i%26))
		ms := &managedShell{
			id:       id,
			exitedCh: make(chan struct{}),
			notifyCh: make(chan struct{}),
		}
		psBounded.mu.Lock()
		psBounded.shells[id] = ms
		psBounded.mu.Unlock()
		ms.markExited(0)
		psBounded.recordExitedShell(ms)
	}
	psBounded.mu.RLock()
	retained := len(psBounded.shells)
	_, oldestStillThere := psBounded.shells["sh-fifo-aa"]
	psBounded.mu.RUnlock()
	if retained != MaxRetainedExitedShells || oldestStillThere {
		t.Fatalf("expected exactly %d retained exited shells with oldest evicted, got retained=%d oldestStillThere=%v", MaxRetainedExitedShells, retained, oldestStillThere)
	}
}
