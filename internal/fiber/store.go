package fiber

import (
	"slices"
	"sync"
)

// listeners are functions to call when something has changed, in the order in which they came.
type listeners struct {
	mu   sync.Mutex
	last uint64
	all  []listener
}

type listener struct {
	id uint64
	fn func()
}

// add adds fn until remove is called.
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

// tell calls all of them.
func (l *listeners) tell() {
	l.mu.Lock()
	all := l.all // It is never written to again.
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

// Store is behind state.Store.
type Store[T any] struct {
	writing sync.Mutex // Held for all of an update, so that no other comes in between.
	mu      sync.RWMutex
	value   T
	changes listeners
}

// NewStore returns a store that holds initial.
func NewStore[T any](initial T) *Store[T] { return &Store[T]{value: initial} }

// Get returns the value.
func (s *Store[T]) Get() T {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.value
}

// Update changes the value to what fn makes of it, and returns that. Nobody is told if it is equal to the one before.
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

// Subscribe has onChange called after every change.
func (s *Store[T]) Subscribe(onChange func()) (stop func()) { return s.changes.add(onChange) }

// Read implements [Source].
func (s *Store[T]) Read(r *Render) T {
	value := s.Get()
	r.Subscribe(Subscription{
		Key: s, Start: s.Subscribe, Urgent: true, Changed: func() bool { return !Equal(value, s.Get()) },
	})
	return value
}

// Binding returns a source for the value as a binding.
func (s *Store[T]) Binding() Source[Binding[T]] {
	return SourceFunc[Binding[T]](func(r *Render) Binding[T] {
		return Binding[T]{value: s.Read(r), change: s.Update}
	})
}

// External returns the source that state.External does.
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
