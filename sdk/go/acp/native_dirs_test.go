package acp

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestNativeDirsUpdateRoundTrip(t *testing.T) {
	payload := map[string]any{
		"sessionId": "sess_1",
		"update": NativeDirsUpdate([]NativeDirReport{
			{Path: "/tmp/claude-1000/proj/uuid-1/scratchpad", Label: "Claude Code · scratchpad", ReadOnly: true},
		}),
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	u, err := ParseSessionUpdate(raw)
	if err != nil {
		t.Fatal(err)
	}
	dirs, ok := ExtractNativeDirsUpdate(u)
	if !ok || len(dirs) != 1 {
		t.Fatalf("expected 1 dir, got ok=%v dirs=%+v", ok, dirs)
	}
	if dirs[0].Label != "Claude Code · scratchpad" || !dirs[0].ReadOnly {
		t.Fatalf("unexpected dir report: %+v", dirs[0])
	}
}

func TestResolveNativeDirPathPlaceholderAndTraversalGuard(t *testing.T) {
	tmpl := filepath.Join("home", ".gemini", "antigravity-cli", "brain", NativeDirACPSessionIDPlaceholder)
	if got := ResolveNativeDirPath(tmpl, ""); got != "" {
		t.Fatalf("expected empty when session id missing, got %q", got)
	}
	if got := ResolveNativeDirPath(tmpl, "../escape"); got != "" {
		t.Fatalf("expected empty on traversal session id, got %q", got)
	}
	want := filepath.Clean(filepath.Join("home", ".gemini", "antigravity-cli", "brain", "conv-uuid-123"))
	if got := ResolveNativeDirPath(tmpl, "conv-uuid-123"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
