package acp

import "strings"

// Turn-mode commands: an agent announces a slash command whose `_meta[MetaTurnMode]` names a mode ("plan"). When the
// user's message starts with that command, the client strips the "/name" head and sends the rest as the prompt, with
// the mode on the prompt's `_meta[MetaTurnMode]`; the agent runs that one turn in its own native form of the mode
// (Vantaloom: a plan directive; Claude Code: the `plan` permission mode; Codex: the Plan collaboration mode) and goes
// back to normal on the next turn. A command of the same name without the marker is the agent's own and its text is
// passed on untouched.
const (
	MetaTurnMode = "vantaloom/turnMode"
	TurnModePlan = "plan"
)

// PlanTurnDirective is what a plan-mode turn adds after the user's message for agents without a native plan mode
// (Vantaloom, pi): it stays in the history like the rest of the message, so the model later knows that turn was a
// plan; the next turn is a normal one.
const PlanTurnDirective = "<system-reminder>\n" +
	"The user started this turn with /plan: this turn is plan mode. Investigate read-only (read files, search, run only commands that change nothing); " +
	"do not edit or write files and do not run anything that changes the workspace. If the request is unclear, ask with `ask_user` first. " +
	"Then lay the plan out as steps with `update_plan` and explain in your reply what each step changes, in which files, and the risks. " +
	"End the turn there: carry the plan out only when the user approves it in a later message.\n" +
	"</system-reminder>"

// PlanTurnCommand is the `/plan <task>` command an agent announces when it can run a turn in plan mode.
func PlanTurnCommand() AvailableCommand {
	return AvailableCommand{
		Name:        TurnModePlan,
		Description: "计划模式：先出计划，确认后再动手",
		Input:       &AvailableCommandInput{Hint: "要计划的任务"},
		Meta:        map[string]any{MetaTurnMode: TurnModePlan},
	}
}

// CommandTurnMode returns the turn mode a command runs ("" for an ordinary command).
func CommandTurnMode(c AvailableCommand) string {
	if c.Meta == nil {
		return ""
	}
	v, _ := c.Meta[MetaTurnMode].(string)
	return strings.TrimSpace(v)
}

// PromptTurnMode returns the turn mode a `session/prompt` asks for ("" for a normal turn).
func PromptTurnMode(meta map[string]any) string {
	if meta == nil {
		return ""
	}
	v, _ := meta[MetaTurnMode].(string)
	return strings.TrimSpace(v)
}

// WithCommand appends c unless the list already has a command of that name (the agent's own one wins).
func WithCommand(commands []AvailableCommand, c AvailableCommand) []AvailableCommand {
	for _, have := range commands {
		if strings.EqualFold(strings.TrimPrefix(strings.TrimSpace(have.Name), "/"), c.Name) {
			return commands
		}
	}
	return append(commands, c)
}
