package sessiontools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"vantaloom.dev/sdk/go/acp"
)

// SubagentToolProvider contributes the sub-agent tools (docs/research/v3-roadmap-2026-12/E1-subagents-v2-should.md).
// The host runs the sub-agents (child conversations, `_vantaloom/subagent/*`, `_vantaloom/agent/message`); this
// provider only offers the tools that fit the session:
//
//   - a top-level session (the host runs sub-agents for it): spawn_subagent, send_message (to a sub-agent),
//     stop_subagent;
//   - a sub-agent: finish_subagent, send_message (to its caller);
//   - both, whenever the host runs an inbox: expect_wait.
type SubagentToolProvider struct {
	call      func(ctx context.Context, method string, params any, out any) error
	isCaller  func() bool // the host runs sub-agents for this session
	isSubgent func() bool // this session is a sub-agent
	hasInbox  func() bool // the host delivers notices (waking the agent)
}

func NewSubagentToolProvider(
	call func(ctx context.Context, method string, params any, out any) error,
	isCaller, isSubagent, hasInbox func() bool,
) *SubagentToolProvider {
	return &SubagentToolProvider{call: call, isCaller: isCaller, isSubgent: isSubagent, hasInbox: hasInbox}
}

func (*SubagentToolProvider) ID() string { return "vantaloom.builtin.subagents" }

const (
	spawnSubagentSchema = `{"type":"object","properties":{` +
		`"description":{"type":"string","description":"A short (3-8 words) name for the task, in the user's language; shown to the user and used to address the sub-agent"},` +
		`"prompt":{"type":"string","description":"The complete task. The sub-agent starts with none of your context: include the goal, the relevant paths and facts, constraints, and exactly what to report back"},` +
		`"background":{"type":"boolean","description":"true: return at once and be notified when it ends (for genuinely independent work). Default false: wait for its final report"},` +
		`"model":{"type":"string","description":"Optional. A model from the <vantaloom_subagent_models> notice, written exactly as listed there. Omit (or \"inherit\") to run it on your own current model"},` +
		`"effort":{"type":"string","description":"Optional. One of that model's effort levels as the notice lists them; simple mechanical work runs faster and cheaper on a low level. Omit for the default (your own effort when it inherits your model)"},` +
		`"machine":{"type":"string","description":"Optional target machine id or display name from <vantaloom_machines> to run the sub-agent on that authorized remote machine. Omit to run on this machine"},` +
		`"folders":{"type":"array","items":{"type":"string"},"description":"Optional absolute folder paths on the target machine for the sub-agent to work in. Omit to inherit your folders on that machine"}` +
		`},"required":["description","prompt"]}`
	messageToSubagentSchema = `{"type":"object","properties":{` +
		`"to":{"type":"string","description":"The sub-agent's name (the description you dispatched it with)"},` +
		`"message":{"type":"string"}},"required":["to","message"]}`
	messageToCallerSchema = `{"type":"object","properties":{` +
		`"to":{"type":"string","enum":["parent"],"description":"Always \"parent\": the agent that dispatched you"},` +
		`"message":{"type":"string"}},"required":["to","message"]}`
	stopSubagentSchema = `{"type":"object","properties":{` +
		`"name":{"type":"string","description":"The sub-agent's name"}},"required":["name"]}`
	finishSubagentSchema = `{"type":"object","properties":{` +
		`"result":{"type":"string","description":"Your final message to the agent that dispatched you: the complete answer (findings, what you changed and where, anything left open)"}},"required":["result"]}`
	expectWaitSchema = `{"type":"object","properties":{` +
		`"reason":{"type":"string","description":"What you are waiting for (e.g. the test suite in shell sh-3, sub-agent 'review auth')"},` +
		`"minutes":{"type":"integer","minimum":1,"description":"About how long it normally takes"}},"required":["reason","minutes"]}`
)

func enabled(f func() bool) bool { return f != nil && f() }

func (p *SubagentToolProvider) SessionTools() []SessionToolSpec {
	var tools []SessionToolSpec
	if enabled(p.isCaller) {
		tools = append(tools,
			SessionToolSpec{
				Name:  "spawn_subagent",
				Title: "Dispatch a Sub-agent",
				Description: "Dispatch a sub-agent for a self-contained task. By default you wait until it ends — it calls finish_subagent, " +
					"or ends with nothing left to wait for — and get its final report; while it waits for its own background work you keep " +
					"waiting. With background=true the call returns at once and its report reaches you as a message when it ends: use that " +
					"for genuinely independent work, then carry on, or end your turn if there is nothing else to do — never poll for it. " +
					"The sub-agent works in the same folders with the same tools but starts with an empty context, so the prompt must carry " +
					"everything it needs. Message it with send_message (to its name), stop it with stop_subagent. Several calls in one step " +
					"run in parallel. Sub-agents cannot dispatch sub-agents.",
				InputSchema:  json.RawMessage(spawnSubagentSchema),
				ParallelSafe: true,
				ACPSeatKind:  "think",
				Execute:      p.spawn,
			},
			SessionToolSpec{
				Name:  "send_message",
				Title: "Message a Sub-agent",
				Description: "Send a message to one of your sub-agents. A running one reads it at its next step; one that is waiting or " +
					"has ended is woken to act on it (an ended one resumes with its full context) — wake an ended sub-agent only when you " +
					"actually need more from it. Its replies reach you as messages.",
				InputSchema:  json.RawMessage(messageToSubagentSchema),
				ParallelSafe: true,
				ACPSeatKind:  "other",
				Execute:      p.message,
			},
			SessionToolSpec{
				Name:         "stop_subagent",
				Title:        "Stop a Sub-agent",
				Description:  "Stop one of your sub-agents. It ends as stopped and you get no report from it.",
				InputSchema:  json.RawMessage(stopSubagentSchema),
				ParallelSafe: true,
				ACPSeatKind:  "other",
				Execute:      p.stop,
			},
		)
	}
	if enabled(p.isSubgent) {
		tools = append(tools,
			SessionToolSpec{
				Name:  "finish_subagent",
				Title: "Finish and Report",
				Description: "End your work as a sub-agent. result is the final message the agent that dispatched you receives — your " +
					"best, complete answer. Call it once the task is done, then end your turn. If you are still waiting for background " +
					"work (a command you started), do not finish: end your turn and you will be woken when it completes. A turn that ends " +
					"with nothing left to wait for and without this call is taken as finished, with your last reply as the result.",
				InputSchema: json.RawMessage(finishSubagentSchema),
				ACPSeatKind: "other",
				EndsTurn:    true,
				Execute:     p.finish,
			},
			SessionToolSpec{
				Name:  "send_message",
				Title: "Message Your Caller",
				Description: "Send a message to the agent that dispatched you: progress worth knowing now, a question you cannot answer " +
					"yourself, a partial result. It reads it at its next step, or is woken if idle; its answer reaches you as a message. " +
					"Your final result goes through finish_subagent, not here.",
				InputSchema:  json.RawMessage(messageToCallerSchema),
				ParallelSafe: true,
				ACPSeatKind:  "other",
				Execute:      p.message,
			},
		)
	}
	if enabled(p.hasInbox) && (enabled(p.isCaller) || enabled(p.isSubgent)) {
		tools = append(tools, SessionToolSpec{
			Name:  "expect_wait",
			Title: "Expect a Wait",
			Description: "Declare that you are deliberately waiting — for a background command, a sub-agent, a scheduled check — and " +
				"for about how many minutes; then end your turn. You are woken when what you wait for reports. Without this, an agent " +
				"that has waited 10 minutes with nothing happening is nudged to check on what it is waiting for.",
			InputSchema:  json.RawMessage(expectWaitSchema),
			ReadOnly:     true,
			ParallelSafe: true,
			ACPSeatKind:  "other",
			Execute:      p.expectWait,
		})
	}
	return tools
}

func (p *SubagentToolProvider) spawn(ctx context.Context, sessionID string, raw json.RawMessage, _ UpdateEmitter) (string, bool, error) {
	var args struct {
		Description string   `json:"description"`
		Prompt      string   `json:"prompt"`
		Background  bool     `json:"background"`
		Model       string   `json:"model"`
		Effort      string   `json:"effort"`
		Machine     string   `json:"machine"`
		Folders     []string `json:"folders"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return "invalid arguments: " + err.Error(), true, nil
	}
	prompt := strings.TrimSpace(args.Prompt)
	if prompt == "" {
		return "prompt is required", true, nil
	}
	callID := ToolCallID(ctx)
	if callID == "" {
		return "", true, fmt.Errorf("spawn_subagent: no tool call id in context")
	}
	var res acp.SubagentRunResult
	if err := p.call(ctx, acp.MethodVantaloomSubagentRun, acp.SubagentRunParams{
		SessionID:   sessionID,
		ToolCallID:  callID,
		Description: strings.TrimSpace(args.Description),
		Prompt:      prompt,
		Background:  args.Background,
		Model:       strings.TrimSpace(args.Model),
		Effort:      strings.TrimSpace(args.Effort),
		Machine:     strings.TrimSpace(args.Machine),
		Folders:     args.Folders,
	}, &res); err != nil {
		return "", true, err
	}
	return formatSubagentResult(res)
}

// formatSubagentResult turns the sub-agent's outcome into the tool result.
func formatSubagentResult(res acp.SubagentRunResult) (string, bool, error) {
	name := strings.TrimSpace(res.Name)
	report := strings.TrimSpace(res.Report)
	note := strings.TrimSpace(res.Note)
	switch res.Status {
	case "running":
		return fmt.Sprintf("Dispatched sub-agent %q in the background. Its report reaches you as a message when it ends. Do not poll: "+
			"carry on with other work, or end your turn if there is nothing else to do — you will be woken.", name), false, nil
	case "finished":
		out := report
		if out == "" {
			out = "(no report)"
		}
		if note != "" {
			out += "\n\n(" + note + ")"
		}
		return out, false, nil
	case "stopped":
		out := fmt.Sprintf("Sub-agent %q was stopped.", name)
		if note != "" {
			out += " " + note
		}
		if report != "" {
			out += " Its last reply:\n\n" + report
		}
		return out, true, nil
	default: // failed
		out := fmt.Sprintf("Sub-agent %q failed.", name)
		if note != "" {
			out += " " + note
		}
		if report != "" {
			out += " Its last reply:\n\n" + report
		}
		out += fmt.Sprintf("\n\nYou can resume it with send_message (to %q) or carry on without it.", name)
		return out, true, nil
	}
}

func (p *SubagentToolProvider) message(ctx context.Context, sessionID string, raw json.RawMessage, _ UpdateEmitter) (string, bool, error) {
	var args struct {
		To      string `json:"to"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return "invalid arguments: " + err.Error(), true, nil
	}
	if strings.TrimSpace(args.To) == "" || strings.TrimSpace(args.Message) == "" {
		return "to and message are required", true, nil
	}
	var res acp.AgentMessageResult
	if err := p.call(ctx, acp.MethodVantaloomAgentMessage, acp.AgentMessageParams{
		SessionID: sessionID, To: strings.TrimSpace(args.To), Message: strings.TrimSpace(args.Message),
	}, &res); err != nil {
		return err.Error(), true, nil
	}
	switch res.Delivery {
	case "woke":
		return fmt.Sprintf("Delivered; %s was idle and is now working on it.", args.To), false, nil
	case "held":
		return fmt.Sprintf("Delivered; %s was stopped by the user and gets it with the user's next message.", args.To), false, nil
	default:
		return fmt.Sprintf("Delivered; %s reads it at its next step.", args.To), false, nil
	}
}

func (p *SubagentToolProvider) stop(ctx context.Context, sessionID string, raw json.RawMessage, _ UpdateEmitter) (string, bool, error) {
	var args struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.Name) == "" {
		return "name is required", true, nil
	}
	if err := p.call(ctx, acp.MethodVantaloomSubagentStop, acp.SubagentStopParams{SessionID: sessionID, Name: strings.TrimSpace(args.Name)}, nil); err != nil {
		return err.Error(), true, nil
	}
	return fmt.Sprintf("Sub-agent %q stopped.", args.Name), false, nil
}

func (p *SubagentToolProvider) finish(ctx context.Context, sessionID string, raw json.RawMessage, _ UpdateEmitter) (string, bool, error) {
	var args struct {
		Result string `json:"result"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.Result) == "" {
		return "result is required: your final message to the agent that dispatched you", true, nil
	}
	if err := p.call(ctx, acp.MethodVantaloomSubagentFinish, acp.SubagentFinishParams{SessionID: sessionID, Result: strings.TrimSpace(args.Result)}, nil); err != nil {
		return err.Error(), true, nil
	}
	return "Recorded as your final report; your turn ends here. You are woken again only if someone messages you.", false, nil
}

func (p *SubagentToolProvider) expectWait(ctx context.Context, sessionID string, raw json.RawMessage, _ UpdateEmitter) (string, bool, error) {
	var args struct {
		Reason  string `json:"reason"`
		Minutes int    `json:"minutes"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.Reason) == "" || args.Minutes < 1 {
		return "reason and minutes (>= 1) are required", true, nil
	}
	if err := p.call(ctx, acp.MethodVantaloomWaitExpect, acp.WaitExpectParams{SessionID: sessionID, Reason: strings.TrimSpace(args.Reason), Minutes: args.Minutes}, nil); err != nil {
		return err.Error(), true, nil
	}
	return fmt.Sprintf("Noted: waiting about %d minutes for %s. End your turn now; you are woken when it reports.", args.Minutes, args.Reason), false, nil
}
