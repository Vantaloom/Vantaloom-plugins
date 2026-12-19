// Package seam provides lock-free read-path generic extension seams (onion-style middleware)
// and deterministic ordered contribution lists modeled after Cordis / workbench-kernel.
package seam

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
)

// ErrNoBaseHandler is returned when a Seam is invoked while its base implementation is nil.
var ErrNoBaseHandler = errors.New("seam has no base implementation")

// Handler is the core execution signature wrapped by a Seam.
type Handler[Req any, Res any] func(ctx context.Context, req Req) (Res, error)

// Wrapper intercepts a Seam invocation and may delegate to next.
type Wrapper[Req any, Res any] func(ctx context.Context, req Req, next Handler[Req, Res]) (Res, error)

type wrapperEntry[Req any, Res any] struct {
	seq     uint64
	owner   string
	order   int
	wrapper Wrapper[Req, Res]
}

// Seam composes a base handler with dynamically registered plugin wrappers.
// Reads (Invoke) execute through an immutable atomic function pointer with ZERO locks and ZERO allocations.
type Seam[Req any, Res any] struct {
	id       string
	mu       sync.Mutex
	seqGen   uint64
	base     Handler[Req, Res]
	wrappers []wrapperEntry[Req, Res]
	compiled atomic.Pointer[Handler[Req, Res]]
}

// NewSeam creates a named Seam with an initial fallback/base handler.
func NewSeam[Req any, Res any](id string, base Handler[Req, Res]) *Seam[Req, Res] {
	s := &Seam[Req, Res]{
		id:   id,
		base: base,
	}
	s.recompileLocked()
	return s
}

func (s *Seam[Req, Res]) ID() string {
	return s.id
}

// SetBase updates the innermost base handler and recompiles the call chain.
// Returns an undo function restoring the previous base handler.
func (s *Seam[Req, Res]) SetBase(nextBase Handler[Req, Res]) func() {
	s.mu.Lock()
	prev := s.base
	s.base = nextBase
	s.recompileLocked()
	s.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.base = prev
			s.recompileLocked()
			s.mu.Unlock()
		})
	}
}

// Wrap registers an interceptor at the given order (lower order runs closer to base; higher order wraps outer,
// and equal order preserves latest-registered outermost semantics matching Cordis).
// Returns an idempotent dispose closure that cleanly removes this wrapper.
func (s *Seam[Req, Res]) Wrap(owner string, order int, w Wrapper[Req, Res]) func() {
	s.mu.Lock()
	s.seqGen++
	seq := s.seqGen
	s.wrappers = append(s.wrappers, wrapperEntry[Req, Res]{
		seq:     seq,
		owner:   owner,
		order:   order,
		wrapper: w,
	})
	s.recompileLocked()
	s.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			idx := slices.IndexFunc(s.wrappers, func(e wrapperEntry[Req, Res]) bool {
				return e.seq == seq
			})
			if idx >= 0 {
				s.wrappers = slices.Delete(s.wrappers, idx, idx+1)
				s.recompileLocked()
			}
			s.mu.Unlock()
		})
	}
}

func (s *Seam[Req, Res]) recompileLocked() {
	sorted := slices.Clone(s.wrappers)
	slices.SortFunc(sorted, func(a, b wrapperEntry[Req, Res]) int {
		if c := cmp.Compare(a.order, b.order); c != 0 {
			return c
		}
		return cmp.Compare(a.seq, b.seq)
	})

	chain := s.base
	if chain == nil {
		seamID := s.id
		chain = func(_ context.Context, _ Req) (Res, error) {
			var zero Res
			if seamID == "" {
				return zero, ErrNoBaseHandler
			}
			return zero, fmt.Errorf("%w: %s", ErrNoBaseHandler, seamID)
		}
	}
	for _, entry := range sorted {
		inner := chain
		w := entry.wrapper
		chain = func(ctx context.Context, req Req) (Res, error) {
			return w(ctx, req, inner)
		}
	}
	fn := chain
	s.compiled.Store(&fn)
}

// Invoke executes the compiled middleware chain with zero lock contention.
func (s *Seam[Req, Res]) Invoke(ctx context.Context, req Req) (Res, error) {
	fn := s.compiled.Load()
	return (*fn)(ctx, req)
}

// ContributionItem wraps a contributed value with deterministic ordering and ownership metadata.
type ContributionItem[T any] struct {
	ID    string
	Owner string
	Order int
	Value T
}

type storedContribution[T any] struct {
	seq  uint64
	item ContributionItem[T]
}

// ContributionList maintains a reactive, deterministically ordered set of plugin contributions.
// Same ID registered later supersedes the earlier one and automatically restores the earlier one when disposed!
type ContributionList[T any] struct {
	id        string
	mu        sync.Mutex
	seqGen    uint64
	entries   []storedContribution[T]
	listeners map[uint64]func()
	snapshot  atomic.Pointer[[]ContributionItem[T]]
}

// NewContributionList constructs a named contribution registry.
func NewContributionList[T any](id string) *ContributionList[T] {
	c := &ContributionList[T]{
		id:        id,
		listeners: make(map[uint64]func()),
	}
	empty := []ContributionItem[T](nil)
	c.snapshot.Store(&empty)
	return c
}

func (c *ContributionList[T]) ID() string {
	return c.id
}

// Contribute adds item to the list. If multiple active entries share the same ID,
// the most recently contributed entry wins; disposing it automatically reveals the superseded entry.
func (c *ContributionList[T]) Contribute(item ContributionItem[T]) func() {
	c.mu.Lock()
	c.seqGen++
	seq := c.seqGen
	c.entries = append(c.entries, storedContribution[T]{seq: seq, item: item})
	c.rebuildLocked()
	subs := c.copyListenersLocked()
	c.mu.Unlock()

	for _, fn := range subs {
		fn()
	}

	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			idx := slices.IndexFunc(c.entries, func(e storedContribution[T]) bool {
				return e.seq == seq
			})
			if idx < 0 {
				c.mu.Unlock()
				return
			}
			c.entries = slices.Delete(c.entries, idx, idx+1)
			c.rebuildLocked()
			subs := c.copyListenersLocked()
			c.mu.Unlock()
			for _, fn := range subs {
				fn()
			}
		})
	}
}

// Items returns an immutable sorted slice of active contributions with zero locking.
func (c *ContributionList[T]) Items() []ContributionItem[T] {
	return *c.snapshot.Load()
}

// Subscribe registers a change callback and returns an unsubscribe closure.
func (c *ContributionList[T]) Subscribe(fn func()) func() {
	c.mu.Lock()
	c.seqGen++
	id := c.seqGen
	c.listeners[id] = fn
	c.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			delete(c.listeners, id)
			c.mu.Unlock()
		})
	}
}

func (c *ContributionList[T]) copyListenersLocked() []func() {
	if len(c.listeners) == 0 {
		return nil
	}
	out := make([]func(), 0, len(c.listeners))
	for _, fn := range c.listeners {
		out = append(out, fn)
	}
	return out
}

func (c *ContributionList[T]) rebuildLocked() {
	// Latest seq wins per ID (exact Cordis supersede & restore rule)
	winners := make(map[string]storedContribution[T], len(c.entries))
	for _, e := range c.entries {
		winners[e.item.ID] = e
	}
	active := make([]storedContribution[T], 0, len(winners))
	for _, e := range winners {
		active = append(active, e)
	}
	slices.SortFunc(active, func(a, b storedContribution[T]) int {
		if cmpOrder := cmp.Compare(a.item.Order, b.item.Order); cmpOrder != 0 {
			return cmpOrder
		}
		if cmpSeq := cmp.Compare(a.seq, b.seq); cmpSeq != 0 {
			return cmpSeq
		}
		return cmp.Compare(a.item.ID, b.item.ID)
	})
	flat := make([]ContributionItem[T], len(active))
	for i, e := range active {
		flat[i] = e.item
	}
	c.snapshot.Store(&flat)
}
