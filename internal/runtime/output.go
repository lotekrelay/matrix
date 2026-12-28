package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/internal/session"
)

// outputPatience is how long to wait for the terminal to take a frame before going on without it.
const outputPatience = 250 * time.Millisecond

// keptOutput is up to how many bytes the memory of a frame is kept.
const keptOutput = 8 << 20

// output writes frames on a goroutine of its own, so that a terminal that is slow, or has stopped to read, does not
// hold up the loop. There is one frame on its way at a time.
type output struct {
	slot   chan []byte   // Has the memory for the next frame in it when none is on its way.
	frames chan []byte   // The frame to write.
	over   chan struct{} // Closed when the goroutine has ended.
}

// startOutput starts to write to s. After every frame it calls done with what has come of it.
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

// ready reports whether another frame can be sent.
func (o *output) ready() bool { return o == nil || len(o.slot) > 0 }

// wait waits until another frame can be sent, but no longer than patience, and reports whether it can.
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

// close ends the goroutine once the frame that is on its way is written, and waits for that for the time d.
func (o *output) close(d time.Duration) {
	close(o.frames)
	timeout := time.NewTimer(d)
	defer timeout.Stop()
	select {
	case <-o.over:
	case <-timeout.C:
	}
}

// wrote takes in what has come of writing to the terminal. If that is gone, the program ends.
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
