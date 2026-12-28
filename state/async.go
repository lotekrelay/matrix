package state

import "context"

// AsyncState is the reactive snapshot returned by [UseAsync].
type AsyncState[T any] struct {
	Data    T      // Latest resolved value, retained across reloads and errors.
	Err     error  // Error from the most recent load attempt.
	Loading bool   // True while a load goroutine is in flight.
	Reload  func() // Re-runs the loader on demand.
}

// UseAsync runs load on a supervised goroutine whenever deps change or Reload is called.
func UseAsync[T any](c *Ctx, load func(ctx context.Context) (T, error), deps ...any) AsyncState[T] {
	panic("not implemented")
}

// UseStream consumes values from ch on a background goroutine, coalescing bursts to the latest value.
func UseStream[T any](c *Ctx, ch <-chan T, initial T) T {
	panic("not implemented")
}

// UseTransition returns (isPending, startTransition) for scheduling interruptible state updates.
func UseTransition(c *Ctx) (bool, func(func())) {
	panic("not implemented")
}

// UseAsyncTransition spawns unmount-cancelled async actions while tracking pending state.
func UseAsyncTransition(c *Ctx) (bool, func(func(context.Context))) {
	panic("not implemented")
}

// UseDeferredValue returns a lagging copy of value updated on the transition lane.
func UseDeferredValue[T any](c *Ctx, value T, initial ...T) T {
	panic("not implemented")
}

// UseActionState serializes async action payloads sequentially and returns (state, dispatch, isPending).
func UseActionState[S, P any](c *Ctx, action func(ctx context.Context, prev S, payload P) S, initial S) (S, func(P), bool) {
	panic("not implemented")
}

// UseOptimistic overlays in-flight optimistic updates onto passthrough until their enclosing action commits.
func UseOptimistic[T, A any](c *Ctx, passthrough T, reducer func(current T, optimistic A) T) (T, func(A)) {
	panic("not implemented")
}
