// Package usable lets internal packages construct [state.Usable] sources outside package state.
package usable

import (
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/state"
)

// Func builds a [state.Usable] source whose value is computed by read using
// [fiber.Render.Context], [fiber.Render.Subscribe], [fiber.Render.Suspend],
// [fiber.Render.Throw], or [fiber.Render.Root].
func Func[T any](read func(r *fiber.Render) T) state.Usable[T] {
	return Source(fiber.SourceFunc[T](read))
}

// Source adapts a [fiber.Source] into a [state.Usable].
// The embedded nil [state.Usable] satisfies the sealed interface; package state
// checks for [fiber.Source] first, so the unexported seal method is never called.
func Source[T any](source fiber.Source[T]) state.Usable[T] {
	return struct {
		state.Usable[T]
		fiber.Source[T]
	}{Source: source}
}

// Render returns the [fiber.Render] associated with c.
func Render(c *state.Ctx) *fiber.Render { return state.Use(c, render) }

var render = Func(func(r *fiber.Render) *fiber.Render { return r })

// Read evaluates source in render r via [state.Use].
func Read[T any](r *fiber.Render, source state.Usable[T]) T {
	return state.Use(r.Ctx().(*state.Ctx), source)
}
