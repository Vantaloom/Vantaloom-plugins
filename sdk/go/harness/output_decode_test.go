package harness

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestDecodeProcessOutputKeepsUTF8AndCutRunes(t *testing.T) {
	if got := decodeProcessOutput([]byte("D:\\Projects\\测试agents\n")); got != "D:\\Projects\\测试agents\n" {
		t.Fatalf("utf-8 must pass through, got %q", got)
	}
	// A window that starts and ends inside a rune is still UTF-8: only the cut edges become U+FFFD.
	whole := []byte("测试agents")
	cut := whole[1 : len(whole)-0]
	if got := decodeProcessOutput(cut); !strings.HasSuffix(got, "试agents") {
		t.Fatalf("cut window should keep the intact text, got %q", got)
	}
	if !strings.Contains(decodeProcessOutput([]byte("ab\xffcd")), "ab") {
		t.Fatalf("undecodable bytes must not drop the rest of the text")
	}
}

func TestSupervisorOutputCarriesNonASCIIText(t *testing.T) {
	ps := NewProcessSupervisor()
	defer ps.CloseAll()
	snap, err := ps.Start(context.Background(), ExecSpec{
		ConversationID: "conv-utf8",
		Command:        "echo 测试agents",
		WaitDuration:   20 * time.Second,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if !strings.Contains(snap.Output, "测试agents") {
		t.Fatalf("non-ASCII output should arrive intact, got %q", snap.Output)
	}
}

func TestUTF8ChildEnvRespectsExplicitSettings(t *testing.T) {
	env := utf8ChildEnv([]string{"PYTHONIOENCODING=latin-1"})
	count := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "PYTHONIOENCODING=") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("an explicit PYTHONIOENCODING must not be overridden: %v", env)
	}
	if !strings.Contains(strings.Join(env, "\n"), "PYTHONUTF8=1") {
		t.Fatalf("PYTHONUTF8 should be added: %v", env)
	}
}
