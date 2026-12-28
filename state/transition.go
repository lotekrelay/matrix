package state

import (
	"context"

	"github.com/lotekrelay/matrix/internal/fiber"
)

// Action is work that the user sets off, such as saving a form. It runs on a goroutine of its own, as a transition.
//
// State that it sets shows all at once when it has ended. To show something earlier there are [UseOptimistic] and
// [FlushSync]. State that other goroutines set is not part of it.
//
// Its context ends with the program and not with the component that started it, so that closing a dialog does not cut
// off what it saves. An error that it returns goes to the nearest ErrorBoundary, as a panic does.
type Action = func(ctx context.Context) error

// Start starts a transition: work that gives way to anything urgent. The state that update sets is rendered in the
// background, and what is on the screen stays until that is done. Transitions do not wait for each other.
type Start func(update func())

// Go starts a transition that lasts until action has returned and what it has set is on the screen.
func (s Start) Go(action Action) {
	s(func() { fiber.Go(action) })
}

// UseTransition returns a function to start transitions with, and whether one of them is still going on.
func UseTransition(c *Ctx) (pending bool, start Start) {
	return fiber.UseTransition(c.r)
}

// StartTransition starts a transition that belongs to no component. An [Action] that it starts has no ErrorBoundary
// either, so its error counts as uncaught.
var StartTransition Start = func(update func()) {
	fiber.StartTransition(nil, nil, update)
}

// AddTransitionType names the transition that is being started, for a ViewTransition to choose its animation by. Call it
// inside of the function that starts it. The name is gone once the transition is on the screen.
func AddTransitionType(name string) {
	fiber.AddTransitionType(name)
}

// FlushSync runs update and returns when the state that it sets is on the screen, so that refs and layouts are up to
// date. While rendering and in effects it only runs update.
func FlushSync(update func()) {
	fiber.FlushSync(update)
}

// UseDeferredValue returns value, or the one before as long as rendering with the new one takes time or waits for a
// [Resource].
func UseDeferredValue[T any](c *Ctx, value T) T {
	return fiber.UseDeferredValue(c.r, value, value, false)
}

// UseDeferredValueFrom is [UseDeferredValue] that returns initial at first, and defers the first value as well.
func UseDeferredValueFrom[T any](c *Ctx, value, initial T) T {
	return fiber.UseDeferredValue(c.r, value, initial, true)
}

// Dispatch sends a payload to the action of a [UseActionState]. In a transition the run is part of it, so the
// transition lasts until the run has ended.
type Dispatch[P any] func(payload P)

// Run is d for where an [Action] is wanted, such as in a form: it returns when the run has ended. Its error goes to the
// caller and not to the ErrorBoundary.
func (d Dispatch[P]) Run(ctx context.Context, payload P) error {
	return fiber.Watch(ctx, func() { d(payload) })
}

// UseActionState declares a state variable that changes by an action with side effects. Every dispatch runs action as an
// [Action], on the value that the run before has returned, and one after the other. An error drops the runs that wait.
func UseActionState[S, P any](c *Ctx, action func(ctx context.Context, prev S, payload P) (S, error), initial S) (value S, dispatch Dispatch[P], pending bool) {
	return fiber.UseActionState(c.r, action, initial)
}

// UseOptimistic returns value with changes that are expected to come true. Call apply in a transition: reduce lays the
// change over value, whatever that becomes in the meantime, until the transition is on the screen. If it fails, value
// shows as it is. [Replace] is the reduce for a change that is the whole value.
func UseOptimistic[T, A any](c *Ctx, value T, reduce func(current T, change A) T) (optimistic T, apply func(change A)) {
	return fiber.UseOptimistic(c.r, value, reduce)
}
