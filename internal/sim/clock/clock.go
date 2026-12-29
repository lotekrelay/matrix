// Package clock provides a manually advanced clock for deterministic tests.
package clock

import (
	"container/heap"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/state"
)

// Clock is a manually controlled clock whose time advances only via [Clock.Advance].
// Its methods are safe for concurrent use.
type Clock struct {
	mu     sync.Mutex
	now    time.Time
	calls  callQueue
	issued uint64 // monotonic sequence number for tie-breaking simultaneous callbacks
}

// New returns a [Clock] initialized to start, or epoch if start is zero.
func New(start, epoch time.Time) *Clock {
	if start.IsZero() {
		start = epoch
	}
	return &Clock{now: start}
}

// Now returns the current time of c.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// AfterFunc schedules fn to run after c advances by d and returns a cleanup function to cancel it.
func (c *Clock) AfterFunc(d time.Duration, fn func()) state.Cleanup {
	return c.schedule(max(d, 0), 0, fn)
}

// Every schedules fn to run every d as c advances and returns a cleanup function to cancel it.
// If d <= 0, Every does nothing and returns a no-op cleanup.
func (c *Clock) Every(d time.Duration, fn func()) state.Cleanup {
	if d <= 0 {
		return func() {}
	}
	return c.schedule(d, d, fn)
}

// Advance moves c forward by d and invokes callbacks due in that interval in deadline order.
// Negative durations are ignored.
func (c *Clock) Advance(d time.Duration) {
	if d < 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	target := c.now.Add(d)
	stuck := 0 // callbacks invoked at the same timestamp
	for len(c.calls) > 0 && !c.calls[0].due.After(target) {
		call := c.calls[0]
		if call.due.After(c.now) {
			c.now, stuck = call.due, 0
		}
		if stuck++; stuck > maxCallsAtOnce {
			panic("utility: a Clock cannot advance past a call that keeps scheduling another one without a delay")
		}
		if call.interval > 0 {
			call.due = call.due.Add(call.interval)
			heap.Fix(&c.calls, 0)
		} else {
			heap.Pop(&c.calls)
		}
		c.run(call.fn)
	}
	// A callback may have already advanced c past target.
	if target.After(c.now) {
		c.now = target
	}
}

// NextDeadline returns the earliest scheduled deadline, or false if no callbacks are pending.
func (c *Clock) NextDeadline() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.calls) == 0 {
		return time.Time{}, false
	}
	return c.calls[0].due, true
}

// PendingCount returns the number of scheduled callbacks.
func (c *Clock) PendingCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.calls)
}

// maxCallsAtOnce caps callbacks executed at a single timestamp to detect infinite zero-delay rescheduling.
const maxCallsAtOnce = 1_000_000

// schedule registers fn to run after d, repeating every interval when interval > 0.
func (c *Clock) schedule(d, interval time.Duration, fn func()) state.Cleanup {
	if fn == nil {
		return func() {}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.issued++
	call := &scheduledCall{due: c.now.Add(d), interval: interval, order: c.issued, fn: fn}
	heap.Push(&c.calls, call)
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		if call.index >= 0 {
			heap.Remove(&c.calls, call.index)
		}
	}
}

// run invokes fn with c.mu unlocked. Caller must hold c.mu.
func (c *Clock) run(fn func()) {
	c.mu.Unlock()
	defer c.mu.Lock()
	fn()
}

// scheduledCall represents a pending callback in a [Clock].
type scheduledCall struct {
	due      time.Time
	interval time.Duration // repeat interval, or 0 for a one-shot callback
	order    uint64        // tie-breaker for callbacks with equal due times
	index    int           // heap index, or -1 when removed
	fn       func()
}

// callQueue implements [heap.Interface] as a min-heap ordered by deadline then registration order.
type callQueue []*scheduledCall

func (q callQueue) Len() int { return len(q) }

func (q callQueue) Less(i, j int) bool {
	if order := q[i].due.Compare(q[j].due); order != 0 {
		return order < 0
	}
	return q[i].order < q[j].order
}

func (q callQueue) Swap(i, j int) {
	q[i], q[j] = q[j], q[i]
	q[i].index, q[j].index = i, j
}

func (q *callQueue) Push(x any) {
	call := x.(*scheduledCall)
	call.index = len(*q)
	*q = append(*q, call)
}

func (q *callQueue) Pop() any {
	old := *q
	last := len(old) - 1
	call := old[last]
	old[last], call.index = nil, -1
	*q = old[:last]
	return call
}
