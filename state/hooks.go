package state

// UseState allocates a state slot initialized to initial (or lazy[0] on mount) and returns (value, setValue).
func UseState[T any](c *Ctx, initial T, lazy ...func() T) (T, func(T)) {
	panic("not implemented")
}

// UseUpdater allocates a state slot returning a functional updater setter.
func UseUpdater[T any](c *Ctx, initial T, lazy ...func() T) (T, func(func(T) T)) {
	panic("not implemented")
}

// UseReducer manages state transitions via reducer and returns (state, dispatch).
func UseReducer[S, A any](c *Ctx, reducer func(S, A) S, initial S, lazy ...func() S) (S, func(A)) {
	panic("not implemented")
}

// UseRef allocates a persistent [Ref] initialized to initial on mount.
func UseRef[T any](c *Ctx, initial T) *Ref[T] {
	panic("not implemented")
}

// UseMemo caches the result of compute while deps remain equal across renders.
func UseMemo[T any](c *Ctx, compute func() T, deps ...any) T {
	panic("not implemented")
}

// UseCallback memoizes fn while deps remain equal across renders.
func UseCallback[F any](c *Ctx, fn F, deps ...any) F {
	panic("not implemented")
}

// UseEffect schedules a passive post-paint effect whose returned [Cleanup] runs before re-run or unmount.
func UseEffect(c *Ctx, create func() Cleanup, deps ...any) {
	panic("not implemented")
}

// UseLayoutEffect schedules a synchronous commit-phase effect after host mutations and before paint.
func UseLayoutEffect(c *Ctx, create func() Cleanup, deps ...any) {
	panic("not implemented")
}

// UseInsertionEffect schedules a synchronous commit-phase effect before host mutations and layout effects.
func UseInsertionEffect(c *Ctx, create func() Cleanup, deps ...any) {
	panic("not implemented")
}

// UseID returns a unique identifier stable for the component instance's lifetime.
func UseID(c *Ctx) string {
	panic("not implemented")
}

// UseImperativeHandle populates ref.Current in a layout effect and clears it on cleanup.
func UseImperativeHandle[T any](c *Ctx, ref *Ref[T], create func() T, deps ...any) {
	panic("not implemented")
}

// UseSyncExternalStore subscribes tear-safely to an external mutable store.
func UseSyncExternalStore[T any](c *Ctx, subscribe func(onStoreChange func()) Cleanup, getSnapshot func() T, equal func(a, b T) bool, deps ...any) T {
	panic("not implemented")
}

// UseEffectEvent returns a stable function wrapper that always invokes the latest committed fn.
func UseEffectEvent[F any](c *Ctx, fn F) F {
	panic("not implemented")
}
