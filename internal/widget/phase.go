package widget

import (
	"time"

	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// day is the seconds in a day, after which animations may skip.
const day = 24 * 60 * 60

// usePhase returns how far an animation of count steps is that goes around, with the time every for each. It goes by
// the clock, so all that move at the same pace move together. While active is false, where things are not to move, and
// in what is only printed, it is 0.
func usePhase(c *state.Ctx, active bool, every time.Duration, count int) int {
	root := runtime.Of(c)
	if UseTheme(c).Motion == style.MotionReduced || root.Static() || count < 2 || every <= 0 {
		active = false
	}
	clock := root.Clock()
	now := func() int {
		t := clock.Now()
		return int((t.Unix()%day*int64(time.Second) + int64(t.Nanosecond())) / int64(max(every, 1)))
	}
	step, set := state.UseStateFunc(c, now)
	interval := time.Duration(0)
	if active {
		interval = every
	}
	state.UseInterval(c, interval, func() { set(now()) })
	if !active {
		return 0
	}
	return (step%count + count) % count // A clock can start before the epoch.
}
