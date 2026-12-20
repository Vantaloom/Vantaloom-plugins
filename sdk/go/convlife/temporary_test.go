package convlife

import (
	"testing"
	"time"

	conversationsv1 "vantaloom.dev/proto/gen/vantaloom/plugins/conversations/v1"
)

func TestTemporaryClockStart(t *testing.T) {
	cases := []struct {
		name string
		c    *conversationsv1.ConversationItem
		want int64
	}{
		{"never prompted: creation", &conversationsv1.ConversationItem{CreatedAtUnixMs: 100, TemporarySinceUnixMs: 100}, 100},
		{"last prompt", &conversationsv1.ConversationItem{CreatedAtUnixMs: 100, LastUserPromptAtUnixMs: 500, TemporarySinceUnixMs: 100}, 500},
		{"marked temporary after the last prompt", &conversationsv1.ConversationItem{CreatedAtUnixMs: 100, LastUserPromptAtUnixMs: 500, TemporarySinceUnixMs: 900}, 900},
		{"old record without since", &conversationsv1.ConversationItem{CreatedAtUnixMs: 100}, 100},
	}
	for _, tc := range cases {
		if got := TemporaryClockStart(tc.c); got != tc.want {
			t.Errorf("%s: start %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestTemporaryExpiredBoundary(t *testing.T) {
	start := time.UnixMilli(1_000_000)
	c := &conversationsv1.ConversationItem{Temporary: true, CreatedAtUnixMs: start.UnixMilli(), TemporarySinceUnixMs: start.UnixMilli()}
	threshold := 7 * 24 * time.Hour
	if TemporaryExpired(c, threshold, start.Add(threshold-time.Millisecond)) {
		t.Fatal("expired a millisecond early")
	}
	if !TemporaryExpired(c, threshold, start.Add(threshold)) {
		t.Fatal("not expired exactly at the threshold")
	}
	// A shorter threshold makes the same conversation due at once (the threshold is applied on every read).
	if !TemporaryExpired(c, time.Hour, start.Add(2*time.Hour)) {
		t.Fatal("a lowered threshold was not applied")
	}
	// The store's cutoff test agrees with the threshold test.
	now := start.Add(threshold)
	if !TemporaryExpiredBy(c, now.Add(-threshold).UnixMilli()) || TemporaryExpiredBy(c, now.Add(-threshold).UnixMilli()-1) {
		t.Fatal("cutoff test disagrees with the threshold test at the boundary")
	}
	// A user prompt restarts the clock.
	c.LastUserPromptAtUnixMs = start.Add(threshold).UnixMilli()
	if TemporaryExpired(c, threshold, start.Add(threshold)) {
		t.Fatal("expired right after a prompt")
	}
	// Not temporary: never expires.
	c.Temporary = false
	if TemporaryExpired(c, time.Millisecond, start.Add(100*threshold)) || TemporaryExpiredBy(c, start.Add(100*threshold).UnixMilli()) {
		t.Fatal("a permanent conversation expired")
	}
}
