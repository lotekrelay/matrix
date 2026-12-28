package fiber

import (
	"errors"
	"fmt"
	"runtime/debug"
)

// failure is an error on its way to an error boundary, or in one.
type failure struct {
	err    error
	info   ErrorInfo
	retry  func() // Has whatever has failed try again, or nil.
	thrown bool   // The error is the value of something, and did not come from a panic.
}

// thrown is what a render panics with to fail in an orderly way.
type thrown struct {
	err   error
	retry func()
}

// suspension is what a render panics with to wait for something.
type suspension struct {
	on Waiter // Nil waits forever.
}

// Waiter is something that a component can wait for.
type Waiter interface {
	// OnReady calls wake once there is a reason to render again, which can be right away. It may be called from any
	// goroutine. A later call with the same key, which is comparable, takes the place of an earlier one.
	OnReady(key any, wake func())
}

// errNoSuspense is the error of a component that waits forever, where nothing can take its place.
var errNoSuspense = errors.New("state: a component needs a running program, and there is no Suspense around it")

// attempt runs fn and returns its error or its panic, or nil.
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

// recovered returns the failure for a panic with v. It must be called while that unwinds.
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

// locate notes where in the tree f comes from.
func (f *failure) locate(at *Fiber) {
	if at != nil && f.info.ComponentStack == "" {
		f.info.ComponentStack = at.ComponentStack()
		f.info.OwnerStack = at.OwnerStack()
	}
}

// Suspend has the component wait until on is ready. The nearest Suspense shows its fallback in the meantime. With nil
// it waits forever, which without a Suspense is an error. In a peek it does nothing.
func (r *Render) Suspend(on Waiter) {
	if r.mode != modePeek {
		panic(suspension{on})
	}
}

// Throw sends err to the nearest error boundary. If that is reset, it calls retry, unless it is nil, before it renders
// the component again. In a peek it does nothing.
func (r *Render) Throw(err error, retry func()) {
	if r.mode != modePeek {
		panic(thrown{err, retry})
	}
}

// throw takes f, which comes from rendering w, to the nearest error boundary, and returns that to go on with.
func (r *Root) throw(w *work, f *failure) *work {
	w.child = nil
	var boundary *work
	for p := w.node.parent; p != nil && boundary == nil; p = p.parent {
		b := p.rendered(r.pass)
		if b.flags&flagCapture != 0 {
			return nil // What is around w waits for something, and is going to be rendered again.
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
		// It may be gone when nothing changes in the middle of the render.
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

// unwind goes back from w to b, which is around it, to render that anew.
func (r *Root) unwind(w, b *work) {
	for p := w.node.parent; p != b.node; p = p.parent {
		r.leave(p.rendered(r.pass))
	}
	r.recapture(b)
}

// recapture gets b ready to be rendered anew, to show a fallback.
func (r *Root) recapture(b *work) {
	r.dropQueues(b.queueMark)
	clear(b.deletions)
	b.deletions = b.deletions[:0]
	b.flags = b.flags&^(flagDeletion|flagCapture) | flagCaptured
}

// route takes an error from outside of a render to the nearest error boundary around its owner.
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
				continue // It comes from the fallback.
			}
			r.caught(p, e.failure)
			return
		}
	}
	if !r.dead {
		r.die(e.failure)
	}
}

// caught tells about f, which the error boundary b has caught.
func (r *Root) caught(b *Fiber, f *failure) {
	if tell := r.config.OnCaught; tell != nil {
		tell(f.err, f.info)
	}
	if props := b.current.elem.Props.(*BoundaryProps); props.OnError != nil {
		r.guard(b, func() { props.OnError(f.err, f.info) })
	}
}

// die ends the root because of f.
func (r *Root) die(f *failure) {
	r.dead = true
	if r.config.OnUncaught == nil {
		panic(f.err)
	}
	r.config.OnUncaught(f.err, f.info)
}

// resetBoundary returns the function that has the error boundary b recover from f.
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
