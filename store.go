package matrix

import "sync"

// Store holds a goroutine-safe state snapshot and notifies subscribed components whenever it
// changes, allowing shared application state to live outside the component tree.
type Store[T any] struct {
	mu   sync.RWMutex
	val  T
	subs subList[func()]
}

// NewStore creates a [*Store] initialized with initial.
func NewStore[T any](initial T) *Store[T] {
	return &Store[T]{val: initial}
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
	s.Update(func(T) T { return v })
}

// Update atomically transforms the current snapshot with fn, stores the result, and wakes subscribers.
func (s *Store[T]) Update(fn func(T) T) T {
	if fn == nil {
		return s.Get()
	}
	next, fns := func() (T, []func()) {
		s.mu.Lock()
		defer s.mu.Unlock()
		next := fn(s.val)
		if identicalState(s.val, next) {
			return next, nil
		}
		s.val = next
		return next, s.subs.clone()
	}()
	for _, sub := range fns {
		sub()
	}
	return next
}

// Subscribe registers fn to run whenever the store updates and returns an idempotent unsubscribe [Cleanup].
func (s *Store[T]) Subscribe(fn func()) Cleanup {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	id := s.subs.add(fn)
	s.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.subs.remove(id)
			s.mu.Unlock()
		})
	}
}

// UseStore subscribes the component to store and re-renders whenever its value changes.
func UseStore[T any](c *Ctx, store *Store[T]) T {
	sub := noopSubscribe
	get := func() T { var zero T; return zero }
	if store != nil {
		sub = store.Subscribe
		get = store.Get
	}
	return UseSyncExternalStore(c, sub, get, store)
}

// UseStoreSelect subscribes to a derived slice of store, re-rendering only when the selected value changes.
func UseStoreSelect[T, R any](c *Ctx, store *Store[T], selector func(T) R) R {
	sub := noopSubscribe
	get := func() R { var zero R; return zero }
	if store != nil && selector != nil {
		sub = store.Subscribe
		get = func() R { return selector(store.Get()) }
	}
	return UseSyncExternalStore(c, sub, get, store, selector != nil)
}

func noopSubscribe(func()) Cleanup { return func() {} }
