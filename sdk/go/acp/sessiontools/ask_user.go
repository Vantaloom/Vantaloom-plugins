package sessiontools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"vantaloom.dev/sdk/go/acp"
)

// AskUserToolProvider contributes `ask_user`: the agent asks the user one or more questions (single choice, multiple
// choice, options plus a free answer) and waits. It rides on ACP `elicitation/create` in form mode — a standard
// requestedSchema for any client, plus Vantaloom's richer question list and optional time limit in `_meta`.
// The answers come back as structured JSON. Only offered when the client answers form elicitations.
type AskUserToolProvider struct {
	ask     func(ctx context.Context, sessionID string, params acp.ElicitationCreateParams) (acp.ElicitationCreateResult, error)
	enabled func() bool
}

func NewAskUserToolProvider(
	ask func(ctx context.Context, sessionID string, params acp.ElicitationCreateParams) (acp.ElicitationCreateResult, error),
	enabled func() bool,
) *AskUserToolProvider {
	return &AskUserToolProvider{ask: ask, enabled: enabled}
}

func (*AskUserToolProvider) ID() string { return "vantaloom.builtin.ask-user" }

const askUserToolSchema = `{"type":"object","properties":{` +
	`"questions":{"type":"array","minItems":1,"maxItems":6,"description":"The questions, asked together on one card","items":{"type":"object","properties":{` +
	`"id":{"type":"string","description":"Short key for this question; the answer refers to it"},` +
	`"question":{"type":"string","description":"The full question, in the user's language"},` +
	`"header":{"type":"string","description":"Very short label (at most 12 characters) shown before the question"},` +
	`"multi_select":{"type":"boolean","description":"Allow picking several options"},` +
	`"options":{"type":"array","maxItems":6,"description":"2-6 concise choices","items":{"type":"object","properties":{"label":{"type":"string"},"description":{"type":"string","description":"One line on what this choice means"}},"required":["label"]}},` +
	`"allow_custom":{"type":"boolean","description":"Also let the user type their own answer (default true)"}` +
	`},"required":["question"]}},` +
	`"timeout_seconds":{"type":"integer","minimum":10,"description":"Optional. If the user has not started answering within this time the question is dropped and you are told they are away (then continue with sensible defaults you state, or stop)."}` +
	`},"required":["questions"]}`

func (p *AskUserToolProvider) SessionTools() []SessionToolSpec {
	if p.enabled == nil || !p.enabled() {
		return nil
	}
	return []SessionToolSpec{{
		Name:  "ask_user",
		Title: "Ask the User",
		Description: "Ask the user one or more questions and wait for their answers. Use it only when you genuinely need a decision or " +
			"information you cannot reasonably infer (choosing between approaches, missing requirements, confirming something risky). " +
			"Prefer concrete options; the user can still type their own answer unless allow_custom is false. Answers come back as JSON " +
			"(status answered / skipped / expired / cancelled).",
		InputSchema:  json.RawMessage(askUserToolSchema),
		ReadOnly:     true,
		ParallelSafe: false,
		ACPSeatKind:  "other",
		Execute:      p.execute,
	}}
}

type askUserArgs struct {
	Questions []struct {
		ID          string `json:"id"`
		Question    string `json:"question"`
		Header      string `json:"header"`
		MultiSelect bool   `json:"multi_select"`
		Options     []struct {
			Label       string `json:"label"`
			Description string `json:"description"`
		} `json:"options"`
		AllowCustom *bool `json:"allow_custom"`
	} `json:"questions"`
	TimeoutSeconds int `json:"timeout_seconds"`
}

type askedQuestionOut struct {
	ID          string           `json:"id"`
	Question    string           `json:"question"`
	Header      string           `json:"header,omitempty"`
	MultiSelect bool             `json:"multiSelect,omitempty"`
	Options     []askedOptionOut `json:"options,omitempty"`
	AllowCustom bool             `json:"allowCustom"`
}

type askedOptionOut struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
}

func (p *AskUserToolProvider) execute(ctx context.Context, sessionID string, raw json.RawMessage, _ UpdateEmitter) (string, bool, error) {
	var args askUserArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return "invalid arguments: " + err.Error(), true, nil
	}
	if len(args.Questions) == 0 {
		return "questions is required", true, nil
	}
	questions := make([]askedQuestionOut, 0, len(args.Questions))
	props := map[string]any{}
	seen := map[string]bool{}
	for i, q := range args.Questions {
		text := strings.TrimSpace(q.Question)
		if text == "" {
			return fmt.Sprintf("question %d is empty", i+1), true, nil
		}
		id := strings.TrimSpace(q.ID)
		if id == "" {
			id = fmt.Sprintf("q%d", i+1)
		}
		if seen[id] {
			return fmt.Sprintf("duplicate question id %q", id), true, nil
		}
		seen[id] = true
		allowCustom := q.AllowCustom == nil || *q.AllowCustom
		out := askedQuestionOut{ID: id, Question: text, Header: strings.TrimSpace(q.Header), MultiSelect: q.MultiSelect, AllowCustom: allowCustom}
		var labels []string
		for _, o := range q.Options {
			if l := strings.TrimSpace(o.Label); l != "" {
				out.Options = append(out.Options, askedOptionOut{Label: l, Description: strings.TrimSpace(o.Description)})
				labels = append(labels, l)
			}
		}
		if len(labels) == 0 {
			out.AllowCustom = true
		}
		questions = append(questions, out)
		// Standard schema for clients without Vantaloom's _meta (a free answer cannot be expressed next to an enum).
		switch {
		case q.MultiSelect && len(labels) > 0:
			props[id] = map[string]any{"type": "array", "title": text, "items": map[string]any{"type": "string", "enum": labels}}
		case len(labels) > 0 && !out.AllowCustom:
			props[id] = map[string]any{"type": "string", "title": text, "enum": labels}
		default:
			props[id] = map[string]any{"type": "string", "title": text}
		}
	}
	schema, _ := json.Marshal(map[string]any{"type": "object", "properties": props})
	meta := map[string]any{"vantaloom/questions": questions}
	if args.TimeoutSeconds > 0 {
		meta["vantaloom/timeoutSeconds"] = max(10, args.TimeoutSeconds)
	}
	message := questions[0].Question
	if len(questions) > 1 {
		message = fmt.Sprintf("%d questions", len(questions))
	}
	res, err := p.ask(ctx, sessionID, acp.ElicitationCreateParams{
		Mode:            "form",
		Message:         message,
		RequestedSchema: schema,
		Meta:            meta,
	})
	if err != nil {
		return "could not ask the user: " + err.Error(), true, nil
	}
	return formatAskUserResult(res, args.TimeoutSeconds), false, nil
}

func formatAskUserResult(res acp.ElicitationCreateResult, timeoutSeconds int) string {
	out := map[string]any{}
	switch res.Action {
	case "accept":
		out["status"] = "answered"
		var content map[string]json.RawMessage
		if json.Unmarshal(res.Content, &content) == nil {
			if answers, ok := content["answers"]; ok {
				out["answers"] = answers
			} else {
				out["answers"] = content
			}
		}
	case "decline":
		out["status"] = "skipped"
		out["note"] = "The user chose not to answer. Continue with your best judgment and say what you assumed."
	default:
		var c struct {
			TimedOut bool `json:"timedOut"`
		}
		if json.Unmarshal(res.Content, &c) == nil && c.TimedOut {
			out["status"] = "expired"
			out["note"] = fmt.Sprintf("The user did not start answering within %d seconds and is probably away. Continue with sensible defaults (state them clearly) if it is safe; otherwise stop and wait for the user.", timeoutSeconds)
		} else {
			out["status"] = "cancelled"
		}
	}
	b, _ := json.Marshal(out)
	return string(b)
}
