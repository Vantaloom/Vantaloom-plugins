package sessiontools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func runPlan(t *testing.T, p *PlanToolProvider, session, args string) (string, bool, []any) {
	t.Helper()
	var published []any
	out, isErr, err := p.execute(context.Background(), session, json.RawMessage(args), func(u map[string]any) {
		published = append(published, u["entries"])
	})
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	return out, isErr, published
}

func TestPlanToolSetAppendUpdateClear(t *testing.T) {
	p := NewPlanToolProvider()
	out, isErr, _ := runPlan(t, p, "s1", `{"entries":[{"content":"读代码","status":"in_progress"},{"content":"改代码"}]}`)
	if isErr || !strings.Contains(out, "Plan (0/2 done)") || !strings.Contains(out, "1. [~] 读代码") {
		t.Fatalf("set: %q", out)
	}
	out, _, _ = runPlan(t, p, "s1", `{"action":"append","entries":[{"content":"跑测试"}]}`)
	if !strings.Contains(out, "3. [ ] 跑测试") {
		t.Fatalf("append: %q", out)
	}
	out, _, _ = runPlan(t, p, "s1", `{"updates":[{"step":1,"status":"completed"},{"step":2,"status":"in_progress"}]}`)
	if !strings.Contains(out, "Plan (1/3 done)") || !strings.Contains(out, "2. [~] 改代码") {
		t.Fatalf("update: %q", out)
	}
	if out, isErr, _ = runPlan(t, p, "s1", `{"action":"update","updates":[{"step":9,"status":"completed"}]}`); !isErr {
		t.Fatalf("an unknown step must fail loudly, got %q", out)
	}
	// Sessions are independent.
	if out, _, _ = runPlan(t, p, "s2", `{"action":"append","entries":[{"content":"别的会话"}]}`); !strings.Contains(out, "1. [ ] 别的会话") {
		t.Fatalf("session isolation: %q", out)
	}
	out, _, published := runPlan(t, p, "s1", `{"action":"clear"}`)
	if out != "Plan cleared." || len(published) != 1 {
		t.Fatalf("clear: %q %v", out, published)
	}
}
