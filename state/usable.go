package state

import "github.com/lotekrelay/matrix/internal/fiber"

// Usable is a reactive value readable with [Use]. [Context], [Store], and [Resource] implement Usable; [Select] and
// [External] construct derived or external ones; other packages provide additional sources such as app.Theme and
// app.Viewport.
type Usable[T any] interface {
	use(*Ctx) T
}

// Use reads source and subscribes the component to re-render when its value changes. Unlike hooks, Use may be called
// conditionally and inside loops.
//
// If source is an unresolved [Resource], the component suspends and the nearest Suspense boundary renders its fallback.
// If the resource failed, its error propagates to the nearest ErrorBoundary.
func Use[T any](c *Ctx, source Usable[T]) T {
	return fiber.Read(c.r, source, Usable[T].use)
}

// Select derives a [Usable] by applying selector to source. Components reading the result re-render only when the
// selected value changes.
func Select[T, R any](source Usable[T], selector func(value T) R) Usable[R] {
	return struct {
		Usable[R]
		fiber.Source[R]
	}{Source: fiber.Select(source, Usable[T].use, selector)}
}

// External adapts an external store into a [Usable]. subscribe must invoke onChange after each mutation, and snapshot
// must return the same value until a change occurs. Updates render immediately, even during a transition.
//
// Each call allocates a new source. Call External outside components or memoize it with [UseMemo].
func External[T any](subscribe func(onChange func()) Cleanup, snapshot func() T) Usable[T] {
	return struct {
		Usable[T]
		fiber.Source[T]
	}{Source: fiber.External(subscribe, snapshot)}
}

// Context propagates a value down the component tree without passing props explicitly. Provide values with
// element.Provide.
type Context[T any] struct {
	c fiber.Context[T]
}

// NewContext returns a [Context] whose default value is initial when no ancestor provides one.
func NewContext[T any](initial T) *Context[T] {
	x := new(Context[T])
	x.c = fiber.Context[T]{ID: x, Initial: initial}
	return x
}

func (x *Context[T]) use(c *Ctx) T {
	return x.c.Read(c.r)
}

// Store holds reactive state outside the component tree, shared across components and goroutines. Updates render
// immediately, even during a transition, to prevent tearing between components.
type Store[T any] struct {
	s *fiber.Store[T]
}

// NewStore returns a [Store] initialized to initial.
func NewStore[T any](initial T) *Store[T] {
	return &Store[T]{fiber.NewStore(initial)}
}

// Get returns the current value in the store.
func (s *Store[T]) Get() T {
	return s.s.Get()
}

// Set replaces the store's value with next.
func (s *Store[T]) Set(next T) {
	s.s.Update(func(T) T { return next })
}

// Update atomically replaces the store's value with the result of fn and returns the new value.
func (s *Store[T]) Update(fn func(prev T) T) T {
	return s.s.Update(fn)
}

// Subscribe registers onChange to be called after every store update and returns a [Cleanup] to unsubscribe.
func (s *Store[T]) Subscribe(onChange func()) Cleanup {
	return s.s.Subscribe(onChange)
}

// Binding returns a [Usable] that yields a [Binding] to the store, for example state.Use(c, settings.Binding()).
func (s *Store[T]) Binding() Usable[Binding[T]] {
	binding := fiber.Map(s.s.Binding(), func(b fiber.Binding[T]) Binding[T] { return Binding[T]{b} })
	return struct {
		Usable[Binding[T]]
		fiber.Source[Binding[T]]
	}{Source: binding}
}

func (s *Store[T]) use(c *Ctx) T {
	return s.s.Read(c.r)
}
