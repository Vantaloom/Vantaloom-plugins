// Package textclip shortens text by byte budget without cutting through a UTF-8 character.
//
// Slicing a Go string by bytes (s[:n]) can split a multi-byte character (every CJK character is 3 bytes); the result
// is invalid UTF-8, and a protobuf string field holding it fails to marshal — the whole RPC fails, not just the text.
package textclip

import "unicode/utf8"

// Clip returns s unchanged when it fits in n bytes, otherwise its longest prefix of at most n bytes that ends on a
// character boundary, followed by "…".
func Clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n < 0 {
		n = 0
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}
