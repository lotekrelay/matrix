package state

import (
	"context"

	"github.com/lotekrelay/matrix/internal/fiber"
)

// Action is an asynchronous user-triggered operation, such as submitting a form. It runs in its own goroutine as part
// of a transition.
//
// State updates made by an Action commit together once it returns; use [UseOptimistic] or [FlushSync] to display
// intermediate updates earlier. State updates from other goroutines are not grouped into the Action.
//
// An Action's context lives until the program exits rather than the originating component unmounting, so closing a
// dialog does not abort an in-flight save. Any returned error propagates to the nearest ErrorBoundary, like a panic.
type Action = func(ctx context.Context) error

// Start marks state updates inside update as a non-urgent transition. The updated tree renders in the background while
// the current screen stays visible until rendering finishes. Concurrent transitions do not block one another.
type Start func(update func())

// Go runs action in a transition that stays pending until action returns and its state updates commit to the screen.
func (s Start) Go(action Action) {
	s(func() { fiber.Go(action) })
}

// UseTransition returns whether a transition is currently pending and a [Start] function to initiate transitions.
func UseTransition(c *Ctx) (pending bool, start Start) {
	return fiber.UseTransition(c.r)
}

// StartTransition runs a transition not associated with any component. Errors from an [Action] started through it have
// no ErrorBoundary and are treated as uncaught.
var StartTransition Start = func(update func()) {
	fiber.StartTransition(nil, nil, update)
}

// AddTransitionType attaches name to the transition being started so a ViewTransition can select an animation. Call it
// inside the transition's start function; the name is cleared once the transition commits.
func AddTransitionType(name string) {
	fiber.AddTransitionType(name)
}

// FlushSync runs update and commits any resulting state changes synchronously before returning, ensuring refs and
// layout are up to date. When called during render or inside effects, it invokes update without flushing.
func FlushSync(update func()) {
	fiber.FlushSync(update)
}

// UseDeferredValue returns value, keeping the previous value while rendering with the new value is slow or suspends on
// a [Resource].
func UseDeferredValue[T any](c *Ctx, value T) T {
	return fiber.UseDeferredValue(c.r, value, value, false)
}

// UseDeferredValueFrom is like [UseDeferredValue], but returns initial on the first render and defers the initial value
// as well.
func UseDeferredValueFrom[T any](c *Ctx, value, initial T) T {
	return fiber.UseDeferredValue(c.r, value, initial, true)
}

// Dispatch sends payload to a [UseActionState] action. When called inside a transition, the transition remains pending
// until the action completes.
type Dispatch[P any] func(payload P)

// Run invokes d with payload and blocks until the action completes, adapting d for callers expecting an [Action] (such
// as a form). Errors are returned to the caller instead of propagating to an ErrorBoundary.
func (d Dispatch[P]) Run(ctx context.Context, payload P) error {
	return fiber.Watch(ctx, func() { d(payload) })
}

// UseActionState manages state updated by an asynchronous action. Each dispatch runs action sequentially as an
// [Action], passing the previous result to the next run. If a run returns an error, queued runs are dropped.
func UseActionState[S, P any](c *Ctx, action func(ctx context.Context, prev S, payload P) (S, error), initial S) (value S, dispatch Dispatch[P], pending bool) {
	return fiber.UseActionState(c.r, action, initial)
}

// UseOptimistic returns an optimistic view of value while a transition is in flight. Calling apply inside a transition
// overlays change onto value via reduce until the transition commits; if the transition fails, the display reverts to
// value. Pass [Replace] as reduce when change replaces the entire value.
func UseOptimistic[T, A any](c *Ctx, value T, reduce func(current T, change A) T) (optimistic T, apply func(change A)) {
	return fiber.UseOptimistic(c.r, value, reduce)
}
