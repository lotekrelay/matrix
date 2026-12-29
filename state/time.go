package state

import (
	"time"

	"github.com/lotekrelay/matrix/internal/fiber"
)

// UseInterval calls fn repeatedly every d while the component is mounted. If d is zero, the interval is stopped.
func UseInterval(c *Ctx, d time.Duration, fn func()) {
	fiber.UseInterval(c.r, d, fn)
}

// UseTimeout calls fn once after duration d from mount or whenever d changes. A negative d disables the timeout.
func UseTimeout(c *Ctx, d time.Duration, fn func()) {
	fiber.UseTimeout(c.r, d, fn)
}

// UseDebounce returns value after it has remained unchanged for duration d.
func UseDebounce[T any](c *Ctx, value T, d time.Duration) T {
	return fiber.UseDebounce(c.r, value, d)
}

// UseThrottle returns value, updating at most once per duration d. The final value in a burst is always delivered.
func UseThrottle[T any](c *Ctx, value T, d time.Duration) T {
	return fiber.UseThrottle(c.r, value, d)
}

// TimerOptions configures [UseTimer].
type TimerOptions struct {
	Running bool          // Whether the timer is advancing; pausing preserves elapsed time.
	Limit   time.Duration // Stop duration; zero runs without a limit.
	Every   time.Duration // Re-render interval while running; zero defaults to 100ms.
}

// Timer reports the current reading of [UseTimer].
type Timer struct {
	Elapsed   time.Duration // Total running time, for stopwatch use.
	Remaining time.Duration // Time remaining until Limit, for countdown use.
	Done      bool          // True once Limit is reached.
	reset     *fiber.Reset
}

// UseTimer tracks elapsed time according to opts and re-renders the component as time advances.
func UseTimer(c *Ctx, opts TimerOptions) Timer {
	t := fiber.UseTimer(c.r, fiber.TimerOptions(opts))
	return Timer{Elapsed: t.Elapsed, Remaining: t.Remaining, Done: t.Done, reset: t.Reset}
}

// Reset resets the timer back to zero.
func (t Timer) Reset() {
	t.reset.Do()
}
