package state

// Store is a goroutine-safe external state container with change notifications.
type Store[T any] struct{}

// NewStore creates a [Store] initialized to initial with an optional equality comparator.
func NewStore[T any](initial T, equal ...func(a, b T) bool) *Store[T] {
	panic("not implemented")
}

// Get returns the current snapshot stored in s.
func (s *Store[T]) Get() T {
	panic("not implemented")
}

// Set replaces the snapshot in s and notifies subscribers when the value changes.
func (s *Store[T]) Set(v T) {
	panic("not implemented")
}

// Update atomically transforms the snapshot via fn, notifies subscribers if changed, and returns the result.
func (s *Store[T]) Update(fn func(T) T) T {
	panic("not implemented")
}

// Subscribe registers fn to run when s changes and returns an unsubscribe [Cleanup].
func (s *Store[T]) Subscribe(fn func()) Cleanup {
	panic("not implemented")
}

// UseStore subscribes the component to the full snapshot of store.
func UseStore[T any](c *Ctx, store *Store[T]) T {
	panic("not implemented")
}

// UseStoreSelect subscribes the component to selector(store.Get()), re-rendering only when it changes.
func UseStoreSelect[T, R any](c *Ctx, store *Store[T], selector func(T) R, equal ...func(a, b R) bool) R {
	panic("not implemented")
}
