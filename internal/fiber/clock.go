package fiber

import (
	"sync/atomic"
	"time"
)

// Clock is the clock of a [Root]. It may call back on any goroutine.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) (stop func())
	Every(d time.Duration, fn func()) (stop func())
}

// Now returns the time on the clock of r.
func (r *Root) Now() time.Time { return r.config.Clock.Now() }

// After calls fn after d on the goroutine that drives r. A panic in it goes to the error boundary around owner.
func (r *Root) After(owner *Fiber, d time.Duration, fn func()) (stop func()) {
	return r.schedule(owner, fn, func(call func()) func() { return r.config.Clock.AfterFunc(d, call) })
}

// Every is [Root.After] again and again.
func (r *Root) Every(owner *Fiber, d time.Duration, fn func()) (stop func()) {
	return r.schedule(owner, fn, func(call func()) func() { return r.config.Clock.Every(d, call) })
}

func (r *Root) schedule(owner *Fiber, fn func(), start func(call func()) func()) (stop func()) {
	var stopped atomic.Bool
	cancel := start(func() {
		r.config.Invoke(func() {
			if !stopped.Load() {
				r.Guard(owner, fn)
			}
		})
	})
	return func() {
		stopped.Store(true)
		if cancel != nil {
			cancel()
		}
	}
}
