package state

import (
	"context"

	"github.com/lotekrelay/matrix/internal/fiber"
)

// Resource is a value that takes time to get: a promise, which can also be loaded again or deliver more than once.
//
// To [Use] it waits for the value. To use its [Resource.Result] does not wait, and tells how far it is:
//
//	user := state.Use(c, resource)          // a User; until there is one, the nearest Suspense shows its fallback
//	load := state.Use(c, resource.Result()) // a Result[User], at any time
type Resource[T any] struct {
	r *fiber.Resource[T]
}

// Result is what there is of a [Resource] at one time.
type Result[T any] struct {
	Value   T     // Latest value. It stays while another one is loading, and when that fails.
	Err     error // Error of the latest attempt.
	Pending bool  // There is more to come.
}

// NewResource returns the value that load is going to return. It is called on a goroutine of its own.
//
// Do not call NewResource while rendering, as every render would load the value again. In a component there is
// [UseResource], and for a value that depends on a key there is a [Cache].
func NewResource[T any](ctx context.Context, load func(ctx context.Context) (T, error)) *Resource[T] {
	return &Resource[T]{fiber.NewResource(ctx, load)}
}

// NewStream is [NewResource] for a value that keeps changing: it is replaced whenever run calls emit. Values that come
// within one frame replace each other before they show, so to append to a text, emit all of it.
func NewStream[T any](ctx context.Context, run func(ctx context.Context, emit func(value T)) error) *Resource[T] {
	return &Resource[T]{fiber.NewStream(ctx, run)}
}

// UseResource returns a [NewResource] that this component keeps. When deps have changed it returns another one, which
// starts without a value, and the context of the old one ends, as it does on unmount.
//
// Read its [Resource.Result] here, or pass it to a component below that uses it. To use it here does not work: a
// component that suspends before it has mounted remembers nothing, and would start over each time.
func UseResource[T any](c *Ctx, load func(ctx context.Context) (T, error), deps Deps) *Resource[T] {
	r := fiber.UseResource(c.r, load, fiber.Deps{Kept: deps.mounted, Values: deps.values})
	return fiber.Shell(r, func(r *fiber.Resource[T]) *Resource[T] { return &Resource[T]{r} })
}

// UseStream is [UseResource] for a [NewStream].
func UseStream[T any](c *Ctx, run func(ctx context.Context, emit func(value T)) error, deps Deps) *Resource[T] {
	r := fiber.UseStream(c.r, run, fiber.Deps{Kept: deps.mounted, Values: deps.values})
	return fiber.Shell(r, func(r *fiber.Resource[T]) *Resource[T] { return &Resource[T]{r} })
}

// Result returns what there is of r, for [Use].
func (r *Resource[T]) Result() Usable[Result[T]] {
	result := fiber.Map(r.r.Result(), func(all fiber.Result[T]) Result[T] { return Result[T](all) })
	return struct {
		Usable[Result[T]]
		fiber.Source[Result[T]]
	}{Source: result}
}

// Peek returns what there is of r right now, for event handlers.
func (r *Resource[T]) Peek() Result[T] {
	return Result[T](r.r.Peek())
}

// Wait waits for r, and returns its value or its error, or that of ctx. It is for goroutines.
func (r *Resource[T]) Wait(ctx context.Context) (T, error) {
	return r.r.Wait(ctx)
}

// Reload loads the value again. Until then the old one stays.
func (r *Resource[T]) Reload() {
	r.r.Reload()
}

func (r *Resource[T]) use(c *Ctx) T {
	return r.r.Read(c.r)
}

// Cache has a [Resource] for every key, so that components which need the same thing load it once.
//
//	var users = state.NewCache(loadUser)
//
//	user := state.Use(c, users.Get(id))
type Cache[K comparable, T any] struct {
	c *fiber.Cache[K, T]
}

// NewCache returns a cache that calls load for each key it is asked for. The context of the call ends when the entry is
// dropped.
func NewCache[K comparable, T any](load func(ctx context.Context, key K) (T, error)) *Cache[K, T] {
	return &Cache[K, T]{fiber.NewCache(load)}
}

// Get returns the resource for key, which starts loading if there was none. Call it early to load something ahead of
// time.
func (h *Cache[K, T]) Get(key K) *Resource[T] {
	return fiber.Shell(h.c.Get(key), func(r *fiber.Resource[T]) *Resource[T] { return &Resource[T]{r} })
}

// Invalidate loads the entries for keys again. Those that no component uses are dropped.
func (h *Cache[K, T]) Invalidate(keys ...K) {
	h.c.Invalidate(keys...)
}

// Clear invalidates all entries.
func (h *Cache[K, T]) Clear() {
	h.c.Clear()
}
