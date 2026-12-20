package convlife

import (
	"time"

	conversationsv1 "vantaloom.dev/proto/gen/vantaloom/plugins/conversations/v1"
)

// Temporary conversations (L65) are cleaned up once the user has not sent a prompt for a while. The rule lives here so
// the conversation store (its re-check right before a delete) and the cleanup plugin read the clock the same way; the
// workbench's countdown (plugins/temporary-conversations/countdown.ts) follows the same rule.

// TemporaryClockStart is when a temporary conversation's clock started, in Unix milliseconds: the user's last prompt
// (its creation when the user has not sent one yet), but never before it became temporary — a conversation marked
// temporary later is not cleaned up at once for being quiet long before.
func TemporaryClockStart(c *conversationsv1.ConversationItem) int64 {
	start := c.GetLastUserPromptAtUnixMs()
	if start == 0 {
		start = c.GetCreatedAtUnixMs()
	}
	return max(start, c.GetTemporarySinceUnixMs())
}

// TemporaryExpiresAt is when the clock runs out under threshold.
func TemporaryExpiresAt(c *conversationsv1.ConversationItem, threshold time.Duration) time.Time {
	return time.UnixMilli(TemporaryClockStart(c)).Add(threshold)
}

// TemporaryExpired reports whether c is a temporary conversation whose clock has run out at now (exactly at the
// threshold counts as run out).
func TemporaryExpired(c *conversationsv1.ConversationItem, threshold time.Duration, now time.Time) bool {
	return c.GetTemporary() && !now.Before(TemporaryExpiresAt(c, threshold))
}

// TemporaryExpiredBy reports whether c is a temporary conversation whose clock started no later than cutoff (Unix
// milliseconds) — the same test as TemporaryExpired with cutoff = now − threshold, for a store that is handed the
// cutoff instead of the threshold.
func TemporaryExpiredBy(c *conversationsv1.ConversationItem, cutoff int64) bool {
	return c.GetTemporary() && TemporaryClockStart(c) <= cutoff
}
