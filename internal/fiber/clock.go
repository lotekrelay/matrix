package fiber

import (
	"sync/atomic"
	"time"
)

// Clock provides time and timers for a [Root]. Callbacks may run on any goroutine.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) (stop func())
	Every(d time.Duration, fn func()) (stop func())
}

// Now returns the current time from r's [Clock].
func (r *Root) Now() time.Time { return r.config.Clock.Now() }

// After runs fn once after duration d on r's driving goroutine.
// Panics are routed to the nearest error boundary above owner.
func (r *Root) After(owner *Fiber, d time.Duration, fn func()) (stop func()) {
	return r.schedule(owner, fn, func(call func()) func() { return r.config.Clock.AfterFunc(d, call) })
}

// Every runs fn repeatedly at interval d on r's driving goroutine.
// Panics are routed to the nearest error boundary above owner.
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
