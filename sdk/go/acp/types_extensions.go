package acp

import "encoding/json"

// PermissionOption represents one selectable button in `session/request_permission`.
type PermissionOption struct {
	OptionID string `json:"optionId"`
	Name     string `json:"name,omitempty"`
	Label    string `json:"label,omitempty"`
	Kind     string `json:"kind"` // "allow_once" | "allow_always" | "reject_once" | "reject_always"
}

type PermissionToolCall struct {
	ToolCallID string             `json:"toolCallId"`
	Title      string             `json:"title,omitempty"`
	Kind       string             `json:"kind,omitempty"`
	Status     string             `json:"status,omitempty"`
	RawInput   json.RawMessage    `json:"rawInput,omitempty"`
	Content    []ToolCallContent  `json:"content,omitempty"`
	Locations  []ToolCallLocation `json:"locations,omitempty"`
	// Meta: like a tool_call update's; `toolName` names the agent's tool (the host recognises the call by it, L75).
	Meta map[string]any `json:"_meta,omitempty"`
}

type RequestPermissionParams struct {
	SessionID string             `json:"sessionId"`
	ToolCall  PermissionToolCall `json:"toolCall"`
	Options   []PermissionOption `json:"options"`
}

type PermissionOutcome struct {
	Outcome  string `json:"outcome"`            // "selected" | "cancelled"
	OptionID string `json:"optionId,omitempty"` // required when outcome == "selected"
}

type RequestPermissionResult struct {
	Outcome PermissionOutcome `json:"outcome"`
	// Meta carries Vantaloom extensions of the answer (MetaPermissionRejectReason).
	Meta map[string]any `json:"_meta,omitempty"`
}

// ApprovalDecisionOutcome carries a host/UI approval resolution back to a waiting permission handler.
type ApprovalDecisionOutcome struct {
	Approved    bool
	AllowAlways bool
	Cancelled   bool
}

// ElicitationCreateParams handles ACP `elicitation/create` (`form` or `url` mode).
type ElicitationCreateParams struct {
	SessionID       string          `json:"sessionId,omitempty"`
	ElicitationID   string          `json:"elicitationId,omitempty"`
	Mode            string          `json:"mode,omitempty"` // "form" | "url"
	Message         string          `json:"message"`
	URL             string          `json:"url,omitempty"`
	RequestedSchema json.RawMessage `json:"requestedSchema,omitempty"`
	Meta            map[string]any  `json:"_meta,omitempty"`
}

type ElicitationCreateResult struct {
	Action  string          `json:"action"` // "accept" | "decline" | "cancel"
	Content json.RawMessage `json:"content,omitempty"`
}

// InboxTakeParams / InboxTakeResult: see MethodVantaloomInboxTake. Moment is "step" (after a step's tool
// results) or "end" (the turn would end now; anything returned keeps it going).
type InboxTakeParams struct {
	SessionID string `json:"sessionId"`
	Moment    string `json:"moment"`
}

type InboxTakeResult struct {
	Text   string `json:"text,omitempty"`
	Count  int    `json:"count,omitempty"`
	TakeID string `json:"takeId,omitempty"`
}

// InboxReturnParams: see MethodVantaloomInboxReturn. Reason is why the delivery failed (logged by the host).
type InboxReturnParams struct {
	SessionID string `json:"sessionId"`
	TakeID    string `json:"takeId"`
	Reason    string `json:"reason,omitempty"`
}

// ClientMetaInbox is the `_meta` key a client sets to true when it answers MethodVantaloomInboxTake.
const ClientMetaInbox = "vantaloom/inbox"

// ClientMetaSubagents is the `_meta` key a client sets to true when it answers MethodVantaloomSubagentRun.
const ClientMetaSubagents = "vantaloom/subagents"

// ClientSupportsSubagents reports whether the client runs sub-agents for the agent (MethodVantaloomSubagentRun).
func ClientSupportsSubagents(c *ClientCapabilities) bool {
	if c == nil || c.Meta == nil {
		return false
	}
	v, _ := c.Meta[ClientMetaSubagents].(bool)
	return v
}

// ClientSupportsInbox reports whether the client advertised the Vantaloom inbox extension.
func ClientSupportsInbox(c *ClientCapabilities) bool {
	if c == nil || c.Meta == nil {
		return false
	}
	v, _ := c.Meta[ClientMetaInbox].(bool)
	return v
}

// ClientSupportsFormElicitation reports whether the client answers `elicitation/create` in form mode.
func ClientSupportsFormElicitation(c *ClientCapabilities) bool {
	if c == nil || c.Elicitation == nil {
		return false
	}
	_, ok := c.Elicitation["form"]
	return ok
}

// SubagentRunParams / SubagentRunResult: see MethodVantaloomSubagentRun.
type SubagentRunParams struct {
	SessionID   string   `json:"sessionId"`
	ToolCallID  string   `json:"toolCallId"`
	Description string   `json:"description"`
	Prompt      string   `json:"prompt"`
	Background  bool     `json:"background,omitempty"`
	Model       string   `json:"model,omitempty"`
	Effort      string   `json:"effort,omitempty"`
	Machine     string   `json:"machine,omitempty"`
	Folders     []string `json:"folders,omitempty"`
}

type SubagentRunResult struct {
	ConversationID string `json:"conversationId"`
	Name           string `json:"name,omitempty"`
	Machine        string `json:"machine,omitempty"`
	Status         string `json:"status"`
	Report         string `json:"report,omitempty"`
	Note           string `json:"note,omitempty"`
}

// ── ACP v1 Client Filesystem & Terminal RPC Contracts ─────────────────────────

type FsReadTextFileParams struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
	Line      *int   `json:"line,omitempty"`  // 1-based starting line (>= 1)
	Limit     *int   `json:"limit,omitempty"` // max lines to return
}

type FsReadTextFileResult struct {
	Content string `json:"content"`
}

type FsWriteTextFileParams struct {
	SessionID string `json:"sessionId"`
	Path      string `json:"path"`
	Content   string `json:"content"`
}

type FsWriteTextFileResult struct{}

type TerminalCreateParams struct {
	SessionID       string     `json:"sessionId"`
	Command         string     `json:"command"`
	Args            []string   `json:"args,omitempty"`
	Cwd             string     `json:"cwd,omitempty"`
	Env             []EnvVarKV `json:"env,omitempty"`
	OutputByteLimit *int       `json:"outputByteLimit,omitempty"`
}

type TerminalCreateResult struct {
	TerminalID string `json:"terminalId"`
}

type TerminalIDParams struct {
	SessionID  string `json:"sessionId"`
	TerminalID string `json:"terminalId"`
}

type TerminalExitStatus struct {
	ExitCode *int   `json:"exitCode,omitempty"`
	Signal   string `json:"signal,omitempty"`
}

type TerminalOutputResult struct {
	Output     string              `json:"output"`
	Truncated  bool                `json:"truncated"`
	ExitStatus *TerminalExitStatus `json:"exitStatus,omitempty"`
}

// MethodVantaloomSessionInspect is a Vantaloom extension the client calls on the agent to show what a session runs
// with: its system prompt (the parts the agent can show) and its tools.
const MethodVantaloomSessionInspect = "_vantaloom/session/inspect"

// SessionInspectParams asks about one session.
type SessionInspectParams struct {
	SessionID string `json:"sessionId"`
}

// SessionInspectResult is the session's system prompt (in parts) and tool list, and — when the agent can tell — the
// skills and the instruction / memory files it loaded.
type SessionInspectResult struct {
	Prompt     []InspectPromptPart `json:"prompt"`
	Tools      []InspectTool       `json:"tools"`
	Skills     *InspectContextList `json:"skills,omitempty"`
	Memory     *InspectContextList `json:"memory,omitempty"`
	McpServers []InspectMcpServer  `json:"mcpServers,omitempty"`
}

// InspectMcpServer is one MCP server's live connection status as reported by an agent bridge.
type InspectMcpServer struct {
	Name      string `json:"name"`
	Status    string `json:"status"` // "connected" | "pending" | "failed" | "disabled" | "needs-auth"
	ToolCount int    `json:"toolCount,omitempty"`
	Detail    string `json:"detail,omitempty"`
	Error     string `json:"error,omitempty"`
}

// InspectContextList is what the agent reports for one kind of context source.
type InspectContextList struct {
	Items []InspectContextItem `json:"items"`
}

// InspectContextItem is one skill or instruction / memory file the session loaded.
type InspectContextItem struct {
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Path        string `json:"path,omitempty"`
	Scope       string `json:"scope,omitempty"`
	Description string `json:"description,omitempty"`
	Tokens      uint64 `json:"tokens,omitempty"`
	Status      string `json:"status,omitempty"`
}

// InspectPromptPart is one part of the system prompt.
type InspectPromptPart struct {
	Label   string `json:"label"`
	Text    string `json:"text,omitempty"`
	Visible bool   `json:"visible"`
}

// InspectTool is one tool the model is offered.
type InspectTool struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Source      string `json:"source"`
}
