package session

import (
	"bytes"
	"errors"
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/internal/tty"
)

// Message is a value delivered to the callback passed to [Session.Start].
// Concrete message types are:
//
//   - [*event.KeyEvent], [*event.MouseEvent], [*event.WheelEvent],
//     [*event.ClipboardEvent] (pasted text), and [input.LineFeed].
//   - Any additional [event.Event] returned by a terminal's ReadEvents method.
//   - [input.WindowFocus].
//   - [*event.ResizeEvent] carrying the effective terminal size. When Resumed is
//     true, the caller must call [Session.Resumed] and repaint from scratch.
//   - [input.GraphicsReply] for image IDs other than [ProbeImage].
//   - [CapsFound], [SuspendAsked], and [InputEnded] (always the final message).
//
// All other terminal protocol replies are consumed internally by the session.
type Message = any

// CapsFound signals that new terminal capabilities arrived and can be applied with [Session.Adopt].
type CapsFound struct{}

// SuspendAsked signals a pending suspend request. The caller should invoke
// [Session.SuspendAsked] promptly, or the session suspends automatically after a
// short grace period.
type SuspendAsked struct{}

// InputEnded signals that terminal input has ended. It is not sent if the session
// was already closed.
type InputEnded struct {
	Err      error // Error returned by the terminal's Read.
	Signaled bool  // True if Err resulted from a termination signal.
}

type chunk struct {
	data   []byte
	at     time.Time
	events []event.Event // Structured events collected after data.
	err    error
}

// read starts a reader goroutine and a parser/delivery goroutine so blocking
// reads stay decoupled from event delivery, resizes, and signals.
func (s *Session) read(deliver func(Message)) {
	chunks := make(chan chunk, 32)
	go s.readChunks(chunks)
	go s.deliver(chunks, deliver)
}

func (s *Session) readChunks(chunks chan<- chunk) {
	buf := make([]byte, 4096)
	for {
		n, err := s.term.Read(buf)
		c := chunk{data: bytes.Clone(buf[:n]), at: time.Now(), err: err}
		if s.events != nil {
			c.events = s.events.ReadEvents()
		}
		if n == 0 && len(c.events) == 0 && err == nil {
			continue
		}
		select {
		case chunks <- c:
		case <-s.inputStop:
			return
		}
		if err != nil {
			return
		}
	}
}

func (s *Session) deliver(chunks <-chan chunk, deliver func(Message)) {
	defer close(s.inputDone)
	parser := input.Parser{CursorQueries: s.cursorQueries, Piped: s.piped()}
	take := func(msgs []any) {
		for _, msg := range msgs {
			if msg = s.receive(msg); msg != nil {
				deliver(msg)
			}
		}
	}
	// Fires when an incomplete escape sequence times out as a standalone Escape key.
	escape := time.NewTimer(input.EscapeTimeout)
	escape.Stop()
	defer escape.Stop()
	resizes := s.term.ResizeCh()
	for {
		select {
		case <-s.inputStop:
			return

		case ev, ok := <-resizes:
			if !ok {
				resizes = nil
				continue
			}
			s.deliverResize(ev, deliver)

		case <-s.resumed:
			size, _ := s.term.Size()
			s.deliverResize(event.ResizeEvent{Size: size, Resumed: true}, deliver)

		case <-s.suspend:
			deliver(SuspendAsked{})

		case <-escape.C:
			take(parser.Flush(time.Now()))

		case c := <-chunks:
			// Structured events do not disturb a pending byte-stream escape sequence.
			if len(c.data) > 0 {
				take(parser.Feed(c.data, c.at))
				if parser.Pending() {
					escape.Reset(input.EscapeTimeout)
				} else {
					escape.Stop()
				}
			}
			for _, ev := range c.events {
				if focus, ok := ev.(*tty.WindowFocus); ok {
					deliver(input.WindowFocus{Focused: focus.Focused})
				} else {
					deliver(ev)
				}
			}
			if c.err != nil {
				if parser.Pending() {
					take(parser.Flush(time.Now()))
				}
				deliver(InputEnded{Err: c.err, Signaled: errors.Is(c.err, s.cfg.Signaled)})
				return
			}
		}
	}
}

func (s *Session) deliverResize(ev event.ResizeEvent, deliver func(Message)) {
	ev.Size = s.fit(ev.Size)
	if ev.TimeStamp.IsZero() {
		ev.TimeStamp = time.Now()
	}
	deliver(&ev)
}

// piped reports whether input comes from a file or pipe rather than a terminal.
func (s *Session) piped() bool { return s.dev != nil && s.dev.tty.Piped() }

// receive handles internal protocol replies and returns the message to deliver, or nil.
func (s *Session) receive(msg any) Message {
	news := false
	switch msg := msg.(type) {
	case input.CursorPosition, input.CursorColor, input.Clipboard:
		s.answer(msg)
	case input.DeviceAttributes:
		news = s.closeQuery(msg)
	case input.GraphicsReply:
		if msg.Image != ProbeImage {
			return msg
		}
		news = s.learn(msg)
	case input.ModeReport, input.KeyboardFlags, input.TerminalName, input.ForegroundColor, input.BackgroundColor,
		input.CellSize, input.ColorScheme:
		news = s.learn(msg)
	default:
		return msg
	}
	if news {
		return CapsFound{}
	}
	return nil
}

// learn feeds a capability reply to the prober and reports whether [CapsFound] should be emitted.
func (s *Session) learn(msg any) (news bool) {
	caps := s.Caps()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prober == nil {
		s.prober = newProber(caps)
	}
	if !s.prober.take(msg) {
		return false
	}
	s.learned = true
	return !s.probing
}

// askSuspend queues a [SuspendAsked] notification and reports whether input delivery is still active.
func (s *Session) askSuspend() bool {
	select {
	case <-s.inputDone:
		return false
	default:
	}
	notify(s.suspend)
	return true
}

// notify performs a non-blocking send on ch.
func notify(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
