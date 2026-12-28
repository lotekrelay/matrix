package harness

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/internal/sim/term"
	"github.com/lotekrelay/matrix/internal/sim/vt"
	"github.com/lotekrelay/matrix/style"
)

const (
	patience  = 5 * time.Second  // How long what should happen right away may take.
	stopGrace = 10 * time.Second // How long a program may take to end.
)

// Live is a program that runs on goroutines of its own, reading and writing bytes as it does in a terminal. Its methods
// are for the goroutine of the test.
type Live struct {
	sim.TB
	root     *app.Root
	rt       *runtime.Root
	terminal *tapped
	screen   *vt.Machine

	cancel   context.CancelFunc
	stopped  bool          // By Stop, rather than by itself.
	expected bool          // The test takes care of errors that nothing catches.
	told     bool          // The test has got the error.
	done     chan struct{} // Closed when the program has ended, after which there are:
	err      error
	panicked any // What it has panicked with, if the options ask for that.
}

// Run runs node until the end of the test. It makes screen as large as the terminal and has it show the output.
func Run(tb sim.TB, node element.Node, opts Options, screen *vt.Machine) *Live {
	tb.Helper()
	terminal := &tapped{Terminal: opts.terminal()}
	ctx, cancel := context.WithCancel(context.Background())
	l := &Live{
		TB: tb, terminal: terminal, screen: screen, cancel: cancel, done: make(chan struct{}),
		expected: opts.App.OnUncaughtError != nil,
	}
	size, _ := terminal.Size()
	screen.Resize(size)
	opts.App.Terminal = terminal
	if opts.Clock != nil {
		opts.App.Clock = opts.Clock
	}
	if !opts.Probe {
		opts.know(terminal.Terminal)
		opts.App.ProbeTimeout = -1
	}
	root, err := app.CreateRoot(&opts.App)
	if err != nil {
		cancel()
		close(l.done)
		tb.Fatalf("the program cannot be started: %v", err)
		return l
	}
	l.root, l.rt = root, root.Read(runtime.Self)
	root.Render(node)
	go func() {
		defer close(l.done)
		defer func() { l.panicked = recover() }()
		l.err = root.Run(ctx)
	}()
	tb.Cleanup(l.end)
	return l
}

// Root returns the root of the program.
func (l *Live) Root() *app.Root { return l.root }

// Terminal returns the terminal that the program runs on.
func (l *Live) Terminal() *term.Terminal { return l.terminal.Terminal }

// Input sends bytes to the program as if the terminal did.
func (l *Live) Input(data string) { l.terminal.PushInput([]byte(data)) }

// Show brings the screen up to date with what the program has written by now.
func (l *Live) Show() { l.screen.Feed(l.terminal.take()) }

// Resize gives the terminal another size.
func (l *Live) Resize(size style.Size) {
	l.Show() // It was written for the old size.
	l.screen.Resize(size)
	l.terminal.SetSize(size)
}

// WaitFor waits until ok returns true, and fails the test if that takes longer than timeout.
func (l *Live) WaitFor(ok func() bool, timeout time.Duration) {
	l.Helper()
	if !wait(timeout, ok) {
		l.Fatalf("what the test waits for has not happened within %v%s\n%s", timeout, l.gone(), l.shown())
	}
}

// WaitText waits until want is on the screen. It fails the test if that takes too long, or if the program has ended
// without showing it.
func (l *Live) WaitText(want string) {
	l.Helper()
	isShown := func() bool {
		l.Show()
		return strings.Contains(l.screen.String(), want)
	}
	wait(patience, func() bool {
		ended := l.ended() // What was written before that is all there is.
		return isShown() || ended
	})
	if !isShown() {
		l.Fatalf("%q is not on the screen%s\n%s", want, l.gone(), l.shown())
	}
}

// Wait waits for the program to end by itself, and returns its error. It fails the test if that takes longer than
// timeout.
func (l *Live) Wait(timeout time.Duration) error {
	l.Helper()
	if !wait(timeout, l.ended) {
		l.Fatalf("the program has not ended within %v\n%s", timeout, l.shown())
		return context.DeadlineExceeded
	}
	return l.result()
}

// Stop ends the program and returns its error. That it was stopped is none.
func (l *Live) Stop() error {
	l.Helper()
	if !l.halt() {
		return context.DeadlineExceeded
	}
	return l.result()
}

// halt ends the program. If that takes too long it fails the test, and returns false.
func (l *Live) halt() bool {
	l.Helper()
	l.stopped = l.stopped || !l.ended()
	l.cancel()
	if !wait(stopGrace, l.ended) {
		l.Fatalf("the program does not end: something in it has not returned for %v\n%s", stopGrace, l.shown())
		return false
	}
	return true
}

// end ends the program with the test, which fails if the program has failed and the test does not know.
func (l *Live) end() {
	l.Helper()
	switch {
	case !l.halt() || l.told:
	case l.panicked != nil:
		l.Fatalf("the program has panicked: %v", l.panicked)
	case !l.expected && l.rt.Err() != nil:
		l.Fatalf("the program has failed: %v", l.err)
	}
}

// result returns the error of the program, which has ended. If the program was to panic, that happens here, where the
// test can deal with it.
func (l *Live) result() error {
	l.told = true
	if l.panicked != nil {
		panic(l.panicked)
	}
	if l.stopped && errors.Is(l.err, context.Canceled) {
		return nil
	}
	return l.err
}

// ended reports whether the program has.
func (l *Live) ended() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

// gone returns a remark for a failure if the program has ended, which may be the reason for it.
func (l *Live) gone() string {
	switch {
	case !l.ended():
		return ""
	case l.panicked != nil:
		return fmt.Sprintf(" (the program has panicked: %v)", l.panicked)
	case l.err != nil:
		return fmt.Sprintf(" (the program has ended: %v)", l.err)
	}
	return " (the program has ended)"
}

func (l *Live) shown() string {
	l.Show()
	return show(l.screen.Buffer)
}

// tapped is a terminal whose output is kept for a screen as well, whatever the test does with it.
type tapped struct {
	*term.Terminal
	mu     sync.Mutex
	output strings.Builder
}

func (t *tapped) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.output.Write(p)
	t.mu.Unlock()
	return t.Terminal.Write(p)
}

// take returns what was written since the last call.
func (t *tapped) take() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	output := t.output.String()
	t.output.Reset()
	return output
}
