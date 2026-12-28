package state

import "github.com/lotekrelay/matrix/internal/fiber"

// UseState declares a state variable, and returns its value and a function to set it. Setting it to an equal value, as
// [On] compares them, does not render the component again.
func UseState[T any](c *Ctx, initial T) (value T, set func(next T)) {
	return fiber.UseState(c.r, initial)
}

// UseStateFunc is [UseState] with a function that makes the initial value. It is called only once, when the component
// mounts.
func UseStateFunc[T any](c *Ctx, initial func() T) (value T, set func(next T)) {
	return fiber.UseStateFunc(c.r, initial)
}

// UseReducer declares a state variable that changes by actions. The pure function reduce makes the next value out of
// the latest one, so several actions sent at once build on each other.
func UseReducer[S, A any](c *Ctx, reduce func(prev S, action A) S, initial S) (value S, dispatch func(action A)) {
	return fiber.UseReducer(c.r, reduce, initial)
}

// Replace is a reducer whose action is the next value.
func Replace[T any](_, next T) T {
	return next
}

// UseMemo returns the result of compute, and calls it again only when deps have changed.
func UseMemo[T any](c *Ctx, compute func() T, deps Deps) T {
	return fiber.UseMemo(c.r, compute, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseCallback returns fn as it was when deps last changed, so that it stays the same function until then.
func UseCallback[F any](c *Ctx, fn F, deps Deps) F {
	return fiber.UseMemo(c.r, func() F { return fn }, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseEffect runs effect once the frame is on the screen. Its [Cleanup] is called before it runs again and when the
// component unmounts.
func UseEffect(c *Ctx, effect func() Cleanup, deps Deps) {
	c.r.Effect(fiber.EffectPassive, effect, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseLayoutEffect is [UseEffect] for an effect that runs before the frame is on the screen, when the layout is known
// and refs are attached.
func UseLayoutEffect(c *Ctx, effect func() Cleanup, deps Deps) {
	c.r.Effect(fiber.EffectLayout, effect, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseInsertionEffect is [UseEffect] for an effect that runs before anything on the screen changes, and before refs are
// attached.
func UseInsertionEffect(c *Ctx, effect func() Cleanup, deps Deps) {
	c.r.Effect(fiber.EffectInsertion, effect, fiber.Deps{Kept: deps.mounted, Values: deps.values})
}

// UseEffectEvent returns fn in a form that effects can call without depending on it: it always sees the latest props
// and state. It is only for effects, and does not belong in their [Deps].
func UseEffectEvent[F any](c *Ctx, fn F) F {
	return fiber.UseEffectEvent(c.r, fn)
}

// UseID returns an ID that no other call has, and that stays the same as long as the component is mounted.
func UseID(c *Ctx) string {
	return fiber.UseID(c.r)
}

// UseDebugValue labels a custom hook with value wherever the component is inspected.
func UseDebugValue(c *Ctx, value any) {
	c.r.AddDebugValue(value)
}
