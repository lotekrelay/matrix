package matrix

import "sync"

// Store holds a goroutine-safe state snapshot and notifies subscribed components whenever it
// changes, allowing shared application state to live outside the component tree.
type Store[T any] struct {
	mu    sync.RWMutex
	val   T
	equal func(a, b T) bool
	subs  subList[func()]
}

// NewStore creates a [*Store] initialized with initial. An optional equal decides whether an
// update changed the value; without one, state identity does.
func NewStore[T any](initial T, equal ...func(a, b T) bool) *Store[T] {
	s := &Store[T]{val: initial}
	if len(equal) > 0 {
		s.equal = equal[0]
	}
	return s
}

// Get returns the current snapshot value.
func (s *Store[T]) Get() T {
	s.mu.RLock()
	v := s.val
	s.mu.RUnlock()
	return v
}

// Set replaces the stored snapshot with v and wakes subscribers if the value changed.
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
		same := false
		if s.equal != nil {
			same = s.equal(s.val, next)
		} else {
			same = identicalState(s.val, next)
		}
		if same {
			return next, nil
		}
		s.val = next
		return next, s.subs.snapshot(nil)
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
	return subscribeLocked(&s.mu, &s.subs, fn)
}

// UseStore subscribes the component to store and re-renders whenever its value changes.
func UseStore[T any](c *Ctx, store *Store[T]) T {
	return UseStoreSelect(c, store, func(v T) T { return v })
}

// UseStoreSelect subscribes to a derived slice of store, re-rendering only when the selected
// value changes. An optional equal decides whether it changed; without one, value equality does.
func UseStoreSelect[T, R any](c *Ctx, store *Store[T], selector func(T) R, equal ...func(a, b R) bool) R {
	sub := func(func()) Cleanup { return func() {} }
	get := func() R { var zero R; return zero }
	if store != nil && selector != nil {
		sub = store.Subscribe
		get = func() R { return selector(store.Get()) }
	}
	var eq func(a, b R) bool
	if len(equal) > 0 {
		eq = equal[0]
	}
	return UseSyncExternalStore(c, sub, get, eq, store, selector != nil)
}
