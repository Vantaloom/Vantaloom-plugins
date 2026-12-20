package harness

import "testing"

func TestToolSearchSelectTitle(t *testing.T) {
	got := toolSearchSelectTitle("mcp__vantaloom__vantaloom_write_file, mcp__vantaloom__vantaloom_exec,Bash")
	if got != "vantaloom_write_file、vantaloom_exec、Bash" {
		t.Fatalf("title = %q", got)
	}
}
