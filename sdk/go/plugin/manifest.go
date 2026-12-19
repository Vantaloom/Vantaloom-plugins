// Package plugin implements Vantaloom v3's Cordis-isomorphic Go plugin host & scoped lifecycle engine.
//
// Core invariants (matching frontend `packages/workbench-kernel/src/plugin-manager.ts`):
//  1. Service Superseding & Rollback: Only one active plugin provides a given service ID at a time.
//     Enabling a newer plugin that `Provides` the same service automatically suspends the previous provider
//     (even if the previous provider is `Locked: true`!) and marks `SupersededBy`. Disabling the newer
//     plugin automatically restores the previous provider!
//  2. Dependency Injection Reactivity (`Inject`): A plugin's `Apply` runs only when all injected services
//     are provided. Whenever an injected service changes provider or disappears, dependent plugins cleanly
//     unwind their effects in reverse (LIFO) order and re-mount once dependencies are satisfied again.
//  3. Zero Residual Leaks: Every goroutine, service, event subscription, seam wrapper, and contribution
//     registered on a plugin's `*Scope` is bound to a cancellable `context.Context` and LIFO cleanup stack.
package plugin

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
)

var (
	ErrUnknownPlugin       = errors.New("plugin: descriptor not registered")
	ErrDuplicatePluginID   = errors.New("plugin: duplicate plugin id")
	ErrPluginLocked        = errors.New("plugin: locked plugin cannot be disabled directly (only superseded)")
	ErrServiceNotProvided  = errors.New("plugin: requested service is not currently active")
	ErrServiceTypeMismatch = errors.New("plugin: service implementation does not match requested type")
)

// Category classifies full-stack plugins (aligned with kernel.v1.PluginCategory).
type Category string

const (
	CategoryCore    Category = "core"
	CategoryBuiltin Category = "builtin"
	CategoryMarket  Category = "market"
)

// Descriptor declares a Go plugin's static metadata, dependency graph, and activation entry point.
type Descriptor struct {
	ID               string
	Name             string
	Summary          string
	Description      string
	Version          string
	Category         Category
	Locked           bool
	DefaultEnabled   bool
	ActivationEvents []string
	Inject           []string
	Provides         []string
	Apply            func(scope *Scope) error
}

// Snapshot captures the observable state of a managed plugin.
type Snapshot struct {
	ID           string
	Name         string
	Version      string
	Category     Category
	Locked       bool
	Enabled      bool
	Active       bool
	SupersededBy string
	Provides     []string
	Inject       []string
	LastError    string
}

type cleanupEntry struct {
	label string
	fn    func()
}

// Scope is the isolated execution handle passed to a plugin's Apply function.
// All side effects registered on Scope unwind in strict LIFO order when the plugin deactivates.
type Scope struct {
	pluginID string
	host     *Host
	ctx      context.Context
	cancel   context.CancelFunc

	mu       sync.Mutex
	disposed bool
	cleanups []cleanupEntry
}

func (s *Scope) PluginID() string {
	return s.pluginID
}

// Context returns a context cancelled immediately when this plugin scope unwinds.
func (s *Scope) Context() context.Context {
	return s.ctx
}

// OnDispose is a convenience wrapper around Effect("dispose", cleanup).
func (s *Scope) OnDispose(cleanup func()) {
	s.Effect("dispose", cleanup)
}

// Effect registers a cleanup closure executed in LIFO order when the plugin scope unwinds.
func (s *Scope) Effect(label string, cleanup func()) {
	if cleanup == nil {
		return
	}
	s.mu.Lock()
	if s.disposed {
		s.mu.Unlock()
		cleanup()
		return
	}
	s.cleanups = append(s.cleanups, cleanupEntry{label: label, fn: cleanup})
	s.mu.Unlock()
}

// Go spawns a background goroutine tied to Scope.Context() and waits for its exit during Scope teardown.
func (s *Scope) Go(label string, fn func(ctx context.Context)) {
	done := make(chan struct{})
	s.mu.Lock()
	if s.disposed {
		s.mu.Unlock()
		return
	}
	s.cleanups = append(s.cleanups, cleanupEntry{
		label: "goroutine:" + label,
		fn: func() {
			<-done
		},
	})
	s.mu.Unlock()

	go func() {
		defer close(done)
		fn(s.ctx)
	}()
}

// Provide registers a concrete service implementation owned by this plugin scope.
func (s *Scope) Provide(serviceID string, impl any) {
	s.host.bindServiceInstance(s.pluginID, serviceID, impl)
	s.Effect("service:"+serviceID, func() {
		s.host.unbindServiceInstance(s.pluginID, serviceID)
	})
}

// Publish emits an event onto the host's in-memory event bus.
func (s *Scope) Publish(topic string, event any) {
	s.host.Publish(topic, event)
}

// Subscribe listens to topic events for the lifetime of this plugin scope.
func (s *Scope) Subscribe(topic string, handler func(event any)) {
	unsub := s.host.Subscribe(topic, handler)
	s.Effect("event:"+topic, unsub)
}

// Service retrieves an active service by ID from the Scope's Host.
func (s *Scope) Service(serviceID string) (any, error) {
	return s.host.Service(serviceID)
}

// UseService retrieves a strongly-typed service from Scope, returning an error if missing or mistyped.
func UseService[T any](s *Scope, serviceID string) (T, error) {
	var zero T
	raw, err := s.Service(serviceID)
	if err != nil {
		return zero, err
	}
	typed, ok := raw.(T)
	if !ok {
		return zero, fmt.Errorf("%w: service %q has type %T", ErrServiceTypeMismatch, serviceID, raw)
	}
	return typed, nil
}

func (s *Scope) dispose() {
	s.mu.Lock()
	if s.disposed {
		s.mu.Unlock()
		return
	}
	s.disposed = true
	cleanups := slices.Clone(s.cleanups)
	s.cleanups = nil
	s.mu.Unlock()

	// Cancel context FIRST so background goroutines wake up before LIFO cleanup waits on them!
	s.cancel()
	for i := len(cleanups) - 1; i >= 0; i-- {
		cleanups[i].fn()
	}
}
