package runtime

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/event"
)

const (
	// maxWaiting is how much input may wait for a program that is busy, in bytes.
	maxWaiting = 4 << 20
	// messageWeight is what a message counts for, beside its text.
	messageWeight = 64
	// keptMessages is for how many messages the memory is kept.
	keptMessages = 4096
)

// call is a message that has the root call it.
type call func()

// queue has what is still to be handled: what the terminal has sent, and calls from other goroutines.
type queue struct {
	mu     sync.Mutex
	items  []any
	head   int
	weight int
	since  time.Time // When the first of them came to be that.

	waiting atomic.Int32
	ready   chan struct{} // Has a token in it when there is something.
	space   chan struct{} // Has a token in it when something was taken.
}

func newQueue() *queue {
	return &queue{ready: make(chan struct{}, 1), space: make(chan struct{}, 1)}
}

// notify puts a token into ch if it has none.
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

// push adds msg, whatever is waiting.
func (q *queue) push(msg any) {
	q.mu.Lock()
	q.add(msg)
	q.mu.Unlock()
	notify(q.ready)
}

// offer adds msg as soon as there is room. If nothing is taken for as long as patience it drops msg and returns false.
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

// pop returns the next message.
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

// empty reports whether nothing is waiting.
func (q *queue) empty() bool { return q.waiting.Load() == 0 }

// stuck reports whether a message has been waiting for longer than d.
func (q *queue) stuck(d time.Duration) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.head < len(q.items) && time.Since(q.since) > d
}

// merge returns the one message that takes the place of two in a row. The mouse may move, and the terminal may change
// its size, more often than anyone looks.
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
