package state

import (
	"context"

	"github.com/lotekrelay/matrix/internal/fiber"
)

// Resource represents an asynchronous value that can be loaded, reloaded, or updated over time.
//
// Reading a Resource directly with [Use] suspends until a value is available. Reading [Resource.Result] never suspends
// and exposes the current load status:
//
//	user := state.Use(c, resource)          // suspends to the nearest Suspense fallback until ready
//	load := state.Use(c, resource.Result()) // returns Result[User] immediately
type Resource[T any] struct {
	r *fiber.Resource[T]
}

// Result is a snapshot of a [Resource]'s state.
type Result[T any] struct {
	Value   T     // Latest loaded value; retained during reloads and after subsequent errors.
	Err     error // Error from the most recent load attempt.
	Pending bool  // True while a load or stream is in progress.
}

// NewResource starts load in a new goroutine and returns a [Resource] for its result.
//
// Do not call NewResource directly during render, because each render would restart the load. Use [UseResource] inside
// a component or [Cache] for keyed resources.
func NewResource[T any](ctx context.Context, load func(ctx context.Context) (T, error)) *Resource[T] {
	return &Resource[T]{fiber.NewResource(ctx, load)}
}

// NewStream starts run in a new goroutine and returns a [Resource] whose value updates each time run calls emit.
// Multiple emissions within the same frame coalesce to the latest value, so incremental streams should emit the full
// accumulated state.
func NewStream[T any](ctx context.Context, run func(ctx context.Context, emit func(value T)) error) *Resource[T] {
	return &Resource[T]{fiber.NewStream(ctx, run)}
}

// UseResource returns a component-owned [Resource] backed by load. When deps change, it cancels the previous context
// and starts a new Resource without a value. The context is also canceled on unmount.
//
// Read the resource via [Resource.Result] in the owning component, or pass it to a child component to read with [Use].
// Calling [Use] directly in the component that created the resource does not work: suspending before mount discards
// component state and restarts the load on every attempt.
func UseResource[T any](c *Ctx, load func(ctx context.Context) (T, error), deps Deps) *Resource[T] {
	r := fiber.UseResource(c.r, load, fiber.Deps{Kept: deps.mounted, Values: deps.values})
	return fiber.Shell(r, func(r *fiber.Resource[T]) *Resource[T] { return &Resource[T]{r} })
}

// UseStream is like [UseResource], but starts a streaming resource via [NewStream].
func UseStream[T any](c *Ctx, run func(ctx context.Context, emit func(value T)) error, deps Deps) *Resource[T] {
	r := fiber.UseStream(c.r, run, fiber.Deps{Kept: deps.mounted, Values: deps.values})
	return fiber.Shell(r, func(r *fiber.Resource[T]) *Resource[T] { return &Resource[T]{r} })
}

// Result returns a [Usable] snapshot of r's current value, error, and pending status.
func (r *Resource[T]) Result() Usable[Result[T]] {
	result := fiber.Map(r.r.Result(), func(all fiber.Result[T]) Result[T] { return Result[T](all) })
	return struct {
		Usable[Result[T]]
		fiber.Source[Result[T]]
	}{Source: result}
}

// Peek returns r's current [Result] without subscribing to updates, for use in event handlers.
func (r *Resource[T]) Peek() Result[T] {
	return Result[T](r.r.Peek())
}

// Wait blocks until r finishes loading or ctx is canceled, returning the value or error. It is intended for background
// goroutines, not component renders.
func (r *Resource[T]) Wait(ctx context.Context) (T, error) {
	return r.r.Wait(ctx)
}

// Reload re-runs the loader while retaining the previous value until the new load completes.
func (r *Resource[T]) Reload() {
	r.r.Reload()
}

func (r *Resource[T]) use(c *Ctx) T {
	return r.r.Read(c.r)
}

// Cache maps keys to shared [Resource] instances so components requesting the same key load it once.
//
//	var users = state.NewCache(loadUser)
//
//	user := state.Use(c, users.Get(id))
type Cache[K comparable, T any] struct {
	c *fiber.Cache[K, T]
}

// NewCache returns a [Cache] that invokes load on demand for each key. The loader's context is canceled when its entry
// is evicted.
func NewCache[K comparable, T any](load func(ctx context.Context, key K) (T, error)) *Cache[K, T] {
	return &Cache[K, T]{fiber.NewCache(load)}
}

// Get returns the [Resource] for key, starting its loader if not already cached. Call Get ahead of time to prefetch.
func (h *Cache[K, T]) Get(key K) *Resource[T] {
	return fiber.Shell(h.c.Get(key), func(r *fiber.Resource[T]) *Resource[T] { return &Resource[T]{r} })
}

// Invalidate reloads the entries for keys. Entries with no active subscribers are evicted instead.
func (h *Cache[K, T]) Invalidate(keys ...K) {
	h.c.Invalidate(keys...)
}

// Clear invalidates all entries in the cache.
func (h *Cache[K, T]) Clear() {
	h.c.Clear()
}
