//go:build !windows

package harness

// decodeSystemCodePage: on macOS / Linux the child environment is forced onto a UTF-8 locale (shell_env.go)
// and there is no reliable way to guess another legacy encoding, so non-UTF-8 bytes become U+FFFD.
func decodeSystemCodePage(raw []byte) (string, bool) {
	return "", false
}
