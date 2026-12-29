package runtime

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/event"
)

const (
	// maxWaiting is the maximum buffered input weight, in bytes, before backpressure applies.
	maxWaiting = 4 << 20
	// messageWeight is the fixed byte overhead charged per queued message.
	messageWeight = 64
	// keptMessages is the maximum backing slice capacity retained after draining.
	keptMessages = 4096
)

// call is a queued callback executed on the root's goroutine.
type call func()

// queue buffers terminal messages and cross-goroutine callbacks for the main loop.
type queue struct {
	mu     sync.Mutex
	items  []any
	head   int
	weight int
	since  time.Time // Time the current head message has been waiting.

	waiting atomic.Int32
	ready   chan struct{} // Signaled when at least one message is queued.
	space   chan struct{} // Signaled when popping frees queue capacity.
}

func newQueue() *queue {
	return &queue{ready: make(chan struct{}, 1), space: make(chan struct{}, 1)}
}

// notify performs a non-blocking send on ch.
func notify(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func weigh(msg any) int {
	if paste, ok := msg.(*event.ClipboardEvent); ok {
		return messageWeight + len(paste.Text)
	}
	return messageWeight
}

// push enqueues msg unconditionally without applying backpressure.
func (q *queue) push(msg any) {
	q.mu.Lock()
	q.add(msg)
	q.mu.Unlock()
	notify(q.ready)
}

// offer enqueues msg when capacity is available, waiting up to patience.
// It drops msg and returns false if patience expires or stop is closed.
func (q *queue) offer(msg any, patience time.Duration, stop <-chan struct{}) bool {
	for {
		q.mu.Lock()
		if q.weight < maxWaiting || q.head == len(q.items) {
			q.add(msg)
			q.mu.Unlock()
			notify(q.ready)
			return true
		}
		q.mu.Unlock()
		timeout := time.NewTimer(patience)
		select {
		case <-q.space:
			timeout.Stop()
		case <-timeout.C:
			return false
		case <-stop:
			timeout.Stop()
			return false
		}
	}
}

func (q *queue) add(msg any) {
	if n := len(q.items); n > q.head {
		if merged, ok := merge(q.items[n-1], msg); ok {
			q.items[n-1] = merged
			return
		}
	} else {
		q.since = time.Now()
	}
	q.items = append(q.items, msg)
	q.weight += weigh(msg)
	q.waiting.Add(1)
}

func (q *queue) pop() (msg any, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.head == len(q.items) {
		return nil, false
	}
	msg = q.items[q.head]
	q.items[q.head] = nil
	q.head++
	q.weight -= weigh(msg)
	q.waiting.Add(-1)
	q.since = time.Now()
	if q.head == len(q.items) {
		q.items, q.head = q.items[:0], 0
		if cap(q.items) > keptMessages {
			q.items = nil
		}
	}
	notify(q.space)
	return msg, true
}

func (q *queue) empty() bool { return q.waiting.Load() == 0 }

// stuck reports whether the oldest queued message has waited longer than d.
func (q *queue) stuck(d time.Duration) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.head < len(q.items) && time.Since(q.since) > d
}

// merge coalesces consecutive mouse-move or resize events into a single event
// to avoid backlog during rapid pointer movement or window resizing.
func merge(prev, next any) (merged any, ok bool) {
	switch next := next.(type) {
	case *event.MouseEvent:
		prev, ok := prev.(*event.MouseEvent)
		if ok && prev.Action == event.MouseMove && next.Action == event.MouseMove &&
			prev.Button == next.Button && prev.Mod == next.Mod {
			return next, true
		}
	case *event.ResizeEvent:
		if prev, ok := prev.(*event.ResizeEvent); ok {
			both := *next
			both.Resumed = both.Resumed || prev.Resumed
			return &both, true
		}
	}
	return nil, false
}
