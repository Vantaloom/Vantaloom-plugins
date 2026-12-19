package sessiontools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"vantaloom.dev/sdk/go/acp"
)

// PlanToolProvider implements ACP's standard `session/update` `{ sessionUpdate: "plan", entries: [...] }` as the
// `update_plan` protocol tool. The plan is kept per session, so the model can set it once, append steps, mark
// individual steps, or clear it, instead of re-sending the whole list every time. Every call publishes the full
// resulting plan to the client and returns it to the model as a numbered checklist.
type PlanToolProvider struct {
	mu    sync.Mutex
	plans map[string][]acp.PlanEntry
}

func NewPlanToolProvider() *PlanToolProvider {
	return &PlanToolProvider{plans: make(map[string][]acp.PlanEntry)}
}

func (*PlanToolProvider) ID() string { return "acp.builtin.plan" }

const planToolSchema = `{"type":"object","properties":{` +
	`"action":{"type":"string","enum":["set","append","update","clear"],"description":"set: replace the whole plan with entries (default when entries are given). append: add entries after the existing steps. update: change the status of existing steps listed in updates. clear: remove the plan."},` +
	`"entries":{"type":"array","description":"Steps for set / append","items":{"type":"object","properties":{"content":{"type":"string","description":"Short imperative step title"},"status":{"type":"string","enum":["pending","in_progress","completed"]},"priority":{"type":"string","enum":["high","medium","low"]}},"required":["content"]}},` +
	`"updates":{"type":"array","description":"Status changes for update: step numbers are 1-based as shown in the last plan","items":{"type":"object","properties":{"step":{"type":"integer","minimum":1},"status":{"type":"string","enum":["pending","in_progress","completed"]}},"required":["step","status"]}}` +
	`}}`

func (p *PlanToolProvider) SessionTools() []SessionToolSpec {
	return []SessionToolSpec{{
		Name:  "update_plan",
		Title: "Update Task Plan",
		Description: "Maintain the live step checklist shown to the user for multi-step tasks. Use action `set` to create it, `append` to add steps, " +
			"`update` to mark steps pending / in_progress / completed by number, and `clear` to remove it. Keep exactly one step in_progress while working. " +
			"Skip it for trivial single-step answers.",
		InputSchema:  json.RawMessage(planToolSchema),
		ReadOnly:     true,
		ParallelSafe: false,
		ACPSeatKind:  "think",
		Execute:      p.execute,
	}}
}

type planToolArgs struct {
	Action  string           `json:"action"`
	Entries []planEntryInput `json:"entries"`
	Steps   []planEntryInput `json:"steps"`
	Updates []struct {
		Step   int    `json:"step"`
		Index  int    `json:"index"`
		Status string `json:"status"`
	} `json:"updates"`
}

type planEntryInput struct {
	Content  string `json:"content"`
	Title    string `json:"title"`
	Step     string `json:"step"`
	Status   string `json:"status"`
	Priority string `json:"priority"`
}

func (p *PlanToolProvider) execute(_ context.Context, sessionID string, args json.RawMessage, emit UpdateEmitter) (string, bool, error) {
	var req planToolArgs
	if err := json.Unmarshal(args, &req); err != nil {
		return "invalid update_plan arguments: " + err.Error(), true, nil
	}
	incoming := toPlanEntries(req.Entries)
	if len(incoming) == 0 {
		incoming = toPlanEntries(req.Steps)
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	if action == "" {
		switch {
		case len(req.Updates) > 0:
			action = "update"
		default:
			action = "set"
		}
	}

	p.mu.Lock()
	cur := append([]acp.PlanEntry(nil), p.plans[sessionID]...)
	switch action {
	case "set":
		if len(incoming) == 0 {
			p.mu.Unlock()
			return "update_plan set needs at least one entry (use action clear to remove the plan).", true, nil
		}
		cur = incoming
	case "append":
		if len(incoming) == 0 {
			p.mu.Unlock()
			return "update_plan append needs at least one entry.", true, nil
		}
		cur = append(cur, incoming...)
	case "update":
		if len(req.Updates) == 0 {
			p.mu.Unlock()
			return "update_plan update needs at least one item in updates.", true, nil
		}
		for _, u := range req.Updates {
			n := u.Step
			if n == 0 {
				n = u.Index
			}
			if n < 1 || n > len(cur) {
				p.mu.Unlock()
				return fmt.Sprintf("update_plan: step %d does not exist (the plan has %d steps).", n, len(cur)), true, nil
			}
			cur[n-1].Status = normalizePlanStatus(u.Status)
		}
	case "clear":
		cur = nil
	default:
		p.mu.Unlock()
		return fmt.Sprintf("update_plan: unknown action %q (use set, append, update or clear).", req.Action), true, nil
	}
	if len(cur) == 0 {
		delete(p.plans, sessionID)
	} else {
		p.plans[sessionID] = cur
	}
	p.mu.Unlock()

	if emit != nil {
		entries := cur
		if entries == nil {
			entries = []acp.PlanEntry{}
		}
		emit(map[string]any{"sessionUpdate": "plan", "entries": entries})
	}
	return renderPlan(cur), false, nil
}

func toPlanEntries(in []planEntryInput) []acp.PlanEntry {
	out := make([]acp.PlanEntry, 0, len(in))
	for _, e := range in {
		txt := firstText(e.Content, e.Title, e.Step)
		if txt == "" {
			continue
		}
		out = append(out, acp.PlanEntry{Content: txt, Status: normalizePlanStatus(e.Status), Priority: normalizePlanPriority(e.Priority)})
	}
	return out
}

// renderPlan is what the model reads back: the whole plan, numbered, so the next `update` can refer to steps.
func renderPlan(entries []acp.PlanEntry) string {
	if len(entries) == 0 {
		return "Plan cleared."
	}
	done := 0
	var b strings.Builder
	for i, e := range entries {
		mark := "[ ]"
		switch e.Status {
		case "completed":
			mark = "[x]"
			done++
		case "in_progress":
			mark = "[~]"
		}
		fmt.Fprintf(&b, "\n%d. %s %s", i+1, mark, e.Content)
	}
	return fmt.Sprintf("Plan (%d/%d done):", done, len(entries)) + b.String()
}

func firstText(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func normalizePlanStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "completed", "done", "complete":
		return "completed"
	case "in_progress", "in-progress", "active", "running":
		return "in_progress"
	default:
		return "pending"
	}
}

func normalizePlanPriority(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "high", "low":
		return strings.ToLower(strings.TrimSpace(p))
	default:
		return "medium"
	}
}
