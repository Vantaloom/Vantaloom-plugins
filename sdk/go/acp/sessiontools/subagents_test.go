package sessiontools

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"vantaloom.dev/sdk/go/acp"
)

func toolNames(p *SubagentToolProvider) []string {
	var names []string
	for _, t := range p.SessionTools() {
		names = append(names, t.Name)
	}
	return names
}

func yes() bool { return true }
func no() bool  { return false }

func TestSubagentToolsFitTheSession(t *testing.T) {
	caller := NewSubagentToolProvider(nil, yes, no, yes)
	if got := toolNames(caller); !slices.Equal(got, []string{"spawn_subagent", "send_message", "stop_subagent", "expect_wait"}) {
		t.Fatalf("caller tools = %v", got)
	}
	child := NewSubagentToolProvider(nil, no, yes, yes)
	if got := toolNames(child); !slices.Equal(got, []string{"finish_subagent", "send_message", "expect_wait"}) {
		t.Fatalf("sub-agent tools = %v", got)
	}
	if got := toolNames(NewSubagentToolProvider(nil, no, no, yes)); len(got) != 0 {
		t.Fatalf("a session the host runs no sub-agents for gets none, got %v", got)
	}
	if got := toolNames(NewSubagentToolProvider(nil, yes, no, no)); slices.Contains(got, "expect_wait") {
		t.Fatalf("no inbox, no expect_wait: %v", got)
	}
}

func tool(p *SubagentToolProvider, name string) SessionToolSpec {
	for _, t := range p.SessionTools() {
		if t.Name == name {
			return t
		}
	}
	panic("no tool " + name)
}

func TestSpawnSubagentPassesTheDispatch(t *testing.T) {
	var gotMethod string
	var got acp.SubagentRunParams
	p := NewSubagentToolProvider(func(_ context.Context, method string, params any, out any) error {
		gotMethod = method
		got = params.(acp.SubagentRunParams)
		*out.(*acp.SubagentRunResult) = acp.SubagentRunResult{Name: "查日志", Status: "running"}
		return nil
	}, yes, no, yes)
	ctx := WithToolCallID(context.Background(), "call-1")
	out, isErr, err := tool(p, "spawn_subagent").Execute(ctx, "s1", json.RawMessage(`{"description":"查日志","prompt":" read the log ","background":true}`), nil)
	if err != nil || isErr {
		t.Fatalf("spawn: %v %v %s", err, isErr, out)
	}
	if gotMethod != acp.MethodVantaloomSubagentRun || got.ToolCallID != "call-1" || got.Prompt != "read the log" || !got.Background {
		t.Fatalf("params = %s %+v", gotMethod, got)
	}
	if !strings.Contains(out, "background") || !strings.Contains(out, "Do not poll") {
		t.Fatalf("background result = %q", out)
	}
	if _, _, err := tool(p, "spawn_subagent").Execute(context.Background(), "s1", json.RawMessage(`{"description":"x","prompt":"y"}`), nil); err == nil {
		t.Fatal("no tool call id must fail")
	}
}

func TestFormatSubagentResult(t *testing.T) {
	cases := []struct {
		res    acp.SubagentRunResult
		isErr  bool
		expect string
	}{
		{acp.SubagentRunResult{Name: "a", Status: "finished", Report: "done: 3 files"}, false, "done: 3 files"},
		{acp.SubagentRunResult{Name: "a", Status: "finished", Report: "last words", Note: "it ended without calling finish_subagent"}, false, "without calling finish_subagent"},
		{acp.SubagentRunResult{Name: "a", Status: "stopped", Note: "Stopped by the user."}, true, "was stopped"},
		{acp.SubagentRunResult{Name: "a", Status: "failed", Note: "rate limited"}, true, "send_message"},
	}
	for _, c := range cases {
		out, isErr, _ := formatSubagentResult(c.res)
		if isErr != c.isErr || !strings.Contains(out, c.expect) {
			t.Fatalf("%+v -> %q (isErr %v)", c.res, out, isErr)
		}
	}
}

func TestFinishMessageStopAndExpectWaitCallTheHost(t *testing.T) {
	var calls []string
	p := NewSubagentToolProvider(func(_ context.Context, method string, params any, out any) error {
		calls = append(calls, method)
		if r, ok := out.(*acp.AgentMessageResult); ok {
			r.Delivery = "woke"
		}
		return nil
	}, no, yes, yes)
	if out, isErr, _ := tool(p, "finish_subagent").Execute(context.Background(), "c", json.RawMessage(`{"result":""}`), nil); !isErr || !strings.Contains(out, "result is required") {
		t.Fatalf("empty result = %q", out)
	}
	if _, isErr, _ := tool(p, "finish_subagent").Execute(context.Background(), "c", json.RawMessage(`{"result":"all good"}`), nil); isErr {
		t.Fatal("finish failed")
	}
	if out, _, _ := tool(p, "send_message").Execute(context.Background(), "c", json.RawMessage(`{"to":"parent","message":"halfway"}`), nil); !strings.Contains(out, "woken") && !strings.Contains(out, "working on it") {
		t.Fatalf("message = %q", out)
	}
	if _, isErr, _ := tool(p, "expect_wait").Execute(context.Background(), "c", json.RawMessage(`{"reason":"tests","minutes":5}`), nil); isErr {
		t.Fatal("expect_wait failed")
	}
	want := []string{acp.MethodVantaloomSubagentFinish, acp.MethodVantaloomAgentMessage, acp.MethodVantaloomWaitExpect}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls = %v", calls)
	}
	caller := NewSubagentToolProvider(func(context.Context, string, any, any) error { return errors.New("no sub-agent named \"x\"") }, yes, no, yes)
	if out, isErr, _ := tool(caller, "stop_subagent").Execute(context.Background(), "p", json.RawMessage(`{"name":"x"}`), nil); !isErr || !strings.Contains(out, "no sub-agent") {
		t.Fatalf("stop error = %q", out)
	}
}
