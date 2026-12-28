package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// What components can read about the program that they are part of.
var (
	Viewport      = ofRoot(func(r *Root) *state.Store[style.Size] { return r.viewport })
	WindowFocused = ofRoot(func(r *Root) *state.Store[bool] { return r.focused })
	ActiveElement = ofRoot(func(r *Root) *state.Store[*element.Host] { return r.active })

	// Live suspends in a tree that is only drawn once.
	Live = usable.Func(func(r *fiber.Render) (live struct{}) {
		if r.Root().Static() {
			r.Suspend(nil)
		}
		return live
	})
)

// ofRoot returns the source that is, in every root, the store that at returns.
func ofRoot[T any](at func(r *Root) *state.Store[T]) state.Usable[T] {
	return usable.Func(func(r *fiber.Render) T { return state.Use(r.Ctx().(*state.Ctx), at(ownerOf(r))) })
}

// idleKey is what a component stays subscribed to with [Idle].
type idleKey struct{ after time.Duration }

// Idle is whether the user has not touched the keyboard or the mouse for a time. No time at all does not count.
func Idle(after time.Duration) state.Usable[bool] {
	return usable.Func(func(r *fiber.Render) bool {
		root := ownerOf(r)
		idle := root.idleFor(after)
		r.Subscribe(fiber.Subscription{
			Key:     idleKey{after},
			Start:   func(notify func()) func() { return root.watchIdle(after, notify) },
			Changed: func() bool { return root.idleFor(after) != idle },
		})
		return idle
	})
}

func (r *Root) idleFor(after time.Duration) bool { return after > 0 && r.untilIdle(after) <= 0 }

// untilIdle returns how long it is until the user has done nothing for the time after.
func (r *Root) untilIdle(after time.Duration) time.Duration {
	return after - (r.clock.Now().Sub(r.start) - time.Duration(r.lastInput.Load()))
}

// noteInput takes note of the user doing something.
func (r *Root) noteInput() {
	r.lastInput.Store(int64(r.clock.Now().Sub(r.start)))
	for _, w := range r.idlers.items {
		w.fn()
	}
}

// watchIdle calls notify whenever [Root.idleFor] changes, until stop is called.
func (r *Root) watchIdle(after time.Duration, notify func()) (stop func()) {
	if after <= 0 {
		return nil
	}
	var cancel func() // Stops the timer that is running, if one is.
	idle := r.idleFor(after)
	var wait func()
	wait = func() {
		cancel = r.clock.AfterFunc(r.untilIdle(after), func() {
			r.Post(func() {
				switch {
				case cancel == nil: // It was stopped meanwhile.
				case r.idleFor(after):
					cancel, idle = nil, true
					notify()
				default: // There was input, so there is some time left.
					wait()
				}
			})
		})
	}
	if !idle {
		wait()
	}
	remove := r.idlers.add(func() {
		if idle {
			idle = false
			notify()
			wait()
		}
	})
	return func() {
		remove()
		if cancel != nil {
			cancel()
			cancel = nil
		}
	}
}
