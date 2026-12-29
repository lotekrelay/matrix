package fiber

import (
	"slices"
	"sync"
)

// listeners maintains a copy-on-write list of callbacks invoked in registration order.
type listeners struct {
	mu   sync.Mutex
	last uint64
	all  []listener
}

type listener struct {
	id uint64
	fn func()
}

// add registers fn and returns a function that removes it.
func (l *listeners) add(fn func()) (remove func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last++
	id := l.last
	l.all = append(slices.Clip(l.all), listener{id, fn})
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.all = slices.DeleteFunc(slices.Clone(l.all), func(o listener) bool { return o.id == id })
	}
}

// tell invokes every registered listener.
func (l *listeners) tell() {
	l.mu.Lock()
	all := l.all // Snapshot slice is immutable due to copy-on-write in add/remove.
	l.mu.Unlock()
	for _, o := range all {
		o.fn()
	}
}

func (l *listeners) empty() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.all) == 0
}

// Store holds a concurrency-safe reactive value and backs state.Store.
type Store[T any] struct {
	writing sync.Mutex // Serializes Update calls without blocking concurrent Get calls.
	mu      sync.RWMutex
	value   T
	changes listeners
}

// NewStore creates a [Store] initialized to initial.
func NewStore[T any](initial T) *Store[T] { return &Store[T]{value: initial} }

// Get returns the store's current value.
func (s *Store[T]) Get() T {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

// Update applies fn to the current value, stores and returns the result, and
// notifies subscribers if the new value differs according to [Equal].
func (s *Store[T]) Update(fn func(prev T) T) T {
	next, changed := s.write(fn)
	if changed {
		s.changes.tell()
	}
	return next
}

func (s *Store[T]) write(fn func(prev T) T) (next T, changed bool) {
	s.writing.Lock()
	defer s.writing.Unlock()
	prev := s.Get()
	next = fn(prev)
	if Equal(prev, next) {
		return next, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value = next
	return next, true
}

// Subscribe registers onChange to run after each value change and returns an unsubscribe function.
func (s *Store[T]) Subscribe(onChange func()) (stop func()) { return s.changes.add(onChange) }

// Read implements [Source].
func (s *Store[T]) Read(r *Render) T {
	value := s.Get()
	r.Subscribe(Subscription{
		Key: s, Start: s.Subscribe, Urgent: true, Changed: func() bool { return !Equal(value, s.Get()) },
	})
	return value
}

// Binding returns a [Source] yielding a two-way [Binding] backed by s.
func (s *Store[T]) Binding() Source[Binding[T]] {
	return SourceFunc[Binding[T]](func(r *Render) Binding[T] {
		return Binding[T]{value: s.Read(r), change: s.Update}
	})
}

// External wraps a custom subscribe/snapshot pair as an urgent [Source], backing state.External.
func External[T any](subscribe func(onChange func()) (stop func()), snapshot func() T) Source[T] {
	return &external[T]{subscribe, snapshot}
}

type external[T any] struct {
	subscribe func(onChange func()) (stop func())
	snapshot  func() T
}

func (e *external[T]) Read(r *Render) T {
	value := e.snapshot()
	r.Subscribe(Subscription{
		Key: e, Start: e.subscribe, Urgent: true, Changed: func() bool { return !Equal(value, e.snapshot()) },
	})
	return value
}
