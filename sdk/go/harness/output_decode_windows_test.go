//go:build windows

package harness

import "testing"

func TestDecodeCodePageGBK(t *testing.T) {
	gbk := []byte{0xB2, 0xE2, 0xCA, 0xD4, 'a', 'g', 'e', 'n', 't', 's'} // "测试agents" in code page 936
	got, ok := decodeCodePage(936, gbk)
	if !ok || got != "测试agents" {
		t.Fatalf("want 测试agents, got %q ok=%v", got, ok)
	}
	if _, ok := decodeCodePage(936, []byte{0xB2}); ok {
		t.Fatalf("a truncated double-byte character must fail strict decoding")
	}
}
