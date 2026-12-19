// Package sessiontools holds Vantaloom's ACP session tools — the tools whose effect is a protocol step rather than a
// workspace side effect: `update_plan` (a plan update), `ask_user` (a form elicitation), and the sub-agent tools
// (`_vantaloom/subagent/*` requests to the host). The Vantaloom agent runs them in its own loop; adapters of agents
// without such tools of their own (pi) offer the very same tools through their agent and run them here, so every
// agent that has them behaves the same.
package sessiontools

import (
	"context"
	"encoding/json"
)

// UpdateEmitter sends a typed ACP `session/update` payload to the connected ACP client.
type UpdateEmitter func(update map[string]any)

// SessionToolSpec describes one session tool: its schema for the model and how it runs.
type SessionToolSpec struct {
	Name         string
	Title        string
	Description  string
	InputSchema  json.RawMessage
	ReadOnly     bool
	ParallelSafe bool
	ACPSeatKind  string // e.g. "think", "other"
	// EndsTurn: a successful call ends the turn once this step's tool results are recorded (finish_subagent).
	EndsTurn bool
	Execute  func(ctx context.Context, sessionID string, args json.RawMessage, emit UpdateEmitter) (output string, isError bool, err error)
}

type toolCallIDKey struct{}

// WithToolCallID carries the id of the tool call being executed to a session tool (tools that tie their effect to
// the caller's tool-call row, like spawn_subagent).
func WithToolCallID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, toolCallIDKey{}, id)
}

// ToolCallID is the id of the tool call a session tool is executing ("" outside one).
func ToolCallID(ctx context.Context) string {
	id, _ := ctx.Value(toolCallIDKey{}).(string)
	return id
}
