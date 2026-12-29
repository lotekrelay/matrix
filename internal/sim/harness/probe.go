package harness

import (
	"io"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/internal/sim/term"
)

// probe runs terminal capability detection on t and records the detected capabilities on t.
// Manually driven roots skip startup probing, so this mirrors what the main run loop does before the first frame.
func probe(t *term.Terminal, opts *app.Options) error {
	early := t.TakeInput() // preserve pre-queued test input for the application
	defer func() {
		for _, data := range early {
			t.PushInput(data)
		}
	}()
	s, err := session.New[app.Capabilities, app.Modes](&asked{Terminal: t, over: make(chan struct{})}, session.Config{
		Env: opts.Env, Profile: session.Profile(opts.ColorProfile), ProbeTimeout: opts.ProbeTimeout,
		Modes: session.ModesOf(opts.Modes),
	})
	if err != nil {
		return err
	}
	defer s.Close(nil)
	if err := s.Start(func(session.Message) {}); err != nil {
		return err
	}
	s.Probe()
	return nil
}

// asked wraps a [term.Terminal] for the duration of a capability probe.
// Closing it unblocks Read with [io.EOF] without closing the underlying terminal.
type asked struct {
	*term.Terminal
	once  sync.Once
	over  chan struct{}
	input []byte // unread bytes drained from the terminal
}

func (a *asked) Read(p []byte) (int, error) {
	for len(a.input) == 0 {
		select {
		case <-a.over:
			return 0, io.EOF
		default:
		}
		for _, data := range a.TakeInput() {
			a.input = append(a.input, data...)
		}
		if len(a.input) == 0 {
			time.Sleep(time.Millisecond)
		}
	}
	n := copy(p, a.input)
	a.input = a.input[n:]
	return n, nil
}

func (a *asked) Close() error {
	a.once.Do(func() { close(a.over) })
	return nil
}
