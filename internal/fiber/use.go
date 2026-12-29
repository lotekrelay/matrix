package fiber

import (
	"context"
	"reflect"
	"time"
)

// Hook implementations backing package state. Components invoke these through their *Render.

// as type-asserts v to T, returning the zero T when v is nil.
func as[T any](v any) T {
	t, _ := v.(T)
	return t
}

// UseState allocates component state initialized to initial and returns its
// value and setter. Backs state.UseState.
func UseState[T any](r *Render, initial T) (value T, set func(next T)) {
	return UseStateFunc(r, func() T { return initial })
}

// UseStateFunc allocates component state lazily initialized by initial on mount.
// Backs state.UseStateFunc.
func UseStateFunc[T any](r *Render, initial func() T) (value T, set func(next T)) {
	h, mount := r.Hook(HookState)
	if mount {
		q := r.MountState(h, initial(), nil)
		q.dispatcher = func(next T) { q.Dispatch(next) }
	} else {
		r.State(h, nil)
	}
	return as[T](h.State), h.queue.dispatcher.(func(T))
}

type reducerFunc[S, A any] func(prev S, action A) S

// Reduce implements [Reducer].
func (f reducerFunc[S, A]) Reduce(prev, action any) any { return f(as[S](prev), as[A](action)) }

// UseReducer allocates component state updated through reduce and returns its
// value and dispatch function. Backs state.UseReducer.
func UseReducer[S, A any](r *Render, reduce func(prev S, action A) S, initial S) (value S, dispatch func(action A)) {
	h, mount := r.Hook(HookState)
	if mount {
		q := r.MountState(h, initial, reducerFunc[S, A](reduce))
		q.dispatcher = func(action A) { q.Dispatch(action) }
	} else {
		r.State(h, reducerFunc[S, A](reduce))
	}
	return as[S](h.State), h.queue.dispatcher.(func(A))
}

type memo[T any] struct {
	value T
	deps  Deps
}

// UseMemo caches the result of compute across renders while deps are unchanged.
// Backs state.UseMemo.
func UseMemo[T any](r *Render, compute func() T, deps Deps) T {
	h, mount := r.Hook(HookMemo)
	if !mount {
		if m := h.State.(*memo[T]); m.deps.Same(deps) {
			return m.value
		}
	}
	m := &memo[T]{deps: deps}
	h.State = m
	m.value = compute()
	return m.value
}

// UseOnce calls create once on mount and returns the stored value on subsequent renders.
func UseOnce[T any](r *Render, create func() T) T {
	h, mount := r.Hook(HookMemo)
	if mount {
		m := new(memo[T])
		h.State = m
		m.value = create()
	}
	return h.State.(*memo[T]).value
}

// UseEffectEvent returns a stable function wrapper that always invokes the
// latest fn. Backs state.UseEffectEvent.
func UseEffectEvent[F any](r *Render, fn F) F {
	e, mount := r.Event(fn)
	if mount {
		e.stable = stableFunc[F](e)
	}
	return e.stable.(F)
}

// stableFunc constructs a stable wrapper function delegating to e.Latest().
func stableFunc[F any](e *Event) any {
	t := reflect.TypeFor[F]()
	switch t {
	case reflect.TypeFor[func()]():
		return func() {
			if fn := e.Latest().(func()); fn != nil {
				fn()
			}
		}
	case reflect.TypeFor[func(time.Duration)]():
		return func(d time.Duration) {
			if fn := e.Latest().(func(time.Duration)); fn != nil {
				fn(d)
			}
		}
	}
	if t.Kind() != reflect.Func {
		panic("state: UseEffectEvent needs a function")
	}
	return reflect.MakeFunc(t, func(args []reflect.Value) []reflect.Value {
		fn := reflect.ValueOf(e.Latest())
		switch {
		case fn.IsNil():
			results := make([]reflect.Value, t.NumOut())
			for i := range results {
				results[i] = reflect.Zero(t.Out(i))
			}
			return results
		case t.IsVariadic():
			return fn.CallSlice(args)
		}
		return fn.Call(args)
	}).Interface()
}

// UseID returns a unique ID string stable for the component's mounted lifetime.
// Backs state.UseID.
func UseID(r *Render) string { return UseOnce(r, r.root.NewID) }

// UseHandle attaches the handle returned by create to ref during layout when
// deps change. Backs state.UseImperativeHandle.
func UseHandle[T any](r *Render, ref Ref[T], create func() T, deps Deps) {
	if deps.Kept {
		deps.Values = append(deps.Values[:len(deps.Values):len(deps.Values)], ref)
	}
	r.Effect(EffectLayout, func() func() {
		if ref == nil {
			return nil
		}
		return ref.Attach(create())
	}, deps)
}

// UseTransition returns whether any transition started by start is pending and
// a stable starter bound to the component. Backs state.UseTransition.
func UseTransition(r *Render) (pending bool, start func(update func())) {
	count, queue := usePending(r)
	owner := r.fiber
	return count, UseOnce(r, func() func(update func()) {
		return func(update func()) { StartTransition(owner, queue, update) }
	})
}

// usePending tracks the count of active transitions in a state queue and
// reports whether any are pending.
func usePending(r *Render) (pending bool, queue *Queue) {
	h, mount := r.Hook(HookState)
	if mount {
		r.MountState(h, 0, count{})
	} else {
		r.State(h, count{})
	}
	return h.State.(int) > 0, h.queue
}

// UseDeferredValue defers updates to value at background priority, starting
// from initial on mount when start is true. Backs state.UseDeferredValue and
// state.UseDeferredValueFrom.
func UseDeferredValue[T any](r *Render, value, initial T, start bool) T {
	return as[T](r.deferred(value, initial, start))
}

// UseActionState manages state updated by an asynchronous action, returning the
// current value, dispatch function, and pending flag. Backs state.UseActionState.
func UseActionState[S, P any](
	r *Render, action func(ctx context.Context, prev S, payload P) (S, error), initial S,
) (value S, dispatch func(payload P), pending bool) {
	h, mount := r.Hook(HookState)
	if mount {
		r.MountState(h, initial, nil)
	} else {
		r.State(h, nil)
	}
	value, result, owner := as[S](h.State), h.queue, r.fiber
	pending, queue := usePending(r)
	latest, _ := r.Event(action)
	dispatch = UseOnce(r, func() func(P) {
		actions := &actionQueue{owner: owner, pending: queue, result: result, latest: initial}
		return func(payload P) {
			run := latest.Latest().(func(context.Context, S, P) (S, error))
			actions.dispatch(func(ctx context.Context, prev any) (any, error) { return run(ctx, as[S](prev), payload) })
		}
	})
	return value, dispatch, pending
}

// UseOptimistic overlays temporary optimistic changes onto value while a
// transition is in flight. Backs state.UseOptimistic.
func UseOptimistic[T, A any](
	r *Render, value T, reduce func(current T, change A) T,
) (optimistic T, apply func(change A)) {
	laid, q := r.optimistic(value, reducerFunc[T, A](reduce))
	if q.dispatcher == nil {
		q.dispatcher = func(change A) { q.overlay(change) }
	}
	return as[T](laid), q.dispatcher.(func(A))
}
