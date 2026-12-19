package harness

import (
	"strconv"
	"strings"
)

// The wait row ("等待 <why>", canonical tool vantaloom_wait) also carries what agents schedule for later (L81): Codex's
// sleep, Claude Code's ScheduleWakeup / Cron*, Antigravity's schedule, Vantaloom's expect_wait. An adapter's rule gives
// the verb (定时 / 取消定时…); the title is the agent's reason, the schedule and its prompt, or how long it waits.

// waitTitle names a wait / schedule call: its reason, else the schedule and the prompt it runs, else the duration,
// else the job it acts on.
func waitTitle(in map[string]any) string {
	if s := firstMapString(in, "reason", "description", "toolSummary", "message"); strings.TrimSpace(s) != "" {
		return truncateRunes(strings.TrimSpace(s), 80)
	}
	cron := strings.TrimSpace(firstMapString(in, "cron", "schedule"))
	prompt := strings.TrimSpace(strings.SplitN(strings.TrimSpace(firstMapString(in, "prompt")), "\n", 2)[0])
	if cron != "" || prompt != "" {
		return truncateRunes(strings.Join(nonEmptyStrings(cron, prompt), " · "), 80)
	}
	if d := waitDurationText(in); d != "" {
		return d
	}
	return firstMapString(in, "id", "job_id", "jobId")
}

// waitDurationText is how long a wait call waits, written compactly ("90s" → "1m30s", 12 hours → "12h"); "" when it
// does not say.
func waitDurationText(in map[string]any) string {
	var seconds int
	switch {
	case firstMapInt(in, "duration_ms", "durationMs", "timeout_ms", "timeoutMs") > 0:
		seconds = (firstMapInt(in, "duration_ms", "durationMs", "timeout_ms", "timeoutMs") + 999) / 1000
	case firstMapInt(in, "delaySeconds", "delay_seconds", "seconds", "timeout_seconds") > 0:
		seconds = firstMapInt(in, "delaySeconds", "delay_seconds", "seconds", "timeout_seconds")
	case firstMapInt(in, "minutes") > 0:
		seconds = firstMapInt(in, "minutes") * 60
	default:
		return ""
	}
	return compactDuration(seconds)
}

func compactDuration(seconds int) string {
	if seconds <= 0 {
		return ""
	}
	h, m, s := seconds/3600, seconds%3600/60, seconds%60
	var b strings.Builder
	if h > 0 {
		b.WriteString(strconv.Itoa(h) + "h")
	}
	if m > 0 {
		b.WriteString(strconv.Itoa(m) + "m")
	}
	if s > 0 && h == 0 {
		b.WriteString(strconv.Itoa(s) + "s")
	}
	return b.String()
}

// assimilateWait fills a wait row. A call that stops a schedule (`stop: true`) says so in its verb.
func assimilateWait(ev *AssimilatedToolEvent, in map[string]any, rawInput []byte) {
	ev.Title = waitTitle(in)
	if firstMapBool(in, "stop") {
		ev.ActionLabel = "结束循环"
	}
	ev.CanonicalArgsJSON = rawOrEmptyObject(rawInput)
}
