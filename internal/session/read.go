package session

import (
	"bytes"
	"errors"
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/input"
	"github.com/lotekrelay/matrix/internal/tty"
)

// Message is one of these:
//
//   - [*event.KeyEvent], [*event.MouseEvent], [*event.WheelEvent], [*event.ClipboardEvent] for pasted text, and
//     [input.LineFeed].
//   - Any other [event.Event] that a terminal has among its ReadEvents.
//   - [input.WindowFocus].
//   - [*event.ResizeEvent], with the size that counts. After one that is Resumed, [Session.Resumed] is to be called
//     and everything to be drawn anew.
//   - [input.GraphicsReply] about an image other than [ProbeImage].
//   - [CapsFound], [SuspendAsked], and [InputEnded] as the last one.
//
// All other replies are for the session itself.
type Message = any

// CapsFound says that the terminal has told something about itself, which [Session.Adopt] puts into effect.
type CapsFound struct{}

// SuspendAsked says that a signal wants the process to stop. The program answers with [Session.SuspendAsked] within a
// moment, or is stopped without having put its screen in order.
type SuspendAsked struct{}

// InputEnded says that there is no more input. None is sent if the session was closed before.
type InputEnded struct {
	Err      error // What the terminal's Read has returned.
	Signaled bool  // It was a signal to end the process.
}

// chunk is what one Read has returned.
type chunk struct {
	data   []byte
	at     time.Time
	events []event.Event // What came after data.
	err    error
}

// read starts the goroutines for input: one that waits in Read, and one that parses and delivers. A program that is
// slow to take events is so kept from missing the resizes and signals in between, and input is read while it is busy.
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
	// escape is over when the start of an escape sequence is a key by itself.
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
			// Events beside the bytes leave the start of a sequence alone.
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

// piped reports whether the input is a file or a pipe rather than a terminal or a connection.
func (s *Session) piped() bool { return s.dev != nil && s.dev.tty.Piped() }

// receive returns what to deliver for msg, or nil if it was for the session.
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

// learn takes in what the terminal says about itself, and reports whether there is something to adopt.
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

// askSuspend has the program be told that it is to stop, and reports whether it can be.
func (s *Session) askSuspend() bool {
	select {
	case <-s.inputDone:
		return false
	default:
	}
	notify(s.suspend)
	return true
}

// notify puts a token into ch if it has none.
func notify(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
