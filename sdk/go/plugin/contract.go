package plugin

import (
	"context"
	"fmt"
	"slices"
	"sync"
)

type managedEntry struct {
	desc          Descriptor
	order         int
	desired       bool
	enableSeq     uint64
	supersededBy  string
	scope         *Scope
	providerEpoch uint64
	boundInputs   map[string]uint64
	lastErr       string
}

type activeService struct {
	ownerID string
	epoch   uint64
	impl    any
}

// Host orchestrates plugin registration, service superseding/rollback, dependency graphs, and events.
type Host struct {
	rootCtx    context.Context
	rootCancel context.CancelFunc

	mu          sync.RWMutex
	reconcileMu sync.Mutex
	seqGen      uint64
	entries     map[string]*managedEntry
	orderList   []string
	services    map[string]activeService

	eventMu   sync.RWMutex
	eventSeq  uint64
	eventSubs map[string]map[uint64]func(any)
	stateSubs map[uint64]func()
}

// NewHost creates a new Cordis-isomorphic Go plugin Host rooted at parentCtx.
func NewHost(parentCtx context.Context) *Host {
	if parentCtx == nil {
		parentCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(parentCtx)
	return &Host{
		rootCtx:    ctx,
		rootCancel: cancel,
		entries:    make(map[string]*managedEntry),
		services:   make(map[string]activeService),
		eventSubs:  make(map[string]map[uint64]func(any)),
		stateSubs:  make(map[uint64]func()),
	}
}

// Register adds a plugin Descriptor and reconciles active providers if DefaultEnabled is true.
func (h *Host) Register(desc Descriptor) error {
	h.reconcileMu.Lock()
	defer h.reconcileMu.Unlock()

	h.mu.Lock()
	if _, exists := h.entries[desc.ID]; exists {
		h.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrDuplicatePluginID, desc.ID)
	}
	h.seqGen++
	entry := &managedEntry{
		desc:      desc,
		order:     len(h.orderList),
		desired:   desc.Locked || desc.DefaultEnabled,
		enableSeq: h.seqGen,
	}
	h.entries[desc.ID] = entry
	h.orderList = append(h.orderList, desc.ID)
	h.mu.Unlock()

	h.reconcileLocked()
	h.notifyStateSubscribers()
	return nil
}

// SetEnabled toggles a plugin's desired state.
// Locked plugins cannot be directly disabled (returns ErrPluginLocked), matching frontend PluginManagerService.
func (h *Host) SetEnabled(pluginID string, enabled bool) error {
	h.reconcileMu.Lock()
	defer h.reconcileMu.Unlock()

	h.mu.Lock()
	entry, ok := h.entries[pluginID]
	if !ok {
		h.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrUnknownPlugin, pluginID)
	}
	if !enabled && entry.desc.Locked {
		h.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrPluginLocked, pluginID)
	}
	if entry.desired == enabled {
		h.mu.Unlock()
		return nil
	}
	entry.desired = enabled
	if enabled {
		h.seqGen++
		entry.enableSeq = h.seqGen
	}
	h.mu.Unlock()

	h.reconcileLocked()
	h.notifyStateSubscribers()
	return nil
}

// Snapshots returns deterministic status snapshots of all registered plugins in registration order.
func (h *Host) Snapshots() []Snapshot {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]Snapshot, 0, len(h.orderList))
	for _, id := range h.orderList {
		e := h.entries[id]
		out = append(out, Snapshot{
			ID:           e.desc.ID,
			Name:         e.desc.Name,
			Version:      e.desc.Version,
			Category:     e.desc.Category,
			Locked:       e.desc.Locked,
			Enabled:      e.desired && e.supersededBy == "",
			Active:       e.scope != nil,
			SupersededBy: e.supersededBy,
			Provides:     slices.Clone(e.desc.Provides),
			Inject:       slices.Clone(e.desc.Inject),
			LastError:    e.lastErr,
		})
	}
	return out
}

// Service looks up an active service instance by ID.
func (h *Host) Service(serviceID string) (any, error) {
	h.mu.RLock()
	svc, ok := h.services[serviceID]
	h.mu.RUnlock()
	if !ok || svc.impl == nil {
		return nil, fmt.Errorf("%w: %s", ErrServiceNotProvided, serviceID)
	}
	return svc.impl, nil
}

// Publish broadcasts an event on topic to all active subscribers.
func (h *Host) Publish(topic string, event any) {
	h.eventMu.RLock()
	bucket := h.eventSubs[topic]
	if len(bucket) == 0 {
		h.eventMu.RUnlock()
		return
	}
	fns := make([]func(any), 0, len(bucket))
	for _, fn := range bucket {
		fns = append(fns, fn)
	}
	h.eventMu.RUnlock()

	for _, fn := range fns {
		fn(event)
	}
}

// Subscribe registers a topic callback on the Host bus.
func (h *Host) Subscribe(topic string, fn func(any)) func() {
	h.eventMu.Lock()
	h.eventSeq++
	id := h.eventSeq
	bucket := h.eventSubs[topic]
	if bucket == nil {
		bucket = make(map[uint64]func(any))
		h.eventSubs[topic] = bucket
	}
	bucket[id] = fn
	h.eventMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			h.eventMu.Lock()
			if b := h.eventSubs[topic]; b != nil {
				delete(b, id)
				if len(b) == 0 {
					delete(h.eventSubs, topic)
				}
			}
			h.eventMu.Unlock()
		})
	}
}

// SubscribeState registers a listener notified whenever plugin snapshots change.
func (h *Host) SubscribeState(fn func()) func() {
	h.eventMu.Lock()
	h.eventSeq++
	id := h.eventSeq
	h.stateSubs[id] = fn
	h.eventMu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			h.eventMu.Lock()
			delete(h.stateSubs, id)
			h.eventMu.Unlock()
		})
	}
}

// Close shuts down all active plugins in reverse dependency/activation order and releases resources.
func (h *Host) Close() {
	h.reconcileMu.Lock()
	defer h.reconcileMu.Unlock()

	h.mu.Lock()
	var scopes []*Scope
	for i := len(h.orderList) - 1; i >= 0; i-- {
		e := h.entries[h.orderList[i]]
		if e.scope != nil {
			scopes = append(scopes, e.scope)
			e.scope = nil
		}
		e.desired = false
	}
	h.mu.Unlock()

	for _, sc := range scopes {
		sc.dispose()
	}
	h.rootCancel()
}

func (h *Host) bindServiceInstance(pluginID, serviceID string, impl any) {
	h.mu.Lock()
	h.seqGen++
	h.services[serviceID] = activeService{
		ownerID: pluginID,
		epoch:   h.seqGen,
		impl:    impl,
	}
	h.mu.Unlock()
}

func (h *Host) unbindServiceInstance(pluginID, serviceID string) {
	h.mu.Lock()
	if cur, ok := h.services[serviceID]; ok && cur.ownerID == pluginID {
		delete(h.services, serviceID)
	}
	h.mu.Unlock()
}

func (h *Host) notifyStateSubscribers() {
	h.eventMu.RLock()
	fns := make([]func(), 0, len(h.stateSubs))
	for _, fn := range h.stateSubs {
		fns = append(fns, fn)
	}
	h.eventMu.RUnlock()

	for _, fn := range fns {
		fn()
	}
}

// reconcileLocked computes service winners (latest enableSeq wins per provided service ID),
// tears down superseded/disabled/stale-dependency scopes, and mounts newly ready plugins until fixed point.
func (h *Host) reconcileLocked() {
recompute:
	// Step 1: Resolve superseding winners among desired plugins (descending enableSeq wins)
	h.mu.Lock()
	candidates := make([]*managedEntry, 0, len(h.orderList))
	for _, id := range h.orderList {
		e := h.entries[id]
		e.supersededBy = ""
		if e.desired {
			candidates = append(candidates, e)
		}
	}
	slices.SortFunc(candidates, func(a, b *managedEntry) int {
		if a.enableSeq > b.enableSeq {
			return -1
		}
		if a.enableSeq < b.enableSeq {
			return 1
		}
		return b.order - a.order
	})

	claimedBy := make(map[string]string)
	for _, e := range candidates {
		winner := ""
		for _, svc := range e.desc.Provides {
			if owner, taken := claimedBy[svc]; taken {
				winner = owner
				break
			}
		}
		if winner != "" {
			e.supersededBy = winner
			continue
		}
		for _, svc := range e.desc.Provides {
			claimedBy[svc] = e.desc.ID
		}
	}
	h.mu.Unlock()

	// Step 2: Fixed-point loop — first unwind any scopes that must stop or whose injected service epoch changed,
	// then mount ready plugins whose `Inject` dependencies are all active.
	for pass := 0; pass < len(h.orderList)*2+4; pass++ {
		var toStop []*Scope
		h.mu.Lock()
		for _, id := range h.orderList {
			e := h.entries[id]
			if e.scope == nil {
				continue
			}
			shouldLive := e.desired && e.supersededBy == ""
			if shouldLive {
				for _, dep := range e.desc.Inject {
					svc, ok := h.services[dep]
					if !ok || svc.impl == nil || svc.epoch != e.boundInputs[dep] {
						shouldLive = false
						break
					}
				}
			}
			if !shouldLive {
				toStop = append(toStop, e.scope)
				e.scope = nil
				e.boundInputs = nil
			}
		}
		h.mu.Unlock()

		if len(toStop) > 0 {
			for i := len(toStop) - 1; i >= 0; i-- {
				toStop[i].dispose()
			}
			// Re-check cascading dependents after services are unbound
			continue
		}

		// Try mounting ready plugins in registration order
		mountedAny := false
		for _, id := range h.orderList {
			h.mu.Lock()
			e := h.entries[id]
			if e.scope != nil || !e.desired || e.supersededBy != "" {
				h.mu.Unlock()
				continue
			}
			inputs := make(map[string]uint64, len(e.desc.Inject))
			depsReady := true
			for _, dep := range e.desc.Inject {
				svc, ok := h.services[dep]
				if !ok || svc.impl == nil {
					depsReady = false
					break
				}
				inputs[dep] = svc.epoch
			}
			if !depsReady {
				h.mu.Unlock()
				continue
			}

			scCtx, scCancel := context.WithCancel(h.rootCtx)
			sc := &Scope{
				pluginID: e.desc.ID,
				host:     h,
				ctx:      scCtx,
				cancel:   scCancel,
			}
			e.scope = sc
			e.boundInputs = inputs
			e.lastErr = ""
			applyFn := e.desc.Apply
			h.mu.Unlock()

			if applyFn != nil {
				if err := applyFn(sc); err != nil {
					sc.dispose()
					h.mu.Lock()
					e.scope = nil
					e.boundInputs = nil
					e.lastErr = err.Error()
					// Mark non-desired on fatal Apply failure so superseded fallback can recover!
					if !e.desc.Locked {
						e.desired = false
					}
					h.mu.Unlock()
					goto recompute
				}
			}
			mountedAny = true
		}

		if !mountedAny {
			break
		}
	}
}
