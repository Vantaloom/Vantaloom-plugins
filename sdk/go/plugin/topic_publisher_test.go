package plugin

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestTopicPublisherPublishesNewestStateAndCoalesces(t *testing.T) {
	var mu sync.Mutex
	state := 0
	var got []int
	release := make(chan struct{})
	first := true
	p := newTopicPublisher("t", func() any {
		mu.Lock()
		defer mu.Unlock()
		return state
	}, func(_ context.Context, payload any) error {
		if first {
			first = false
			<-release // hold the first publish while more changes pile up
		}
		mu.Lock()
		got = append(got, payload.(int))
		mu.Unlock()
		return nil
	})
	defer p.Close()

	p.Mark()
	time.Sleep(20 * time.Millisecond)
	for i := 1; i <= 50; i++ {
		mu.Lock()
		state = i
		mu.Unlock()
		p.Mark()
	}
	close(release)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		last := 0
		if n > 0 {
			last = got[n-1]
		}
		mu.Unlock()
		if last == 50 {
			if n > 3 {
				t.Fatalf("expected the burst to coalesce into a couple of publishes, got %d: %v", n, got)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("newest state never published: %v", got)
}

func TestTopicPublisherRetriesOnNextMarkAfterFailure(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	ok := make(chan struct{}, 1)
	p := newTopicPublisher("t", func() any { return nil }, func(context.Context, any) error {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			return errors.New("kernel away")
		}
		ok <- struct{}{}
		return nil
	})
	defer p.Close()
	p.Mark()
	time.Sleep(20 * time.Millisecond)
	p.Mark()
	select {
	case <-ok:
	case <-time.After(2 * time.Second):
		t.Fatal("second Mark did not publish again after a failure")
	}
}

func TestTopicPublisherCloseStopsAndIgnoresLaterMarks(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	p := newTopicPublisher("t", func() any { return nil }, func(context.Context, any) error {
		mu.Lock()
		calls++
		mu.Unlock()
		return nil
	})
	p.Close()
	p.Mark()
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if calls != 0 {
		t.Fatalf("published after Close: %d", calls)
	}
}
