package fiber

import (
	"errors"
	"fmt"
	"runtime/debug"
)

// failure represents a caught render or callback error routed to an error boundary.
type failure struct {
	err    error
	info   ErrorInfo
	retry  func() // Optional callback invoked when the error boundary resets.
	thrown bool   // True for explicit errors (not unexpected panics).
}

// thrown is the panic sentinel used by [Render.Throw].
type thrown struct {
	err   error
	retry func()
}

// suspension is the panic sentinel used by [Render.Suspend].
type suspension struct {
	on Waiter // Nil suspends indefinitely.
}

// Waiter notifies the reconciler when a suspended component can retry rendering.
type Waiter interface {
	// OnReady registers wake to be called once the waiter is ready, which may
	// happen immediately and from any goroutine. A subsequent call with the
	// same comparable key replaces the previous callback.
	OnReady(key any, wake func())
}

// errNoSuspense is thrown when a component suspends indefinitely without an enclosing Suspense boundary.
var errNoSuspense = errors.New("state: a component needs a running program, and there is no Suspense around it")

// attempt calls fn and converts any returned error or panic into a failure.
func attempt(fn func() error) (f *failure) {
	defer func() {
		if v := recover(); v != nil {
			f = recovered(v)
		}
	}()
	if err := fn(); err != nil {
		return &failure{err: err, thrown: true}
	}
	return nil
}

// recovered converts a recovered panic value v into a failure.
// Must be called directly during panic unwinding so debug.Stack captures the panic frame.
func recovered(v any) *failure {
	if t, ok := v.(thrown); ok {
		return &failure{err: t.err, retry: t.retry, thrown: true}
	}
	err, ok := v.(error)
	if !ok {
		err = fmt.Errorf("%v", v)
	}
	return &failure{err: err, info: ErrorInfo{Stack: string(debug.Stack())}}
}

// locate populates f's component and owner stacks from fiber at if not already set.
func (f *failure) locate(at *Fiber) {
	if at != nil && f.info.ComponentStack == "" {
		f.info.ComponentStack = at.ComponentStack()
		f.info.OwnerStack = at.OwnerStack()
	}
}

// Suspend pauses rendering until on becomes ready, causing the nearest Suspense
// boundary to show its fallback. Passing nil suspends indefinitely and throws
// an error if no Suspense boundary encloses the component. Suspend is a no-op
// during a peek.
func (r *Render) Suspend(on Waiter) {
	if r.mode != modePeek {
		panic(suspension{on})
	}
}

// Throw delivers err to the nearest error boundary. When the boundary resets,
// it calls retry (if non-nil) before re-rendering. Throw is a no-op during a peek.
func (r *Render) Throw(err error, retry func()) {
	if r.mode != modePeek {
		panic(thrown{err, retry})
	}
}

// throw routes failure f from w to the nearest enclosing error boundary and returns that boundary to resume rendering.
func (r *Root) throw(w *work, f *failure) *work {
	w.child = nil
	var boundary *work
	for p := w.node.parent; p != nil && boundary == nil; p = p.parent {
		b := p.rendered(r.pass)
		if b.flags&flagCapture != 0 {
			return nil // An ancestor is already suspending and will discard this subtree.
		}
		if p.kind == KindErrorBoundary && b.failure == nil {
			boundary = b
		}
	}
	f.locate(w.node)
	if !f.thrown && r.retrying {
		r.recovered = nil
	}
	switch {
	case !f.thrown && !r.retrying:
		// Retry synchronously without yielding in case the panic came from an interrupted render.
		r.recovered = append(r.recovered, f)
		r.restart = true
		return nil
	case boundary == nil:
		r.aborted = true
		r.die(f)
		return nil
	}
	r.unwind(w, boundary)
	boundary.failure = f
	return boundary
}

// unwind exits intermediate fibers between w and ancestor boundary b and prepares b to re-render.
func (r *Root) unwind(w, b *work) {
	for p := w.node.parent; p != b.node; p = p.parent {
		r.leave(p.rendered(r.pass))
	}
	r.recapture(b)
}

// recapture discards queued work from b's failed render attempt and marks b to render its fallback.
func (r *Root) recapture(b *work) {
	r.dropQueues(b.queueMark)
	clear(b.deletions)
	b.deletions = b.deletions[:0]
	b.flags = b.flags&^(flagDeletion|flagCapture) | flagCaptured
}

// route delivers an out-of-render error report to the nearest mounted error boundary above e.owner.
func (r *Root) route(e report) {
	e.locate(e.owner)
	if e.owner != nil {
		for p := e.owner.parent; p != nil; p = p.parent {
			if p.kind != KindErrorBoundary || !p.Mounted() {
				continue
			}
			if p.current.failure == nil {
				p.each(func(w *work) { w.failure = e.failure })
				r.take(schedule{fiber: p, lane: syncLane})
			} else if !e.owner.unmounted {
				continue // Error originated inside this boundary's fallback; propagate upward.
			}
			r.caught(p, e.failure)
			return
		}
	}
	if !r.dead {
		r.die(e.failure)
	}
}

// caught notifies root and boundary error callbacks about failure f.
func (r *Root) caught(b *Fiber, f *failure) {
	if tell := r.config.OnCaught; tell != nil {
		tell(f.err, f.info)
	}
	if props := b.current.elem.Props.(*BoundaryProps); props.OnError != nil {
		r.guard(b, func() { props.OnError(f.err, f.info) })
	}
}

// die marks the root dead and reports uncaught failure f.
func (r *Root) die(f *failure) {
	r.dead = true
	if r.config.OnUncaught == nil {
		panic(f.err)
	}
	r.config.OnUncaught(f.err, f.info)
}

// resetBoundary returns a reset callback that clears failure f on error boundary b and schedules a re-render.
func (r *Root) resetBoundary(b *Fiber, f *failure) func() {
	return func() {
		if f.retry != nil {
			f.retry()
		}
		s := currentScope()
		s.touch(r)
		r.postSchedule(schedule{fiber: b, lane: s.lane(r), reset: f})
	}
}
