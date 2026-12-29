package utility

import (
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/internal/sim/clock"
	"github.com/lotekrelay/matrix/state"
)

// DefaultEpoch is the starting time used by [NewClock] when passed a zero [time.Time].
var DefaultEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Clock is a deterministic fake [app.Clock] that advances only when [Clock.Advance] is called.
type Clock struct{ c *clock.Clock }

var _ app.Clock = (*Clock)(nil)

// NewClock returns a [Clock] initialized to start, or [DefaultEpoch] if start is zero.
func NewClock(start time.Time) *Clock {
	return &Clock{clock.New(start, DefaultEpoch)}
}

// Now returns the clock's current time.
func (c *Clock) Now() time.Time {
	return c.c.Now()
}

// AfterFunc schedules fn to run once after duration d elapses on c.
func (c *Clock) AfterFunc(d time.Duration, fn func()) state.Cleanup {
	return c.c.AfterFunc(d, fn)
}

// Every schedules fn to run repeatedly each time duration d elapses on c.
func (c *Clock) Every(d time.Duration, fn func()) state.Cleanup {
	return c.c.Every(d, fn)
}

// Advance moves c forward by d and fires all due callbacks in chronological order.
func (c *Clock) Advance(d time.Duration) {
	c.c.Advance(d)
}

// NextDeadline returns the earliest scheduled callback time, or false if none are pending.
func (c *Clock) NextDeadline() (time.Time, bool) {
	return c.c.NextDeadline()
}

// PendingCount returns the number of scheduled callbacks awaiting execution.
func (c *Clock) PendingCount() int {
	return c.c.PendingCount()
}
