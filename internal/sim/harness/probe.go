package harness

import (
	"io"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/internal/sim/term"
)

// probe asks t what it can do, which t knows from then on. A root that is driven by hand does not ask by itself, so
// this does what one with a loop does before its first frame.
func probe(t *term.Terminal, opts *app.Options) error {
	early := t.TakeInput() // It is for the program.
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

// asked is a terminal for as long as it is asked what it can do. Closing it leaves the terminal itself open, with
// nobody left who waits in Read.
type asked struct {
	*term.Terminal
	once  sync.Once
	over  chan struct{}
	input []byte // What was taken from the terminal and not read yet.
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
