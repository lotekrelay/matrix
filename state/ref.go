package state

import "github.com/lotekrelay/matrix/internal/fiber"

// Ref is anything that wants hold of what is mounted. A [*RefObject] keeps it, and a [RefFunc] is called with it.
type Ref[T any] interface {
	// Attach is called with the handle on mount, and its Cleanup on unmount. When a later render passes another
	// Ref, the Cleanup of the old one is called and the new one is attached.
	Attach(handle T) Cleanup
}

// RefObject is a variable that outlives renders and does not cause any. As a [Ref] it holds the handle while that is
// mounted, and the zero value otherwise.
type RefObject[T any] struct {
	Current T // The value.
	holder  fiber.Holder
}

// UseRef declares a [RefObject] that starts at initial.
func UseRef[T any](c *Ctx, initial T) *RefObject[T] {
	return fiber.UseOnce(c.r, func() *RefObject[T] { return &RefObject[T]{Current: initial} })
}

// Attach puts handle into Current until its Cleanup is called.
func (r *RefObject[T]) Attach(handle T) Cleanup {
	return fiber.Hold(&r.holder, &r.Current, handle)
}

// RefFunc is a function as a [Ref]. One that is made while rendering is another Ref every time, unless [UseCallback]
// keeps it.
type RefFunc[T any] func(handle T) Cleanup

// Attach calls f.
func (f RefFunc[T]) Attach(handle T) Cleanup {
	return f(handle)
}

// JoinRefs returns a [Ref] that attaches to all of refs, for a component that wants hold of something its caller wants
// hold of as well. It is the same Ref as long as refs are.
func JoinRefs[T any](refs ...Ref[T]) Ref[T] {
	return fiber.JoinRefs[T](refs)
}

// UseImperativeHandle attaches ref to what create returns, in place of an element. It is created again when deps have
// changed.
func UseImperativeHandle[T any](c *Ctx, ref Ref[T], create func() T, deps Deps) {
	fiber.UseHandle(c.r, ref, create, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}
