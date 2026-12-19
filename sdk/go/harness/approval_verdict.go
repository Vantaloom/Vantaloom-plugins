package harness

import (
	"fmt"
	"strings"
)

// ApprovalVerdict is the user's answer at an approval gate.
type ApprovalVerdict struct {
	Approved bool
	// Note is what the user typed alongside the decision (may be empty). On reject it is the reason;
	// on approve it rides along with the call's result as a system reminder.
	Note string
	// ResultText, when set on a rejection, is the tool result verbatim (a gate that is not the user — the agent's own
	// danger reflection, an approval model, a hard refuse — words its own result; L75).
	ResultText string
}

// RejectedByUserText is the tool result the model sees when the user rejects a call.
func RejectedByUserText(toolName, note string) string {
	msg := fmt.Sprintf("The user rejected this %s call.", toolName)
	if n := strings.TrimSpace(note); n != "" {
		msg += " The user's reason:\n" + n
	}
	return msg
}

// AppendApprovalNote attaches the note the user gave when approving a call to that call's result, so the
// model reads it right next to the outcome it refers to (and the cached prefix stays untouched).
func AppendApprovalNote(result, note string) string {
	n := strings.TrimSpace(note)
	if n == "" {
		return result
	}
	reminder := "<system-reminder>\nThe user approved this call and added a note:\n" + n + "\n</system-reminder>"
	if strings.TrimSpace(result) == "" {
		return reminder
	}
	return strings.TrimRight(result, "\n") + "\n\n" + reminder
}
