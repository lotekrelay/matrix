// Package usable makes sources for state.Use in packages other than state.
package usable

import (
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/state"
)

// Func returns a source whose value read finds with the methods of r: [fiber.Render.Context], [fiber.Render.Subscribe],
// [fiber.Render.Suspend], [fiber.Render.Throw], and what is behind [fiber.Render.Root].
func Func[T any](read func(r *fiber.Render) T) state.Usable[T] {
	return Source(fiber.SourceFunc[T](read))
}

// Source returns source as a state.Usable. The method of that which seals it is never called, as state looks for that
// of a [fiber.Source] first.
func Source[T any](source fiber.Source[T]) state.Usable[T] {
	return struct {
		state.Usable[T]
		fiber.Source[T]
	}{Source: source}
}

// Render returns the render behind c.
func Render(c *state.Ctx) *fiber.Render { return state.Use(c, render) }

var render = Func(func(r *fiber.Render) *fiber.Render { return r })

// Read returns the value of source for r, which is mostly a peek.
func Read[T any](r *fiber.Render, source state.Usable[T]) T {
	return state.Use(r.Ctx().(*state.Ctx), source)
}
