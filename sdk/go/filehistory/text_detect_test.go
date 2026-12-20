package filehistory

import (
	"bytes"
	"strings"
	"testing"
)

func TestIsBinary(t *testing.T) {
	// 8191 字节 ASCII + 一个 3 字节汉字：抽样（前 8192 字节）末尾正好截断在汉字中间。
	straddle := append(bytes.Repeat([]byte("a"), binarySampleBytes-1), []byte("中文")...)
	invalidSmall := []byte("abc\xff\xfedef")
	invalidEarlyInLarge := append([]byte("abc\xffdef"), bytes.Repeat([]byte("a"), 10000)...)
	controls := bytes.Repeat([]byte{0x01, 0x02, 'a'}, 100) // 2/3 是控制字符
	fewControls := append(bytes.Repeat([]byte("text "), 100), 0x1b, '[', '0', 'm')
	cases := []struct {
		name string
		data []byte
		want bool
	}{
		{"empty", nil, false},
		{"plain text", []byte("package main\n\nfunc main() {}\n"), false},
		{"utf-8 text", []byte("中文内容\r\n第二行\t\f\v"), false},
		{"nul byte", []byte("abc\x00def"), true},
		{"nul after the sample is ignored", append(bytes.Repeat([]byte("a"), binarySampleBytes), 0x00), false},
		{"mostly control chars", controls, true},
		{"a few escape codes", fewControls, false},
		{"del heavy", bytes.Repeat([]byte{0x7f}, 10), true},
		{"invalid utf-8 small file", invalidSmall, true},
		{"truncated rune at the sample edge of a large file", straddle, false},
		{"invalid utf-8 inside the sample of a large file", invalidEarlyInLarge, true},
	}
	for _, c := range cases {
		if got := IsBinary(c.data); got != c.want {
			t.Errorf("%s: IsBinary = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestIsTextIsWholeFileStrict(t *testing.T) {
	if !IsText([]byte("hello\n中文")) || !IsText(nil) {
		t.Fatal("valid UTF-8 without NUL is text")
	}
	// NUL / 非法 UTF-8 出现在抽样之后：IsBinary 看不到，IsText 看得到。
	tail := append([]byte(strings.Repeat("a", 10000)), 0x00)
	if IsText(tail) || IsBinary(tail) {
		t.Fatal("IsText must see a NUL past the sample; IsBinary must not")
	}
	if IsText(append([]byte(strings.Repeat("a", 10000)), 0xff)) {
		t.Fatal("invalid UTF-8 anywhere is not text")
	}
}
