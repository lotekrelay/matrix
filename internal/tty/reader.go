package tty

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/event"
)

// source is where the bytes of a terminal come from.
type source interface {
	// read is called by one goroutine at a time. If wake stops it, or was called since the last read, it returns
	// errWoken and has taken no input.
	read(p []byte) (int, error)
	// wake stops the running read. On some systems it misses one that is just starting.
	wake()
	// close frees what the source needs beside the input itself. No read is running, and none follows.
	close()
}

// eventSource is a source with input that is not bytes.
type eventSource interface {
	source
	events() []event.Event
}

const (
	pauseGrace   = 50 * time.Millisecond // How long to wait for a read that does not stop.
	wakeInterval = 10 * time.Millisecond // How often to wake a read that may have missed it.
)

// reader reads from a source, with pauses and an end that others decide on.
type reader struct {
	src    source
	readMu sync.Mutex // Held by read.

	mu      sync.Mutex
	paused  chan struct{} // Closed when the pause is over, nil if there is none.
	idle    chan struct{} // Closed once the paused read takes no more input, nil after that.
	err     error         // What the input has ended with.
	ended   chan struct{} // Closed when err is set.
	stopped chan struct{} // Closed once no read is running after the end.
	closed  bool
}

func newReader(src source) *reader {
	return &reader{src: src, ended: make(chan struct{}), stopped: make(chan struct{})}
}

func (r *reader) read(p []byte) (int, error) {
	r.readMu.Lock()
	defer r.readMu.Unlock()
	for {
		if err := r.await(); err != nil {
			return 0, err
		}
		if n, err := r.src.read(p); !errors.Is(err, errWoken) {
			return n, err
		}
	}
}

// await waits while the input is paused. It returns the error that the input has ended with, if it has.
func (r *reader) await() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for r.paused != nil && r.err == nil {
		r.markIdle()
		paused := r.paused
		r.mu.Unlock()
		select {
		case <-paused:
		case <-r.ended:
		}
		r.mu.Lock()
	}
	return r.err
}

// markIdle tells pause that the read has stopped. The caller holds mu.
func (r *reader) markIdle() {
	if r.idle != nil {
		close(r.idle)
		r.idle = nil
	}
}

func (r *reader) pause() {
	r.mu.Lock()
	if r.err != nil || r.paused != nil {
		r.mu.Unlock()
		return
	}
	idle := make(chan struct{})
	r.idle, r.paused = idle, make(chan struct{})
	r.mu.Unlock()
	if r.readMu.TryLock() {
		// No read is running, and one that starts finds the input paused.
		r.readMu.Unlock()
		return
	}
	r.wakeUntil(idle, pauseGrace)
}

func (r *reader) resume() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.paused != nil {
		r.markIdle()
		close(r.paused)
		r.paused = nil
	}
}

// end ends the input with err, unless it has ended already. The channel it returns is closed once no read is running.
func (r *reader) end(err error) <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.stopped
	}
	r.err = err
	close(r.ended)
	r.markIdle()
	go func() {
		r.readMu.Lock()
		defer r.readMu.Unlock()
		close(r.stopped)
	}()
	go r.wakeUntil(r.stopped, closeGrace)
	return r.stopped
}

// wakeUntil stops the running read, for which it waits until done is closed or grace has passed.
func (r *reader) wakeUntil(done <-chan struct{}, grace time.Duration) {
	timeout := time.NewTimer(grace)
	defer timeout.Stop()
	retry := time.NewTicker(wakeInterval)
	defer retry.Stop()
	for {
		r.wake()
		select {
		case <-done:
			return
		case <-timeout.C:
			return
		case <-retry.C:
		}
	}
}

func (r *reader) wake() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.closed {
		r.src.wake()
	}
}

func (r *reader) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	r.src.close()
}

// stream is a source for any [io.Reader]. It reads on a goroutine of its own, so that waiting for it can always be
// stopped. The read itself is stopped too if the reader has a SetReadDeadline that works. If not, what it returns is
// for the next call of read.
type stream struct {
	in      io.Reader // Nil if there is no input.
	woken   chan struct{}
	running chan struct{} // Closed when the running read has set data and err, nil if there is none.
	data    []byte
	err     error
}

func newStream(in io.Reader) *stream {
	return &stream{in: in, woken: make(chan struct{}, 1)}
}

func (s *stream) read(p []byte) (int, error) {
	if s.running == nil && len(s.data) == 0 && s.err == nil && s.in != nil {
		s.start(len(p))
	}
	if s.running != nil || s.in == nil {
		select {
		case <-s.running:
			s.running = nil
		case <-s.woken:
			s.interrupt()
			return 0, errWoken
		}
	}
	n := copy(p, s.data)
	s.data = s.data[n:]
	if len(s.data) > 0 {
		return n, nil
	}
	err := s.err
	s.err = nil
	return n, err
}

// start reads up to size bytes in the background.
func (s *stream) start(size int) {
	done, buf := make(chan struct{}), make([]byte, size)
	s.running = done
	go func() {
		defer close(done)
		n, err := s.in.Read(buf)
		s.data, s.err = buf[:n], err
	}()
}

// interrupt stops the running read, if the reader can do that.
func (s *stream) interrupt() {
	in, ok := s.in.(interface{ SetReadDeadline(time.Time) error })
	if !ok || s.running == nil || in.SetReadDeadline(time.Now()) != nil {
		return
	}
	<-s.running
	s.running = nil
	_ = in.SetReadDeadline(time.Time{})
	if errors.Is(s.err, os.ErrDeadlineExceeded) {
		s.err = nil
	}
}

func (s *stream) wake() {
	select {
	case s.woken <- struct{}{}:
	default:
	}
}

func (s *stream) close() {}
