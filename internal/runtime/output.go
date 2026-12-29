package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/internal/session"
)

// outputPatience is the maximum time to wait for an in-flight frame write
// before skipping a frame or lending the terminal.
const outputPatience = 250 * time.Millisecond

// keptOutput is the maximum frame buffer capacity retained for reuse.
const keptOutput = 8 << 20

// output writes encoded frames on a dedicated goroutine so a slow or blocked
// terminal does not stall the main loop. At most one frame is in flight at a time.
type output struct {
	slot   chan []byte   // Holds the reusable output buffer when idle.
	frames chan []byte   // Carries the next encoded frame to the writer goroutine.
	over   chan struct{} // Closed when the writer goroutine exits.
}

// startOutput spawns a background frame writer for s, invoking done with the
// write error after each frame completes.
func startOutput(s *session.Session, done func(err error)) *output {
	o := &output{slot: make(chan []byte, 1), frames: make(chan []byte, 1), over: make(chan struct{})}
	o.slot <- nil
	go func() {
		defer close(o.over)
		for frame := range o.frames {
			err := s.WriteFrame(frame)
			if cap(frame) > keptOutput {
				frame = nil
			}
			o.slot <- frame[:0]
			done(err)
		}
	}()
	return o
}

// ready reports whether the writer can accept a new frame without blocking.
func (o *output) ready() bool { return o == nil || len(o.slot) > 0 }

// wait blocks up to patience until the writer is idle and reports whether it
// became ready.
func (o *output) wait(patience time.Duration) bool {
	if o.ready() {
		return true
	}
	timeout := time.NewTimer(patience)
	defer timeout.Stop()
	select {
	case memory := <-o.slot:
		o.slot <- memory
		return true
	case <-timeout.C:
		return false
	}
}

// close signals the writer goroutine to stop after any in-flight frame finishes
// and waits up to d for it to exit.
func (o *output) close(d time.Duration) {
	close(o.frames)
	timeout := time.NewTimer(d)
	defer timeout.Stop()
	select {
	case <-o.over:
	case <-timeout.C:
	}
}

// wrote records the first terminal write error and stops the program on failure.
func (r *Root) wrote(err error) {
	if err == nil {
		return
	}
	r.mu.Lock()
	if r.writeErr == nil {
		r.writeErr = err
	}
	r.mu.Unlock()
	r.stop()
}
