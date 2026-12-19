// Package contextguardian is the host/plugin contract for context-window policy plugins.
//
// acp-host owns the session facts (measured usage, active turn, compaction timestamp); the plugin owns policy
// (when to remind, when to compact, how to re-arm after a compaction). Keeping the contract here lets independent
// market plugins implement the seam without importing acp-host.
package contextguardian

const (
	// Capability is provided by a context policy plugin. acp-host calls EvaluatePath on its owning plugin.
	Capability = "agent.context-guardian"
	// EvaluatePath receives UsageFact JSON and returns Decision JSON.
	EvaluatePath = "/internal/context-guardian/evaluate"
	// RereadPath receives RereadRequest JSON and returns RereadResponse JSON.
	RereadPath = "/internal/context-guardian/reread"
)

// UsageFact is a measured fact snapshot. UsedTokens and WindowTokens are never estimates: zero means unknown.
type UsageFact struct {
	ConversationID       string `json:"conversationId"`
	RuntimeID            string `json:"runtimeId"`
	BaseRuntimeID        string `json:"baseRuntimeId,omitempty"`
	UsedTokens           uint64 `json:"usedTokens"`
	WindowTokens         uint64 `json:"windowTokens"`
	TurnActive           bool   `json:"turnActive"`
	Compacting           bool   `json:"compacting"`
	LastCompactionUnixMs int64  `json:"lastCompactionUnixMs,omitempty"`
	Phase                string `json:"phase"` // usage | compaction_done
	MeasuredAtUnixMs     int64  `json:"measuredAtUnixMs"`
}

// Decision is what the policy wants surfaced on a later turn. Compaction itself is triggered by the plugin through
// AcpHostService/CompactSession so the host remains policy-free.
type Decision struct {
	ReminderText string `json:"reminderText,omitempty"`
}

// FileLead is one file touched before compaction.
type FileLead struct {
	Path      string `json:"path"`
	LastOp    string `json:"lastOp"` // read | edit
	LastIndex int    `json:"lastIndex"`
	Reads     int    `json:"reads,omitempty"`
	Edits     int    `json:"edits,omitempty"`
}

// RereadRequest asks the plugin which files must be read back after VM compaction.
type RereadRequest struct {
	ConversationID string     `json:"conversationId,omitempty"`
	SessionID      string     `json:"sessionId,omitempty"`
	RuntimeID      string     `json:"runtimeId,omitempty"`
	Transcript     string     `json:"transcript"`
	Files          []FileLead `json:"files"`
}

// RereadResponse is the JEV-selected reread list. Paths are in priority order.
type RereadResponse struct {
	Paths []string `json:"paths"`
}
