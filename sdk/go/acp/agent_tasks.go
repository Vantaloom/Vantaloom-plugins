package acp

// The agent's own background tasks (Client -> Agent, Vantaloom extension; G7): commands an external agent runs in the
// background with its own tools — Claude Code's Bash run_in_background / Monitor, Codex's background terminals — which
// Vantaloom's process supervisor never sees. The host lists them for the workbench's background-commands panel and
// stops one on the user's request. An agent that does not know the methods (MethodNotFound) has none to show.
//
// Output (H8): an agent whose tasks write output the adapter can read (Claude Code's task output files, Codex's
// streamed terminal output, Antigravity's task logs) marks them hasOutput and answers `_vantaloom/tasks/output` with
// the end of it.
const (
	MethodVantaloomTasksList   = "_vantaloom/tasks/list"
	MethodVantaloomTasksStop   = "_vantaloom/tasks/stop"
	MethodVantaloomTasksOutput = "_vantaloom/tasks/output"
)

// AgentTaskInfo is one background task of the agent.
type AgentTaskInfo struct {
	// ID is the agent's own id for the task (what stop takes).
	ID string `json:"id"`
	// Command is the command line or, when the agent has none, its description of the task.
	Command string `json:"command"`
	// Purpose is the agent's short description of a command (empty when Command is the description).
	Purpose string `json:"purpose,omitempty"`
	// Kind is the agent's type for it ("local_bash", "monitor", "terminal"…).
	Kind    string `json:"kind,omitempty"`
	Running bool   `json:"running"`
	// Status is how it ended ("completed" | "failed" | "stopped"); empty while running.
	Status          string `json:"status,omitempty"`
	StartedAtUnixMs int64  `json:"startedAtUnixMs,omitempty"`
	EndedAtUnixMs   int64  `json:"endedAtUnixMs,omitempty"`
	// HasOutput: the adapter can read this task's output (_vantaloom/tasks/output).
	HasOutput bool `json:"hasOutput,omitempty"`
}

type AgentTasksListParams struct {
	SessionID string `json:"sessionId"`
}

type AgentTasksListResult struct {
	Tasks []AgentTaskInfo `json:"tasks"`
}

type AgentTasksStopParams struct {
	SessionID string `json:"sessionId"`
	TaskID    string `json:"taskId"`
}

type AgentTasksStopResult struct {
	Stopped bool `json:"stopped"`
}

type AgentTaskOutputParams struct {
	SessionID string `json:"sessionId"`
	TaskID    string `json:"taskId"`
	// TailBytes: how much of the end to return (0 = the adapter's default).
	TailBytes int `json:"tailBytes,omitempty"`
}

type AgentTaskOutputResult struct {
	// Text is the end of the output (UTF-8; a cut-off first line is dropped).
	Text string `json:"text"`
	// Truncated: there is more before Text.
	Truncated bool `json:"truncated,omitempty"`
}

// AgentTaskOutputDefaultTail is how much of a task's output an adapter returns when the host asks for no size.
const AgentTaskOutputDefaultTail = 64 << 10
