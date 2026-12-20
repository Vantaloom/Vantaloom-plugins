package harness

import (
	"strings"
	"testing"
)

func TestAppendApprovalNote(t *testing.T) {
	if got := AppendApprovalNote("out\n", "  "); got != "out\n" {
		t.Fatalf("blank note must leave result untouched, got %q", got)
	}
	got := AppendApprovalNote("exit 0\n", "别动 main 分支")
	want := "exit 0\n\n<system-reminder>\nThe user approved this call and added a note:\n别动 main 分支\n</system-reminder>"
	if got != want {
		t.Fatalf("unexpected note block:\n%q\nwant\n%q", got, want)
	}
	if got := AppendApprovalNote("", "ok"); !strings.HasPrefix(got, "<system-reminder>") {
		t.Fatalf("empty result should become the reminder itself, got %q", got)
	}
}

func TestRejectedByUserText(t *testing.T) {
	if got := RejectedByUserText("vantaloom_exec", ""); got != "The user rejected this vantaloom_exec call." {
		t.Fatalf("got %q", got)
	}
	if got := RejectedByUserText("vantaloom_exec", "换成 pnpm"); !strings.HasSuffix(got, "The user's reason:\n换成 pnpm") {
		t.Fatalf("reason missing: %q", got)
	}
}

func TestClampCommandPurpose(t *testing.T) {
	if got := ClampCommandPurpose("  安装\n依赖  "); got != "安装 依赖" {
		t.Fatalf("got %q", got)
	}
	long := strings.Repeat("测", 30)
	if got := ClampCommandPurpose(long); len([]rune(got)) != MaxCommandPurposeRunes {
		t.Fatalf("want %d runes, got %d", MaxCommandPurposeRunes, len([]rune(got)))
	}
}
