package acp

import "strings"

// Agent goals (L81). An agent's goal — Codex Goals (`thread/goal/updated`), Claude Code's `/goal` (`active_goal`) —
// reaches the host as a call of the canonical tool GoalToolName whose input is a GoalSnapshot. The host draws it as a
// plan-kind row with a goal (the 「任务」 ring in goal colours). A bridge gives one goal one tool call id per turn: the
// first snapshot is a `tool_call`, later ones in the same turn `tool_call_update`s of that id, so the row updates in place.
// The call is always reported completed: it is a snapshot, not work in progress (an open call would be closed as
// failed when the turn ends).

// GoalToolName is the canonical tool a goal snapshot is reported under (`_meta.toolName`).
const GoalToolName = "vantaloom_goal"

// Goal statuses (normalized; NormalizeGoalStatus maps the agents' own words onto these).
const (
	GoalStatusProposed      = "proposed"
	GoalStatusActive        = "active"
	GoalStatusPaused        = "paused"
	GoalStatusBlocked       = "blocked"
	GoalStatusBudgetLimited = "budget_limited"
	GoalStatusUsageLimited  = "usage_limited"
	GoalStatusComplete      = "complete"
	GoalStatusCleared       = "cleared"
)

// GoalSnapshot is a goal as an agent reports it, in the fields Codex's ThreadGoal and claude-agent-acp's GoalSnapshot
// share. Zero numbers are "not reported".
type GoalSnapshot struct {
	Objective       string `json:"objective"`
	Status          string `json:"status"`
	Iterations      int    `json:"iterations,omitempty"`
	LastReason      string `json:"lastReason,omitempty"`
	TokenBudget     int64  `json:"tokenBudget,omitempty"`
	TokensUsed      int64  `json:"tokensUsed,omitempty"`
	TimeUsedSeconds int64  `json:"timeUsedSeconds,omitempty"`
}

// NormalizeGoalStatus maps an agent's goal status onto the GoalStatus* words: Codex's six (active, paused, blocked,
// usageLimited, budgetLimited, complete), claude-agent-acp's five (active, paused, blocked, limited, complete), and
// proposed / cleared. An unknown word comes back lower-cased as it is (shown as it is, never guessed).
func NormalizeGoalStatus(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	key := strings.NewReplacer("_", "", "-", "", " ", "").Replace(s)
	switch key {
	case "proposed", "pendingapproval":
		return GoalStatusProposed
	case "active", "inprogress", "running":
		return GoalStatusActive
	case "paused":
		return GoalStatusPaused
	case "blocked":
		return GoalStatusBlocked
	case "budgetlimited":
		return GoalStatusBudgetLimited
	case "usagelimited", "limited":
		return GoalStatusUsageLimited
	case "complete", "completed", "achieved", "done":
		return GoalStatusComplete
	case "cleared":
		return GoalStatusCleared
	}
	return s
}

// GoalSnapshotUpdate is the `session/update` payload reporting a goal snapshot as a call of GoalToolName: first = the
// first snapshot of this tool call id (a `tool_call`), otherwise a `tool_call_update` of it.
func GoalSnapshotUpdate(toolCallID string, g GoalSnapshot, first bool) map[string]any {
	kind := "tool_call_update"
	if first {
		kind = "tool_call"
	}
	g.Status = NormalizeGoalStatus(g.Status)
	return map[string]any{
		"sessionUpdate": kind,
		"toolCallId":    toolCallID,
		"title":         g.Objective,
		"kind":          "think",
		"status":        "completed",
		"rawInput":      g,
		"_meta":         map[string]any{"toolName": GoalToolName},
	}
}
