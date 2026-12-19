package proc

import (
	"strings"
)

// A process's tree (H8): an agent that runs commands itself (Antigravity) and offers no way to stop one from outside
// leaves the client one way — end that command's process in the agent's own tree. Descendants lists the tree with
// command lines (to recognise the command); KillProcessTree ends one process and everything below it.

// ProcessInfo is one process below a root.
type ProcessInfo struct {
	PID       int
	ParentPID int
	// CommandLine is empty when it cannot be read (another user's / protected process).
	CommandLine string
}

// Descendants lists the processes below root (its children, theirs…), parents before their children.
func Descendants(root int) ([]ProcessInfo, error) {
	all, err := listProcesses()
	if err != nil {
		return nil, err
	}
	children := map[int][]ProcessInfo{}
	for _, p := range all {
		if p.PID != root {
			children[p.ParentPID] = append(children[p.ParentPID], p)
		}
	}
	var out []ProcessInfo
	seen := map[int]bool{root: true}
	queue := []int{root}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		for _, c := range children[pid] {
			if seen[c.PID] {
				continue // a reused pid pointing back up the tree
			}
			seen[c.PID] = true
			out = append(out, c)
			queue = append(queue, c.PID)
		}
	}
	for i := range out {
		if out[i].CommandLine == "" {
			out[i].CommandLine = commandLineOf(out[i].PID)
		}
	}
	return out, nil
}

// KillProcessTree ends pid and every process below it (deepest first, so none is re-parented on the way).
func KillProcessTree(pid int) error {
	below, err := Descendants(pid)
	if err != nil {
		return err
	}
	var firstErr error
	for i := len(below) - 1; i >= 0; i-- {
		if err := killPID(below[i].PID); err != nil && firstErr == nil && Alive(below[i].PID) {
			firstErr = err
		}
	}
	if err := killPID(pid); err != nil && Alive(pid) {
		return err
	}
	return firstErr
}

// normalizeSpace collapses runs of whitespace (matching a command line against the command a shell was given).
func normalizeSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// CommandLineRuns reports whether a process's command line carries this command (whitespace-insensitive; the shell
// that runs it has it as an argument, possibly quoted).
func CommandLineRuns(commandLine, command string) bool {
	cmd := normalizeSpace(command)
	if cmd == "" {
		return false
	}
	line := normalizeSpace(commandLine)
	if strings.Contains(line, cmd) {
		return true
	}
	// Quoted for the shell: inner quotes doubled or escaped.
	for _, q := range []string{strings.ReplaceAll(cmd, `"`, `\"`), strings.ReplaceAll(cmd, `"`, `""`)} {
		if q != cmd && strings.Contains(line, q) {
			return true
		}
	}
	return false
}
