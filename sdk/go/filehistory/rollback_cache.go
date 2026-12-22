package filehistory

import (
	"context"
	"os"
	"time"
)

// A disposable immutable summary of the last selection. Never cache how the
// live disk looks. Consecutive preflight, apply and pagination see new edits.
type spanCache struct {
	source    os.FileInfo
	selection string
	spans     map[string]*RollbackSpan
	expires   time.Time
}

func (l *Ledger) previewSpans(ctx context.Context, rounds map[string]bool, cut time.Time, progress func(int64, int64)) (map[string]*RollbackSpan, error) {
	info, e := os.Stat(l.path)
	if os.IsNotExist(e) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	key := Digest([]any{rounds, cut})
	l.mu.Lock()
	prev := l.preview
	l.mu.Unlock()
	if prev != nil && prev.selection == key && time.Now().Before(prev.expires) && os.SameFile(info, prev.source) && prev.source.Size() == info.Size() && prev.source.ModTime().Equal(info.ModTime()) {
		if progress != nil {
			progress(info.Size(), info.Size())
		}
		return prev.spans, nil
	}
	spans, e := l.RollbackSpans(ctx, rounds, cut, progress)
	if e != nil {
		return nil, e
	}
	if len(spans) <= 20000 {
		l.mu.Lock()
		l.preview = &spanCache{info, key, spans, time.Now().Add(60 * time.Second)}
		l.mu.Unlock()
		time.AfterFunc(time.Minute, func() {
			l.mu.Lock()
			defer l.mu.Unlock()
			if l.preview != nil && !time.Now().Before(l.preview.expires) {
				l.preview = nil
			}
		})
	}
	return spans, nil
}
