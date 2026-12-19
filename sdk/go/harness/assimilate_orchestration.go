package harness

import (
	"regexp"
	"strings"
)

// Cross-session orchestration tools (core.orchestration) become the workbench's peer-orchestration row (flow kind
// "agent", builtin.flow-rows-agents): the same row in every agent. Sending a message is an ordinary tool row whose
// expanded part is the message rendered as Markdown; the payload carries what the row needs to say it. The same title
// names the call's approval card (fork / create / rename / archive are approved by the user, L55).

// AssimilatedOrchestration matches Workbench's `AgentConversationFlowOrchestration` (payload `orchestration`).
type AssimilatedOrchestration struct {
	// Action: "whoami" | "list" | "send" | "subscribe" | "events" | "fork" | "create" | "rename" | "archive" | "unarchive".
	Action string `json:"action"`
	// PeerConversationID is the other session (send / subscribe / events / rename / archive / unarchive; fork: its
	// source; create: the new session once the call returned). Empty for fork / rename = the caller itself.
	PeerConversationID string `json:"peerConversationId,omitempty"`
	// Message is the text sent (send, create), shown rendered when the row is opened.
	Message string `json:"message,omitempty"`
	Notify  bool   `json:"notify,omitempty"`
	// Delivery is the host's answer once the call returned: "next_step" | "woke" | "held".
	Delivery string `json:"delivery,omitempty"`
	// Title is the title given (create / rename / fork).
	Title string `json:"title,omitempty"`
}

func isOrchestrationTool(lower string) bool {
	switch lower {
	case "vantaloom_whoami", "vantaloom_session_list", "vantaloom_session_send", "vantaloom_session_events",
		"vantaloom_session_fork", "vantaloom_session_create", "vantaloom_session_rename", "vantaloom_session_archive":
		return true
	}
	return false
}

var (
	deliveryLine = regexp.MustCompile(`(?m)^delivery: (next_step|woke|held)\b`)
	createdLine  = regexp.MustCompile(`(?m)^created: (\S+) `)
)

func assimilateOrchestration(ev *AssimilatedToolEvent, canonicalTool string, input map[string]any, output string) {
	o := &AssimilatedOrchestration{PeerConversationID: strings.TrimSpace(firstMapString(input, "session_id", "sessionId"))}
	title := strings.Join(strings.Fields(firstMapString(input, "title")), " ")
	switch canonicalTool {
	case "vantaloom_whoami":
		o.Action, o.PeerConversationID = "whoami", ""
		ev.Title = "查看自己的会话 id"
	case "vantaloom_session_list":
		o.Action, o.PeerConversationID = "list", ""
		ev.Title = "列出会话"
		if q := firstMapString(input, "query"); q != "" {
			ev.Title += "：" + truncateRunes(q, 60)
		}
	case "vantaloom_session_events":
		o.Action = "events"
		ev.Title = "查看会话记录 " + o.PeerConversationID
	case "vantaloom_session_fork":
		o.Action, o.Title = "fork", title
		ev.Title = "Fork 这个会话"
		if o.PeerConversationID != "" {
			ev.Title = "Fork 会话 " + o.PeerConversationID
		}
	case "vantaloom_session_create":
		o.Action, o.Title, o.PeerConversationID = "create", title, ""
		o.Message = strings.TrimSpace(firstMapString(input, "message"))
		if b, ok := input["notify_on_response"].(bool); ok {
			o.Notify = b
		}
		if m := createdLine.FindStringSubmatch(output); m != nil {
			o.PeerConversationID = m[1]
		}
		if m := deliveryLine.FindStringSubmatch(output); m != nil {
			o.Delivery = m[1]
		}
		ev.Title = "新建会话"
		if title != "" {
			ev.Title += "「" + truncateRunes(title, 60) + "」"
		}
	case "vantaloom_session_rename":
		o.Action, o.Title = "rename", title
		who := "这个会话"
		if o.PeerConversationID != "" {
			who = "会话 " + o.PeerConversationID + " "
		}
		ev.Title = "给" + who + "改名为「" + truncateRunes(title, 60) + "」"
	case "vantaloom_session_archive":
		o.Action, ev.Title = "archive", "归档会话 "+o.PeerConversationID
		if b, ok := input["archived"].(bool); ok && !b {
			o.Action, ev.Title = "unarchive", "取消归档会话 "+o.PeerConversationID
		}
	default: // vantaloom_session_send
		o.Message = strings.TrimSpace(firstMapString(input, "message"))
		if b, ok := input["notify_on_response"].(bool); ok {
			o.Notify = b
		}
		if o.Message == "" {
			o.Action = "subscribe"
			ev.Title = "等待回音 " + o.PeerConversationID
		} else {
			o.Action = "send"
			ev.Title = "发消息给 " + o.PeerConversationID
		}
		if m := deliveryLine.FindStringSubmatch(output); m != nil {
			o.Delivery = m[1]
		}
	}
	ev.Orchestration = o
	ev.CanonicalArgsJSON = marshalCanonicalArgs(input)
}
