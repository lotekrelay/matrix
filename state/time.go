package state

import (
	"time"

	"github.com/lotekrelay/matrix/internal/fiber"
)

// UseInterval calls fn every d while the component is mounted. A d of zero stops it.
func UseInterval(c *Ctx, d time.Duration, fn func()) {
	fiber.UseInterval(c.r, d, fn)
}

// UseTimeout calls fn once, a time d after the component has mounted or d has changed. A negative d stops it.
func UseTimeout(c *Ctx, d time.Duration, fn func()) {
	fiber.UseTimeout(c.r, d, fn)
}

// UseDebounce returns value once it has stayed the same for d.
func UseDebounce[T any](c *Ctx, value T, d time.Duration) T {
	return fiber.UseDebounce(c.r, value, d)
}

// UseThrottle returns value, but lets it change only once every d. The last change always comes through.
func UseThrottle[T any](c *Ctx, value T, d time.Duration) T {
	return fiber.UseThrottle(c.r, value, d)
}

// TimerOptions configures [UseTimer].
type TimerOptions struct {
	Running bool          // Whether time counts. While it does not, the time so far stays.
	Limit   time.Duration // Time to stop at; zero does not stop.
	Every   time.Duration // Time between renders while it runs; zero is 100ms.
}

// Timer is what [UseTimer] has measured.
type Timer struct {
	Elapsed   time.Duration // Time it has been running, for a stopwatch.
	Remaining time.Duration // Time that is left of the limit, for a countdown.
	Done      bool          // The limit is reached.
	reset     *fiber.Reset
}

// UseTimer measures time, and renders the component as it passes.
func UseTimer(c *Ctx, opts TimerOptions) Timer {
	t := fiber.UseTimer(c.r, fiber.TimerOptions(opts))
	return Timer{Elapsed: t.Elapsed, Remaining: t.Remaining, Done: t.Done, reset: t.Reset}
}

// Reset starts the timer from zero.
func (t Timer) Reset() {
	t.reset.Do()
}
