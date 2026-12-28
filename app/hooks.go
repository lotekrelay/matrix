package app

import (
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// UseEvents listens at the root while the component is mounted. The handlers in Capture get events before they go
// through the tree, and the others get those that come back up without having been stopped. Of several components, the
// one mounted last comes first.
func UseEvents(c *state.Ctx, listeners event.Listeners) {
	runtime.UseEvents(c, listeners)
}

// UseBeforeQuit calls allow before the program quits. If it returns false, the program goes on.
func UseBeforeQuit(c *state.Ctx, allow func() bool) {
	runtime.UseBeforeQuit(c, allow)
}

// UseResume calls fn when the program gets the terminal back after [App.Suspend] or [App.Exec].
func UseResume(c *state.Ctx, fn func()) {
	runtime.UseResume(c, fn)
}

// UseFrame calls fn before every frame as long as active is true, with the time since the last one.
func UseFrame(c *state.Ctx, active bool, fn func(dt time.Duration)) {
	runtime.UseFrame(c, active, fn)
}

// Animatable is a value that can move gradually to another.
type Animatable interface {
	~int | ~float64 | style.Color | style.Point | style.Size | style.Rect
}

// UseSpring returns a value that moves to target whenever that changes. With a motion that is not set or
// [style.Instant], and under a theme with [style.MotionReduced], it is there at once.
//
// The motion may change from one render to the next. Something that is dragged can follow the mouse with
// [style.Instant] and return with [style.Bouncy] once it is let go of.
//
// If only the look of an element is to move, [style.Style.Transition] does it without rendering.
func UseSpring[T Animatable](c *state.Ctx, target T, motion style.Motion) T {
	return runtime.UseSpring(c, target, motion)
}
