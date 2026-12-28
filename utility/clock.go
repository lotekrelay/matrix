package utility

import "time"

// DefaultEpoch is the starting timestamp used by [NewClock] when passed a zero [time.Time].
var DefaultEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Clock is a deterministic virtual [app.Clock] driven by [Clock.Advance].
type Clock struct{}

// NewClock returns a virtual [Clock] starting at start, or [DefaultEpoch] if start is zero.
func NewClock(start time.Time) *Clock {
	panic("not implemented")
}

// Now returns the current virtual timestamp.
func (c *Clock) Now() time.Time {
	panic("not implemented")
}

// AfterFunc schedules fn once at Now() + d and returns a cancel function.
func (c *Clock) AfterFunc(d time.Duration, fn func()) func() {
	panic("not implemented")
}

// Every schedules fn repeatedly every d and returns a cancel function.
func (c *Clock) Every(d time.Duration, fn func()) func() {
	panic("not implemented")
}

// Advance moves virtual time forward by d, firing all due timers in chronological order.
func (c *Clock) Advance(d time.Duration) {
	panic("not implemented")
}

// NextDeadline returns the earliest pending timer deadline, or false if none are scheduled.
func (c *Clock) NextDeadline() (time.Time, bool) {
	panic("not implemented")
}

// PendingCount returns the number of active pending timers and intervals.
func (c *Clock) PendingCount() int {
	panic("not implemented")
}
