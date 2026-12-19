package harness

import (
	"strings"

	"vantaloom.dev/sdk/go/acp"
)

// The goal row (L81): a call of the canonical tool acp.GoalToolName — a bridge's goal snapshot (Codex
// `thread/goal/updated`, Claude Code `active_goal`) or a native goal tool an adapter maps onto it (Claude Code
// ProposeGoal) — is a plan-kind row carrying a goal instead of plan steps, so the round's 「步骤 x/y」 and task card
// (which read planSteps) are not disturbed by it.

// AssimilatedGoal matches Workbench's `AgentConversationFlowEvent.goal` 1:1 (acp.GoalSnapshot's fields).
type AssimilatedGoal = acp.GoalSnapshot

// goalFromInput reads a goal snapshot from a call's input, whichever agent's keys it carries: objective | condition,
// token_budget | tokenBudget, tokens_used | tokensUsed, last_reason | lastReason, ask_user (a goal waiting for the
// user's approval). A goal without a status is active, or proposed when it asks the user first.
func goalFromInput(in map[string]any) *AssimilatedGoal {
	g := &AssimilatedGoal{
		Objective:       firstMapString(in, "objective", "condition", "goal"),
		Iterations:      firstMapInt(in, "iterations"),
		LastReason:      firstMapString(in, "lastReason", "last_reason", "reason"),
		TokenBudget:     int64(firstMapInt(in, "tokenBudget", "token_budget")),
		TokensUsed:      int64(firstMapInt(in, "tokensUsed", "tokens_used")),
		TimeUsedSeconds: int64(firstMapInt(in, "timeUsedSeconds", "time_used_seconds")),
	}
	switch status := firstMapString(in, "status"); {
	case status != "":
		g.Status = acp.NormalizeGoalStatus(status)
	case firstMapBool(in, "ask_user", "askUser"):
		g.Status = acp.GoalStatusProposed
	default:
		g.Status = acp.GoalStatusActive
	}
	return g
}

// assimilateGoal fills a goal row: the title is the objective, the detail the evaluator's last reason.
func assimilateGoal(ev *AssimilatedToolEvent, in map[string]any) {
	g := goalFromInput(in)
	ev.Goal = g
	ev.Title = truncateRunes(strings.TrimSpace(g.Objective), 120)
	ev.Detail = g.LastReason
	ev.CanonicalArgsJSON = marshalCanonicalArgs(map[string]any{"objective": g.Objective, "status": g.Status})
}
