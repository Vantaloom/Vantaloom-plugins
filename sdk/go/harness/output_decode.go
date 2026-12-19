package harness

import (
	"strings"
	"unicode/utf8"
)

// decodeProcessOutput turns raw process output into valid UTF-8 text.
//
// Commands are started with UTF-8 console settings (see shell_env.go), so output is normally UTF-8 already.
// Programs that still write in the system code page (Windows built-ins, old tools writing GBK/Shift-JIS…)
// are decoded with that code page instead of being shown as U+FFFD. Bytes that fit no encoding stay as
// replacement characters rather than being dropped.
func decodeProcessOutput(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	// A read window can start or end in the middle of a multi-byte rune: that alone must not send us down
	// the legacy-code-page path.
	core := trimPartialUTF8(raw)
	if utf8.Valid(core) {
		return strings.ToValidUTF8(string(raw), "�")
	}
	if text, ok := decodeSystemCodePage(raw); ok {
		return text
	}
	return strings.ToValidUTF8(string(raw), "�")
}

// trimPartialUTF8 drops UTF-8 continuation bytes at the start and an incomplete rune at the end.
func trimPartialUTF8(b []byte) []byte {
	start := 0
	for start < len(b) && start < utf8.UTFMax && !utf8.RuneStart(b[start]) {
		start++
	}
	b = b[start:]
	end := len(b)
	for i := end - 1; i >= 0 && i >= end-utf8.UTFMax; i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:end]) {
				end = i
			}
			break
		}
	}
	return b[:end]
}
