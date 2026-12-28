// Package clock is a clock that moves only when it is told to.
package clock

import (
	"container/heap"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/state"
)

// Clock is a clock that moves only when it is told to.
type Clock struct {
	mu     sync.Mutex
	now    time.Time
	calls  callQueue
	issued uint64 // Number of the last call that was registered.
}

// New returns a clock that shows start, or epoch if start is zero.
func New(start, epoch time.Time) *Clock {
	if start.IsZero() {
		start = epoch
	}
	return &Clock{now: start}
}

// Now returns the time that c shows.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// AfterFunc calls fn once c has moved on by d.
func (c *Clock) AfterFunc(d time.Duration, fn func()) state.Cleanup {
	return c.schedule(max(d, 0), 0, fn)
}

// Every calls fn each time c has moved on by d.
func (c *Clock) Every(d time.Duration, fn func()) state.Cleanup {
	if d <= 0 {
		return func() {}
	}
	return c.schedule(d, d, fn)
}

// Advance moves c on by d and calls what comes due on the way, in order.
func (c *Clock) Advance(d time.Duration) {
	if d < 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	target := c.now.Add(d)
	stuck := 0 // Calls since the time has last changed.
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
	// A call may have advanced the clock itself, and further.
	if target.After(c.now) {
		c.now = target
	}
}

// NextDeadline returns when something is due next, or false if nothing is.
func (c *Clock) NextDeadline() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.calls) == 0 {
		return time.Time{}, false
	}
	return c.calls[0].due, true
}

// PendingCount returns how many calls are waiting.
func (c *Clock) PendingCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.calls)
}

// maxCallsAtOnce is how many calls may come due at the same time before it counts as a loop without end.
const maxCallsAtOnce = 1_000_000

// schedule registers a call of fn after d, and then after every interval if that is not 0.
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

// run calls fn without the lock, which is held before and after.
func (c *Clock) run(fn func()) {
	c.mu.Unlock()
	defer c.mu.Lock()
	fn()
}

// scheduledCall is a call that a [Clock] has yet to make.
type scheduledCall struct {
	due      time.Time
	interval time.Duration // Time between calls, or 0 for a single one.
	order    uint64        // Which of the calls that are due at the same time comes first.
	index    int           // Place in the queue, or -1 if it has left it.
	fn       func()
}

// callQueue is a heap with the call that is due next at the top.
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
