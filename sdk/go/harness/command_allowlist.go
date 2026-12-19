package harness

import (
	"runtime"
	"strings"
)

// DefaultCommandAllowlist seeds the approval whitelist the first time approval settings are used. Read-only
// inspection commands only; the user edits the list afterwards (it is stored with the harness policy).
var DefaultCommandAllowlist = []string{
	"pwd",
	"ls *",
	"dir *",
	"Get-Location",
	"Get-ChildItem *",
	"Get-Content *",
	"Test-Path *",
	"Get-Command *",
	"git status *",
	"git diff *",
	"git log *",
	"git show *",
	"node --version",
	"npm --version",
	"pnpm --version",
	"go version",
	"go env *",
	"python --version",
	"python3 --version",
}

// commandChainChars are what lets one command line run more than one thing (or write somewhere). A command that
// contains any of them never matches the whitelist, so "git status; rm -rf x" cannot ride on "git status *".
var commandChainChars = []string{";", "&", "|", ">", "<", "`", "$(", "\n", "\r"}

// MatchCommandAllowlist reports whether `command` is covered by one of the whitelist `patterns`.
//
// A pattern is a whole command, compared after collapsing whitespace. A trailing " *" means "followed by any
// arguments" (the bare command also matches). Matching ignores case on Windows, where PowerShell and cmd do.
func MatchCommandAllowlist(command string, patterns []string) bool {
	cmd := strings.Join(strings.Fields(command), " ")
	if cmd == "" {
		return false
	}
	for _, c := range commandChainChars {
		if strings.Contains(cmd, c) {
			return false
		}
	}
	fold := runtime.GOOS == "windows"
	eq := func(a, b string) bool {
		if fold {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	for _, raw := range patterns {
		pat := strings.Join(strings.Fields(raw), " ")
		if pat == "" {
			continue
		}
		if base, ok := strings.CutSuffix(pat, " *"); ok {
			if eq(cmd, base) || (len(cmd) > len(base) && eq(cmd[:len(base)], base) && cmd[len(base)] == ' ') {
				return true
			}
			continue
		}
		if eq(cmd, pat) {
			return true
		}
	}
	return false
}
