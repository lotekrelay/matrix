package widget

import (
	"time"

	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// day is the number of seconds in a day; timestamps wrap daily to avoid overflow,
// so animations may skip at midnight.
const day = 24 * 60 * 60

// usePhase returns the current step in [0, count) for a looping animation with
// step interval every. Steps derive from the root clock so animations sharing a
// cadence stay synchronized. Returns 0 when inactive, under reduced motion, or
// during static renders.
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
	return (step%count + count) % count // Normalize negative remainders for pre-epoch clocks.
}
