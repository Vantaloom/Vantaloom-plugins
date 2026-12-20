package harness

import "testing"

func TestMatchCommandAllowlist(t *testing.T) {
	list := []string{"git status *", "pwd", "go version"}
	cases := []struct {
		cmd  string
		want bool
	}{
		{"git status", true},
		{"git   status  --short", true},
		{"git statusx", false},
		{"pwd", true},
		{"pwd -P", false}, // no " *": exact only
		{"go version", true},
		{"git status; rm -rf /", false},
		{"git status && echo hi", false},
		{"git status | Out-File x", false},
		{"git status > out.txt", false},
		{"git status $(whoami)", false},
		{"", false},
	}
	for _, c := range cases {
		if got := MatchCommandAllowlist(c.cmd, list); got != c.want {
			t.Errorf("%q: got %v want %v", c.cmd, got, c.want)
		}
	}
}
