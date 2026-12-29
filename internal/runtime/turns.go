package runtime

import (
	"bytes"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// turns coordinates exclusive goroutine ownership of a [Root]'s tree and state.
type turns struct {
	turn    sync.Mutex    // Guards non-loop tree access and loop start/stop transitions.
	driver  atomic.Uint64 // Goroutine ID of the current owner, or 0.
	looping bool          // True while the main loop owns the tree; guarded by turn.
	hand    atomic.Bool   // True when driven synchronously via [Root.Drive].
}

// goroutineID parses the current goroutine's ID from [runtime.Stack].
func goroutineID() uint64 {
	var buf [40]byte
	head := bytes.TrimPrefix(buf[:runtime.Stack(buf[:], false)], []byte("goroutine "))
	digits, _, _ := bytes.Cut(head, []byte(" "))
	id, _ := strconv.ParseUint(string(digits), 10, 64)
	return id
}

// beginLoop claims exclusive tree ownership for the calling goroutine until endLoop.
func (t *turns) beginLoop() {
	t.turn.Lock()
	defer t.turn.Unlock()
	t.driver.Store(goroutineID())
	t.looping = true
}

func (t *turns) endLoop() {
	t.turn.Lock()
	defer t.turn.Unlock()
	t.driver.Store(0)
	t.looping = false
}

// driven reports whether r is running in synchronous [Root.Drive] mode.
func (r *Root) driven() bool { return r.hand.Load() }

// mine reports whether the calling goroutine currently owns r.
func (r *Root) mine() bool { return r.driver.Load() == goroutineID() }

// take runs fn directly on the calling goroutine if it already owns r or can
// acquire ownership while no loop is running. It returns false if a loop is
// active on another goroutine.
func (r *Root) take(fn func()) bool {
	if r.static || r.mine() {
		fn()
		return true
	}
	r.turn.Lock()
	defer r.turn.Unlock()
	if r.looping {
		return false
	}
	r.driver.Store(goroutineID())
	defer r.driver.Store(0)
	fn()
	return true
}

// Look runs a read-only fn on r's owning goroutine and waits for it to finish.
// If the program exits before fn starts, fn is not called.
func (r *Root) Look(fn func()) {
	if r.take(fn) {
		return
	}
	done := make(chan struct{})
	r.queue.push(call(func() {
		defer close(done)
		fn()
	}))
	select {
	case <-done:
	case <-r.ended:
	}
}

// Do runs a mutating fn on r's owning goroutine and marks the tree unsettled.
// Under [Root.Drive], Do flushes and draws before returning unless called
// reentrantly on r's goroutine.
func (r *Root) Do(fn func()) {
	r.Look(func() {
		fn()
		r.unsettled = true
	})
	if r.driven() && !r.mine() {
		r.Flush()
	}
}

// Post queues fn to run asynchronously on r's owning goroutine.
func (r *Root) Post(fn func()) { r.queue.push(call(fn)) }

// within runs fn in a separate goroutine and reports whether it finished within d.
func within(d time.Duration, fn func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	timeout := time.NewTimer(d)
	defer timeout.Stop()
	select {
	case <-done:
		return true
	case <-timeout.C:
		return false
	}
}

// sync backs state.FlushSync by running fn and immediately drawing a frame.
// If called mid-frame, draw ignores the reentrant call and lets the active
// frame complete.
func (r *Root) sync(fn func()) {
	r.Look(func() {
		fn()
		if r.terminal != nil && !r.stopped() {
			r.draw(0)
		}
	})
}
