package textclip

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClipNeverSplitsCharacters(t *testing.T) {
	s := strings.Repeat("压缩a", 300)
	for n := 0; n < 40; n++ {
		if got := Clip(s, n); !utf8.ValidString(got) {
			t.Fatalf("Clip(%d) is invalid UTF-8: %q", n, got)
		}
	}
	if Clip("short", 10) != "short" {
		t.Fatal("fitting text changed")
	}
	if got := Clip("abcdef", 3); got != "abc…" {
		t.Fatalf("ascii clip = %q", got)
	}
}
