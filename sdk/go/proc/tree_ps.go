package proc

import (
	"bytes"
	"strconv"
	"strings"
)

// parsePSOutput decodes `ps -axww -o pid=,ppid=,command=` output (macOS / BSD) into ProcessInfo entries,
// preserving the exact untouched command string after the pid and ppid columns.
func parsePSOutput(raw []byte) []ProcessInfo {
	var out []ProcessInfo
	for _, rawLine := range bytes.Split(raw, []byte("\n")) {
		s := strings.TrimSpace(string(rawLine))
		if s == "" {
			continue
		}
		pidTok, rest, ok := cutNextToken(s)
		if !ok {
			continue
		}
		ppidTok, cmdRest, _ := cutNextToken(rest)
		if ppidTok == "" {
			continue
		}
		pid, err1 := strconv.Atoi(pidTok)
		ppid, err2 := strconv.Atoi(ppidTok)
		if err1 != nil || err2 != nil {
			continue
		}
		out = append(out, ProcessInfo{
			PID:         pid,
			ParentPID:   ppid,
			CommandLine: strings.TrimSpace(cmdRest),
		})
	}
	return out
}

func cutNextToken(s string) (tok string, rest string, hasRest bool) {
	s = strings.TrimLeft(s, " \t\r")
	if s == "" {
		return "", "", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' || s[i] == '\t' {
			return s[:i], strings.TrimLeft(s[i+1:], " \t"), true
		}
	}
	return s, "", false
}
