package harness

import (
	"encoding/json"

	"vantaloom.dev/sdk/go/acp"
)

// AssimilatedFile matches Vantaloom Workbench's `AgentConversationFlowFile` JSON contract 1:1
// so external agents' native tools render identically to Vantaloom's built-in file/diff link rows.
type AssimilatedFile struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`
	Path      string `json:"path,omitempty"`
	Lines     string `json:"lines,omitempty"`
	Diff      string `json:"diff,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Additions *int   `json:"additions,omitempty"`
	Deletions *int   `json:"deletions,omitempty"`
	// MutationID is the file history entry of a real recorded change (versions / compare); empty for diffs rebuilt
	// from a tool's arguments.
	MutationID string `json:"mutationId,omitempty"`
}

// AssimilatedShellMeta matches Workbench's `AgentConversationFlowShellMeta` contract 1:1.
type AssimilatedShellMeta struct {
	Command       string `json:"command,omitempty"`
	Cwd           string `json:"cwd,omitempty"`
	Status        string `json:"status,omitempty"`
	ExitCode      *int   `json:"exitCode,omitempty"`
	DurationMs    uint64 `json:"durationMs,omitempty"`
	StartedAtMs   int64  `json:"startedAtMs,omitempty"`
	Purpose       string `json:"purpose,omitempty"`
	ShellID       string `json:"shellId,omitempty"`
	Background    bool   `json:"background,omitempty"`
	ProcessAction string `json:"processAction,omitempty"`
	Input         string `json:"input,omitempty"`
	StopReason    string `json:"stopReason,omitempty"`
}

// AssimilatedPlanStep matches Workbench's `AgentConversationFlowPlanStep` (`{ text, status }`) 1:1.
type AssimilatedPlanStep struct {
	Text   string `json:"text"`
	Status string `json:"status"` // "pending" | "in_progress" | "completed"
}

// AssimilatedPlanQuestion matches Workbench's `AgentConversationFlowPlanQuestion` (`{ id, text, options }`) 1:1.
type AssimilatedPlanQuestion struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Options []string `json:"options,omitempty"`
}

// AssimilatedSubagent matches Workbench's `AgentConversationFlowSubagent` contract for inline ACP subagents.
type AssimilatedSubagent struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Action: what this call does to sub-agents when the tool alone does not say (one tool, several actions; L81):
	// "stop" | "list" | "orchestrate". Empty = the workbench tells it by the tool name.
	Action       string `json:"action,omitempty"`
	SubagentType string `json:"subagentType,omitempty"`
	Name         string `json:"name,omitempty"`
	Model        string `json:"model,omitempty"`
	Detail       string `json:"detail,omitempty"`
	Status       string `json:"status,omitempty"`
	Result       string `json:"result,omitempty"`
	IsRunning    bool   `json:"isRunning,omitempty"`
	Background   bool   `json:"background,omitempty"`
	Inline       bool   `json:"inline,omitempty"`
	RuntimeMs    uint64 `json:"runtimeMs,omitempty"`
}

// AssimilatedToolEvent holds the unified Vantaloom event presentation & canonical storage
// representation of any ACP / native / MCP tool call.
type AssimilatedToolEvent struct {
	FlowKind          string
	ActionLabel       string
	ACPKind           string
	CanonicalTool     string
	OriginTool        string
	Title             string
	Detail            string
	CanonicalArgsJSON string
	Files             []AssimilatedFile
	PrimaryDiff       string
	TotalAdditions    *int
	TotalDeletions    *int
	ShellMeta         *AssimilatedShellMeta
	PlanEntries       []acp.PlanEntry
	PlanSteps         []AssimilatedPlanStep
	Questions         []AssimilatedPlanQuestion
	Subagents         []AssimilatedSubagent
	Orchestration     *AssimilatedOrchestration
	// Goal: a goal row's snapshot (canonical tool acp.GoalToolName, assimilate_goal.go).
	Goal *AssimilatedGoal
}

// HandoffRound is a proto-free representation of a prior conversation round for safe cross-mode/cross-agent handoff.
type HandoffRound struct {
	SourceRuntime string
	SourceTrack   string
	Items         []HandoffItem
}

// HandoffItem represents one item inside a `HandoffRound`.
type HandoffItem struct {
	Kind       string // "user" | "thought" | "tool" | "assistant"
	Text       string
	ToolName   string
	ArgsJSON   string
	OutputText string
	IsError    bool
}

// BuildPayloadJSON serializes `AssimilatedToolEvent` into `ConversationEventItem.PayloadJson` so
// `apps/workbench/plugins/conversation-data` (`mapProtoEvent`) hydrates `files`,
// `diff`, `additions`, `deletions`, `shellMeta`, and `toolDiagnostics` / `toolMeta` seamlessly.
func (a AssimilatedToolEvent) BuildPayloadJSON(callID, runtimeID, trackMode, rawInput string) string {
	payload := map[string]any{
		"toolMeta": map[string]any{
			"callId":         callID,
			"toolName":       a.CanonicalTool,
			"originToolName": a.OriginTool,
			"acpKind":        a.ACPKind,
			"runtimeId":      runtimeID,
			"trackMode":      trackMode,
			"canonicalArgs":  a.CanonicalArgsJSON,
		},
		"toolDiagnostics": map[string]any{
			"toolName":   a.OriginTool,
			"toolCallId": callID,
			"rawInput":   firstNonEmptyStr(rawInput, a.CanonicalArgsJSON),
		},
	}
	if len(a.Files) > 0 {
		payload["files"] = a.Files
	}
	if a.PrimaryDiff != "" {
		payload["diff"] = a.PrimaryDiff
	}
	if a.TotalAdditions != nil {
		payload["additions"] = *a.TotalAdditions
	}
	if a.TotalDeletions != nil {
		payload["deletions"] = *a.TotalDeletions
	}
	if a.ShellMeta != nil {
		payload["shellMeta"] = a.ShellMeta
	}
	if len(a.PlanEntries) > 0 {
		payload["planEntries"] = a.PlanEntries
	}
	if len(a.PlanSteps) > 0 {
		payload["planSteps"] = a.PlanSteps
	}
	if len(a.Questions) > 0 {
		payload["questions"] = a.Questions
	}
	if len(a.Subagents) > 0 {
		payload["subagents"] = a.Subagents
	}
	if a.Goal != nil {
		payload["goal"] = a.Goal
	}
	if o := a.Orchestration; o != nil {
		payload["orchestration"] = o
		if o.PeerConversationID != "" {
			payload["peerConversationId"] = o.PeerConversationID
		}
	}
	b, _ := json.Marshal(payload)
	return string(b)
}
