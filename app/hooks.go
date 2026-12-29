package app

import (
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// UseEvents registers root-level event listeners while the component is
// mounted. Capture handlers run before tree dispatch; bubble handlers run on
// unhandled events after tree dispatch. Among multiple mounted components, the
// most recently mounted listener runs first.
func UseEvents(c *state.Ctx, listeners event.Listeners) {
	runtime.UseEvents(c, listeners)
}

// UseBeforeQuit registers a hook called before the application exits. Returning
// false from allow cancels shutdown.
func UseBeforeQuit(c *state.Ctx, allow func() bool) {
	runtime.UseBeforeQuit(c, allow)
}

// UseResume registers fn to run when the application regains the terminal after
// [App.Suspend] or [App.Exec].
func UseResume(c *state.Ctx, fn func()) {
	runtime.UseResume(c, fn)
}

// UseFrame invokes fn before each frame while active is true, passing the
// elapsed time since the previous frame.
func UseFrame(c *state.Ctx, active bool, fn func(dt time.Duration)) {
	runtime.UseFrame(c, active, fn)
}

// Animatable constrains types that can be smoothly interpolated by [UseSpring].
type Animatable interface {
	~int | ~float64 | style.Color | style.Point | style.Size | style.Rect
}

// UseSpring animates a value toward target using spring physics whenever target
// changes. If motion is unset or [style.Instant], or if the active theme uses
// [style.MotionReduced], the value jumps immediately to target.
//
// Callers may change motion between renders (for example, tracking a drag with
// [style.Instant] and snapping back with [style.Bouncy] on release).
//
// For visual-only style animations that do not require re-rendering, use
// [style.Style.Transition] instead.
func UseSpring[T Animatable](c *state.Ctx, target T, motion style.Motion) T {
	return runtime.UseSpring(c, target, motion)
}
