package tty

import (
	"errors"
	"io"
	"os"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/event"
)

// source is a cancelable input byte source for a reader.
type source interface {
	// read blocks for input; it is called by at most one goroutine at a time.
	// If interrupted by wake (or if wake was called since the previous read), it returns errWoken without consuming input.
	read(p []byte) (int, error)
	// wake interrupts an in-flight read. On some platforms a wake can race with a read that is just starting.
	wake()
	// close releases auxiliary resources (such as wake handles). Called only after all reads have stopped.
	close()
}

// eventSource is a source that also produces structured non-byte events.
type eventSource interface {
	source
	events() []event.Event
}

const (
	pauseGrace   = 50 * time.Millisecond // Maximum wait for an in-flight read to pause.
	wakeInterval = 10 * time.Millisecond // Retry interval when waking a read that may have raced with wake.
)

// reader wraps a source with support for external pausing and shutdown.
type reader struct {
	src    source
	readMu sync.Mutex // Serializes calls to read.

	mu      sync.Mutex
	paused  chan struct{} // Non-nil while paused; closed on resume.
	idle    chan struct{} // Closed when the paused read loop reaches await; nil once signaled.
	err     error         // Terminal error set by end.
	ended   chan struct{} // Closed when err is set.
	stopped chan struct{} // Closed after end once no read is in flight.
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

// await blocks while paused and returns the shutdown error if end was called.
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

// markIdle notifies pause that the read loop is idle. Caller must hold r.mu.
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
		// No read is in flight; any subsequent read will block in await.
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

// end permanently stops reads with err and returns a channel closed once no read is in flight.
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

// wakeUntil repeatedly wakes the source until done closes or grace elapses.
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

// stream adapts an arbitrary [io.Reader] to source by running reads in a background goroutine.
// If the underlying reader supports SetReadDeadline, interrupt cancels the in-flight read;
// otherwise its result is buffered for the next read call.
type stream struct {
	in      io.Reader // Nil when no input stream is configured.
	woken   chan struct{}
	running chan struct{} // Closed when the background read writes data and err; nil when idle.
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

func (s *stream) start(size int) {
	done, buf := make(chan struct{}), make([]byte, size)
	s.running = done
	go func() {
		defer close(done)
		n, err := s.in.Read(buf)
		s.data, s.err = buf[:n], err
	}()
}

// interrupt cancels the background read via SetReadDeadline if the underlying reader supports it.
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
