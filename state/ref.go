package state

import "github.com/lotekrelay/matrix/internal/fiber"

// Ref receives a mounted element or imperative handle. [*RefObject] stores the handle in a field; [RefFunc] invokes a
// callback.
type Ref[T any] interface {
	// Attach receives handle on mount and returns a [Cleanup] invoked on unmount. If a subsequent render passes a
	// different Ref, the previous Ref's Cleanup runs before the new Ref's Attach.
	Attach(handle T) Cleanup
}

// RefObject holds a mutable value that persists across renders without triggering re-renders. When used as a [Ref],
// Current holds the mounted handle while attached and the zero value otherwise.
type RefObject[T any] struct {
	Current T
	holder  fiber.Holder
}

// UseRef allocates a [RefObject] initialized to initial and preserves it across renders.
func UseRef[T any](c *Ctx, initial T) *RefObject[T] {
	return fiber.UseOnce(c.r, func() *RefObject[T] { return &RefObject[T]{Current: initial} })
}

// Attach stores handle in r.Current and returns a [Cleanup] that clears it.
func (r *RefObject[T]) Attach(handle T) Cleanup {
	return fiber.Hold(&r.holder, &r.Current, handle)
}

// RefFunc adapts a function to implement [Ref]. Creating a new closure during render produces a distinct Ref on every
// render unless memoized with [UseCallback].
type RefFunc[T any] func(handle T) Cleanup

// Attach invokes f with handle.
func (f RefFunc[T]) Attach(handle T) Cleanup {
	return f(handle)
}

// JoinRefs returns a [Ref] that attaches and cleans up every ref in refs. The returned Ref preserves identity as long
// as the elements of refs remain unchanged.
func JoinRefs[T any](refs ...Ref[T]) Ref[T] {
	return fiber.JoinRefs[T](refs)
}

// UseImperativeHandle attaches the value returned by create to ref instead of the underlying element, recreating it
// whenever deps change.
func UseImperativeHandle[T any](c *Ctx, ref Ref[T], create func() T, deps Deps) {
	fiber.UseHandle(c.r, ref, create, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}
