package state

import "github.com/lotekrelay/matrix/internal/fiber"

// UseState declares a component state variable initialized to initial and returns its current value and setter.
// Setting an equal value (using [On] comparison semantics) skips re-rendering.
func UseState[T any](c *Ctx, initial T) (value T, set func(next T)) {
	return fiber.UseState(c.r, initial)
}

// UseStateFunc is like [UseState], but calls initial lazily once when the component mounts to produce the initial value.
func UseStateFunc[T any](c *Ctx, initial func() T) (value T, set func(next T)) {
	return fiber.UseStateFunc(c.r, initial)
}

// UseReducer declares a state variable updated by dispatching actions through the pure function reduce. Because reduce
// receives the latest state, multiple actions dispatched together compose in order.
func UseReducer[S, A any](c *Ctx, reduce func(prev S, action A) S, initial S) (value S, dispatch func(action A)) {
	return fiber.UseReducer(c.r, reduce, initial)
}

// Replace is a reducer that replaces the previous value with next.
func Replace[T any](_, next T) T {
	return next
}

// UseMemo returns the cached result of compute, recomputing it only when deps change.
func UseMemo[T any](c *Ctx, compute func() T, deps Deps) T {
	return fiber.UseMemo(c.r, compute, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseCallback memoizes fn and returns the same function value until deps change.
func UseCallback[F any](c *Ctx, fn F, deps Deps) F {
	return fiber.UseMemo(c.r, func() F { return fn }, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseEffect schedules effect to run after the frame is painted. Its returned [Cleanup] runs before the next execution
// and when the component unmounts.
func UseEffect(c *Ctx, effect func() Cleanup, deps Deps) {
	c.r.Effect(fiber.EffectPassive, effect, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseLayoutEffect is like [UseEffect], but runs synchronously after layout completes and refs attach, before the frame
// is painted.
func UseLayoutEffect(c *Ctx, effect func() Cleanup, deps Deps) {
	c.r.Effect(fiber.EffectLayout, effect, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseInsertionEffect is like [UseEffect], but runs synchronously before screen mutations and before refs attach.
func UseInsertionEffect(c *Ctx, effect func() Cleanup, deps Deps) {
	c.r.Effect(fiber.EffectInsertion, effect, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseEffectEvent wraps fn so effects can call it without listing it in [Deps]. The returned function always observes
// the latest props and state. Call it only from effects.
func UseEffectEvent[F any](c *Ctx, fn F) F {
	return fiber.UseEffectEvent(c.r, fn)
}

// UseID returns a unique identifier that remains stable for the lifetime of the mounted component.
func UseID(c *Ctx) string {
	return fiber.UseID(c.r)
}

// UseDebugValue attaches a label to a custom hook for component inspection tools.
func UseDebugValue(c *Ctx, value any) {
	c.r.AddDebugValue(value)
}
