package state

import "github.com/lotekrelay/matrix/internal/fiber"

// Usable is anything a component can read with [Use]. A [Context], a [Store] and a [Resource] are one, [Select] and
// [External] return one, and other packages have more, such as app.Theme and app.Viewport.
type Usable[T any] interface {
	use(*Ctx) T
}

// Use returns the value of source, and renders the component again when it has changed. It is not a hook, so it may be
// called in conditions and loops.
//
// If source is a [Resource] that has no value yet, the component suspends, and the nearest Suspense shows its fallback.
// If the resource has failed, its error goes to the nearest ErrorBoundary.
func Use[T any](c *Ctx, source Usable[T]) T {
	return fiber.Read(c.r, source, Usable[T].use)
}

// Select returns what selector makes of source. A component that uses it renders again only when that has changed.
func Select[T, R any](source Usable[T], selector func(value T) R) Usable[R] {
	return struct {
		Usable[R]
		fiber.Source[R]
	}{Source: fiber.Select(source, Usable[T].use, selector)}
}

// External returns a source for a store that Matrix does not know. The function subscribe has onChange called after
// every change, and snapshot returns the same value until there is one. A change renders at once, even in a transition.
//
// Every call makes another source. Call it outside of components, or keep the result with [UseMemo].
func External[T any](subscribe func(onChange func()) Cleanup, snapshot func() T) Usable[T] {
	return struct {
		Usable[T]
		fiber.Source[T]
	}{Source: fiber.External(subscribe, snapshot)}
}

// Context passes a value to all components below, without props in between. Set it with element.Provide.
type Context[T any] struct {
	c fiber.Context[T]
}

// NewContext returns a context that has the value initial wherever none is provided.
func NewContext[T any](initial T) *Context[T] {
	x := new(Context[T])
	x.c = fiber.Context[T]{ID: x, Initial: initial}
	return x
}

func (x *Context[T]) use(c *Ctx) T {
	return x.c.Read(c.r)
}

// Store is state outside of the tree, for any number of components and goroutines. A change renders at once, even in a
// transition, so that no two components show different values.
type Store[T any] struct {
	s *fiber.Store[T]
}

// NewStore returns a store that holds initial.
func NewStore[T any](initial T) *Store[T] {
	return &Store[T]{fiber.NewStore(initial)}
}

// Get returns the value.
func (s *Store[T]) Get() T {
	return s.s.Get()
}

// Set changes the value to next.
func (s *Store[T]) Set(next T) {
	s.s.Update(func(T) T { return next })
}

// Update changes the value to what fn makes of it, and returns that. No other change comes in between.
func (s *Store[T]) Update(fn func(prev T) T) T {
	return s.s.Update(fn)
}

// Subscribe has onChange called after every change.
func (s *Store[T]) Subscribe(onChange func()) Cleanup {
	return s.s.Subscribe(onChange)
}

// Binding returns the value as a [Binding], for a component to pass on: state.Use(c, settings.Binding()).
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
