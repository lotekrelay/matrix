package runtime

import (
	"bytes"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// turns decides which goroutine has the tree.
type turns struct {
	turn    sync.Mutex    // Held by a goroutine that has it while no loop is running, and to start or end a loop.
	driver  atomic.Uint64 // The ID of the goroutine that has it, or 0.
	looping bool          // A loop is running. Guarded by turn.
	hand    atomic.Bool   // The root is driven by hand.
}

// goroutineID returns the number of this goroutine, which the Go runtime tells only in a stack trace.
func goroutineID() uint64 {
	var buf [40]byte
	head := bytes.TrimPrefix(buf[:runtime.Stack(buf[:], false)], []byte("goroutine "))
	digits, _, _ := bytes.Cut(head, []byte(" "))
	id, _ := strconv.ParseUint(string(digits), 10, 64)
	return id
}

// beginLoop makes this goroutine the one that has the tree until endLoop.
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

// driven reports whether the root is driven by hand.
func (r *Root) driven() bool { return r.hand.Load() }

// mine reports whether this goroutine has the tree.
func (r *Root) mine() bool { return r.driver.Load() == goroutineID() }

// take runs fn on this goroutine if it has the tree, or can have it because no loop is running.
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

// Look runs fn on the goroutine that has the tree, and returns when that is done. If the program ends before it is the
// turn of fn, it does not run. It is for what changes nothing.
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

// Do is [Root.Look] for what changes something. In a root that is driven by hand, that is on the screen when this
// returns, unless it is called from inside of what the root is doing.
func (r *Root) Do(fn func()) {
	r.Look(func() {
		fn()
		r.unsettled = true
	})
	if r.driven() && !r.mine() {
		r.Flush()
	}
}

// Post runs fn on the goroutine that has the tree, some time soon.
func (r *Root) Post(fn func()) { r.queue.push(call(fn)) }

// within runs fn on another goroutine, and reports whether it has returned within the time d.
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

// sync runs fn, which renders something, and draws what comes of it, for state.FlushSync. In the middle of a frame that
// is left to the frame.
func (r *Root) sync(fn func()) {
	r.Look(func() {
		fn()
		if r.terminal != nil && !r.stopped() {
			r.draw(0)
		}
	})
}
