package utility

import (
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/internal/sim/clock"
	"github.com/lotekrelay/matrix/state"
)

// DefaultEpoch is the time a [Clock] starts at if it is given none.
var DefaultEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Clock is a clock that moves only when it is told to.
type Clock struct{ c *clock.Clock }

var _ app.Clock = (*Clock)(nil)

// NewClock returns a clock that shows start, or [DefaultEpoch] if start is zero.
func NewClock(start time.Time) *Clock {
	return &Clock{clock.New(start, DefaultEpoch)}
}

// Now returns the time that c shows.
func (c *Clock) Now() time.Time {
	return c.c.Now()
}

// AfterFunc calls fn once c has moved on by d.
func (c *Clock) AfterFunc(d time.Duration, fn func()) state.Cleanup {
	return c.c.AfterFunc(d, fn)
}

// Every calls fn each time c has moved on by d.
func (c *Clock) Every(d time.Duration, fn func()) state.Cleanup {
	return c.c.Every(d, fn)
}

// Advance moves c on by d and calls what comes due on the way, in order.
func (c *Clock) Advance(d time.Duration) {
	c.c.Advance(d)
}

// NextDeadline returns when something is due next, or false if nothing is.
func (c *Clock) NextDeadline() (time.Time, bool) {
	return c.c.NextDeadline()
}

// PendingCount returns how many calls are waiting.
func (c *Clock) PendingCount() int {
	return c.c.PendingCount()
}
