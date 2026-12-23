package matrixtest

import (
	"container/heap"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix"
)

// DefaultEpoch is the starting timestamp used by [NewClock] when given a zero [time.Time].
var DefaultEpoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Clock is a deterministic [matrix.Clock] backed by a min-heap of scheduled
// timers and repeating tickers. Its methods are safe for concurrent use, and
// virtual time advances only when [Clock.Advance] is called.
type Clock struct {
	mu     sync.Mutex
	now    time.Time
	seq    uint64
	timers timerHeap
}

// NewClock returns a deterministic [Clock] starting at start, or [DefaultEpoch]
// if start is zero.
func NewClock(start time.Time) *Clock {
	if start.IsZero() {
		start = DefaultEpoch
	}
	return &Clock{now: start}
}

// Now returns the virtual clock's current timestamp.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// AfterFunc schedules fn to run once virtual time reaches [Clock.Now] plus d
// and returns a [matrix.Cleanup] that cancels it.
func (c *Clock) AfterFunc(d time.Duration, fn func()) matrix.Cleanup {
	if fn == nil {
		return func() {}
	}
	if d < 0 {
		d = 0
	}
	c.mu.Lock()
	c.seq++
	t := &scheduledTimer{
		deadline: c.now.Add(d),
		seq:      c.seq,
		fn:       fn,
	}
	heap.Push(&c.timers, t)
	c.mu.Unlock()
	return func() { c.cancel(t) }
}

// Every schedules fn to run repeatedly at intervals of d and returns a
// [matrix.Cleanup] that stops it.
func (c *Clock) Every(d time.Duration, fn func()) matrix.Cleanup {
	if fn == nil || d <= 0 {
		return func() {}
	}
	c.mu.Lock()
	c.seq++
	t := &scheduledTimer{
		deadline: c.now.Add(d),
		interval: d,
		seq:      c.seq,
		fn:       fn,
	}
	heap.Push(&c.timers, t)
	c.mu.Unlock()
	return func() { c.cancel(t) }
}

// Advance moves virtual time forward by d and fires every timer and repeating
// interval whose deadline is at or before the target time in chronological
// order, including timers scheduled during callbacks.
func (c *Clock) Advance(d time.Duration) {
	if d < 0 {
		return
	}
	c.mu.Lock()
	target := c.now.Add(d)
	c.mu.Unlock()

	const maxFires = 100_000
	for range maxFires {
		c.mu.Lock()
		c.pruneCanceledLocked()
		if len(c.timers) == 0 || c.timers[0].deadline.After(target) {
			c.now = target
			c.mu.Unlock()
			return
		}
		entry := heap.Pop(&c.timers).(*scheduledTimer)
		c.now = entry.deadline
		fn := entry.fn
		if entry.interval > 0 && !entry.canceled.Load() {
			c.seq++
			entry.deadline = entry.deadline.Add(entry.interval)
			entry.seq = c.seq
			heap.Push(&c.timers, entry)
		}
		c.mu.Unlock()

		if fn != nil && !entry.canceled.Load() {
			fn()
		}
	}
	c.mu.Lock()
	c.now = target
	c.mu.Unlock()
}

// NextDeadline reports the earliest pending timer deadline, or the zero
// [time.Time] and false when no timers are queued.
func (c *Clock) NextDeadline() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.pruneCanceledLocked()
	if len(c.timers) == 0 {
		return time.Time{}, false
	}
	return c.timers[0].deadline, true
}

// PendingCount returns the number of active one-shot timers and repeating
// intervals currently scheduled.
func (c *Clock) PendingCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, t := range c.timers {
		if !t.canceled.Load() {
			n++
		}
	}
	return n
}

func (c *Clock) cancel(t *scheduledTimer) {
	t.canceled.Store(true)
	c.mu.Lock()
	if i := t.heapIdx; i >= 0 && i < len(c.timers) && c.timers[i] == t {
		heap.Remove(&c.timers, i)
	}
	t.fn = nil
	c.mu.Unlock()
}

func (c *Clock) pruneCanceledLocked() {
	for len(c.timers) > 0 && c.timers[0].canceled.Load() {
		heap.Pop(&c.timers)
	}
}

type scheduledTimer struct {
	deadline time.Time
	interval time.Duration
	seq      uint64
	fn       func()
	canceled atomic.Bool
	heapIdx  int
}

type timerHeap []*scheduledTimer

func (h timerHeap) Len() int { return len(h) }

func (h timerHeap) Less(i, j int) bool {
	if !h[i].deadline.Equal(h[j].deadline) {
		return h[i].deadline.Before(h[j].deadline)
	}
	return h[i].seq < h[j].seq
}

func (h timerHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].heapIdx = i
	h[j].heapIdx = j
}

func (h *timerHeap) Push(x any) {
	t := x.(*scheduledTimer)
	t.heapIdx = len(*h)
	*h = append(*h, t)
}

func (h *timerHeap) Pop() any {
	old := *h
	n := len(old)
	t := old[n-1]
	old[n-1] = nil
	t.heapIdx = -1
	*h = old[:n-1]
	return t
}
