package harness

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const MaxForegroundSleepSeconds = 30

var (
	unixSleepRe  = regexp.MustCompile(`(?i)(?:^|[;&|]\s*|\s)sleep\s+([0-9]+(?:\.[0-9]+)?)([smhd]?)`)
	pwshSleepRe  = regexp.MustCompile(`(?i)(?:start-sleep|sleep)\s+(?:-s(?:econds)?\s+)?([0-9]+)`)
	winTimeoutRe = regexp.MustCompile(`(?i)(?:^|[;&|]\s*)timeout(?:\.exe)?\s+(?:/t\s+)?([0-9]+)`)
	tailFollowRe = regexp.MustCompile(`(?i)(?:^|[;&|]\s*)(?:tail\s+-[a-zA-Z]*f\b|get-content\b[^\n;|&]*-wait\b|watch\s+)`)
	sleepLoopRe  = regexp.MustCompile(`(?i)\bwhile\b[^\n]*\bsleep\b`)
)

// CheckCommandWait inspects a foreground shell command for blocking sleeps (>30s), infinite log followers
// (`tail -f` / `Get-Content -Wait` / `watch`), or shell polling sleep-loops, returning actionable guidance
// to run long tasks in the background with a short `wait_ms` and inspect incremental output via `vantaloom_process_output`.
func CheckCommandWait(command string) (blocked bool, reason string) {
	trimmed := strings.TrimSpace(command)
	if trimmed == "" {
		return false, ""
	}
	if tailFollowRe.MatchString(trimmed) {
		return true, "Foreground log-follow commands (`tail -f`, `Get-Content -Wait`, `watch`) block indefinitely. Start background servers with a small `wait_ms` (e.g. 1000) and read incremental output via `vantaloom_process_output` using `nextOffset`."
	}
	if sleepLoopRe.MatchString(trimmed) {
		return true, "Foreground `while ... sleep` polling loops waste execution time and context. Run the target command directly or poll a background `shell_id` via `vantaloom_process_output` (which wakes in <1ms on new output or process exit!)."
	}

	if m := unixSleepRe.FindStringSubmatch(trimmed); len(m) >= 2 {
		val, err := strconv.ParseFloat(m[1], 64)
		if err == nil {
			mult := 1.0
			switch strings.ToLower(m[2]) {
			case "m":
				mult = 60
			case "h":
				mult = 3600
			case "d":
				mult = 86400
			}
			sec := val * mult
			if sec > MaxForegroundSleepSeconds {
				return true, fmt.Sprintf("Foreground `sleep %.0fs` exceeds the %ds foreground sleep limit. Use `vantaloom_process_output` with `wait_ms` to wait reactively on a running `shell_id` instead of sleeping blindly.", sec, MaxForegroundSleepSeconds)
			}
		}
	}
	if m := pwshSleepRe.FindStringSubmatch(trimmed); len(m) >= 2 {
		if sec, err := strconv.Atoi(m[1]); err == nil && sec > MaxForegroundSleepSeconds {
			return true, fmt.Sprintf("Foreground `Start-Sleep %ds` exceeds the %ds foreground sleep limit. Use `vantaloom_process_output` with `wait_ms` to wait reactively on a running `shell_id` instead of sleeping blindly.", sec, MaxForegroundSleepSeconds)
		}
	}
	if m := winTimeoutRe.FindStringSubmatch(trimmed); len(m) >= 2 {
		if sec, err := strconv.Atoi(m[1]); err == nil && sec > MaxForegroundSleepSeconds {
			return true, fmt.Sprintf("Foreground `timeout /t %d` exceeds the %ds foreground wait limit.", sec, MaxForegroundSleepSeconds)
		}
	}
	return false, ""
}
