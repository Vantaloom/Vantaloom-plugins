package harness

import "strings"

// MaxCommandPurposeRunes bounds the agent-declared command purpose shown in place of the raw command line.
const MaxCommandPurposeRunes = 20

// ClampCommandPurpose collapses whitespace in an agent-declared command purpose to a single line and
// cuts it to MaxCommandPurposeRunes runes. An empty or whitespace-only purpose stays empty.
func ClampCommandPurpose(raw string) string {
	oneLine := strings.Join(strings.Fields(raw), " ")
	runes := []rune(oneLine)
	if len(runes) <= MaxCommandPurposeRunes {
		return oneLine
	}
	return strings.TrimSpace(string(runes[:MaxCommandPurposeRunes]))
}
