package matrix

import "sync"

// Store holds a goroutine-safe state snapshot and notifies subscribed components whenever it
// changes, allowing shared application state to live outside the component tree with zero boilerplate.
type Store[T any] struct {
	mu   sync.RWMutex
	val  T
	seq  uint64
	subs map[uint64]func()
}

// NewStore creates a [*Store] initialized with initial.
func NewStore[T any](initial T) *Store[T] {
	return &Store[T]{
		val:  initial,
		subs: make(map[uint64]func()),
	}
}

// Get returns the current snapshot value.
func (s *Store[T]) Get() T {
	s.mu.RLock()
	v := s.val
	s.mu.RUnlock()
	return v
}

// Set replaces the stored snapshot with v (skipping notifications if plain-equal) and wakes subscribers.
func (s *Store[T]) Set(v T) {
	s.mu.Lock()
	if identicalState(s.val, v) {
		s.mu.Unlock()
		return
	}
	s.val = v
	fns := s.snapshotSubsLocked()
	s.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// Update atomically transforms the current snapshot with fn, stores the result, and wakes subscribers.
func (s *Store[T]) Update(fn func(T) T) T {
	s.mu.Lock()
	next := fn(s.val)
	if identicalState(s.val, next) {
		s.mu.Unlock()
		return next
	}
	s.val = next
	fns := s.snapshotSubsLocked()
	s.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
	return next
}

// Subscribe registers fn to run whenever the store updates and returns an idempotent unsubscribe [Cleanup].
func (s *Store[T]) Subscribe(fn func()) Cleanup {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	s.seq++
	id := s.seq
	s.subs[id] = fn
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			delete(s.subs, id)
			s.mu.Unlock()
		})
	}
}

func (s *Store[T]) snapshotSubsLocked() []func() {
	if len(s.subs) == 0 {
		return nil
	}
	out := make([]func(), 0, len(s.subs))
	for _, fn := range s.subs {
		out = append(out, fn)
	}
	return out
}

// UseStore subscribes the component to store and re-renders whenever its value changes.
func UseStore[T any](c *Ctx, store *Store[T]) T {
	if store == nil {
		var zero T
		return zero
	}
	return UseSyncExternalStore(c, store.Subscribe, store.Get, store)
}

// UseStoreSelect subscribes to a derived slice of store, re-rendering only when the selected value changes.
func UseStoreSelect[T, R any](c *Ctx, store *Store[T], selector func(T) R) R {
	if store == nil || selector == nil {
		var zero R
		return zero
	}
	return UseSyncExternalStore(c, store.Subscribe, func() R {
		return selector(store.Get())
	}, store)
}
