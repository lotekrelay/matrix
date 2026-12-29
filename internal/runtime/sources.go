package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Reactive sources exposing runtime state to components.
var (
	// Viewport yields the current terminal viewport dimensions.
	Viewport = ofRoot(func(r *Root) *state.Store[style.Size] { return r.viewport })
	// WindowFocused reports whether the terminal window currently has focus.
	WindowFocused = ofRoot(func(r *Root) *state.Store[bool] { return r.focused })
	// ActiveElement yields the currently focused host element, or nil.
	ActiveElement = ofRoot(func(r *Root) *state.Store[*element.Host] { return r.active })

	// Live suspends rendering inside a static root.
	Live = usable.Func(func(r *fiber.Render) (live struct{}) {
		if r.Root().Static() {
			r.Suspend(nil)
		}
		return live
	})
)

// ofRoot wraps a per-root [state.Store] accessor as a [state.Usable].
func ofRoot[T any](at func(r *Root) *state.Store[T]) state.Usable[T] {
	return usable.Func(func(r *fiber.Render) T { return state.Use(r.Ctx().(*state.Ctx), at(ownerOf(r))) })
}

// idleKey keys an [Idle] subscription by its threshold duration.
type idleKey struct{ after time.Duration }

// Idle returns a [state.Usable] that reports whether no keyboard or mouse input
// has occurred for at least after. Non-positive durations always yield false.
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

// untilIdle returns the remaining duration before the root reaches the idle
// threshold after.
func (r *Root) untilIdle(after time.Duration) time.Duration {
	return after - (r.clock.Now().Sub(r.start) - time.Duration(r.lastInput.Load()))
}

// noteInput records user input at the current clock time and wakes idle watchers.
func (r *Root) noteInput() {
	r.lastInput.Store(int64(r.clock.Now().Sub(r.start)))
	for _, w := range r.idlers.items {
		w.fn()
	}
}

// watchIdle invokes notify whenever r.idleFor(after) flips, until stop is called.
func (r *Root) watchIdle(after time.Duration, notify func()) (stop func()) {
	if after <= 0 {
		return nil
	}
	var cancel func() // Cancels the active idle timer, if any.
	idle := r.idleFor(after)
	var wait func()
	wait = func() {
		cancel = r.clock.AfterFunc(r.untilIdle(after), func() {
			r.Post(func() {
				switch {
				case cancel == nil: // Stopped before this callback ran.
				case r.idleFor(after):
					cancel, idle = nil, true
					notify()
				default: // Input arrived since the timer started; reschedule for the remaining time.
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
