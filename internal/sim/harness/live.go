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
	patience  = 5 * time.Second  // timeout for operations expected to complete promptly
	stopGrace = 10 * time.Second // timeout for graceful shutdown
)

// Live runs a Matrix application in a background goroutine over an in-memory byte stream.
// Its methods must be called from the test goroutine.
type Live struct {
	sim.TB
	root     *app.Root
	rt       *runtime.Root
	terminal *tapped
	screen   *vt.Machine

	cancel   context.CancelFunc
	stopped  bool          // true if halted via Stop rather than natural exit
	expected bool          // true when the test supplies OnUncaughtError
	told     bool          // true once result has been delivered to the caller
	done     chan struct{} // closed when root.Run returns; guards err and panicked
	err      error
	panicked any // recovered panic value from root.Run, if any
}

// Run starts node in a background goroutine, resizes screen to match the terminal, and registers cleanup to stop it when tb ends.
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

// Root returns the running [app.Root].
func (l *Live) Root() *app.Root { return l.root }

// Terminal returns the in-memory terminal backing l.
func (l *Live) Terminal() *term.Terminal { return l.terminal.Terminal }

// Input pushes raw input bytes to the application's terminal.
func (l *Live) Input(data string) { l.terminal.PushInput([]byte(data)) }

// Show feeds any buffered terminal output into the virtual screen.
func (l *Live) Show() { l.screen.Feed(l.terminal.take()) }

// Resize updates the virtual screen and terminal dimensions to size.
func (l *Live) Resize(size style.Size) {
	l.Show() // flush output produced at the previous size before resizing
	l.screen.Resize(size)
	l.terminal.SetSize(size)
}

// WaitFor polls ok until it returns true, or fails the test after timeout.
func (l *Live) WaitFor(ok func() bool, timeout time.Duration) {
	l.Helper()
	if !wait(timeout, ok) {
		l.Fatalf("what the test waits for has not happened within %v%s\n%s", timeout, l.gone(), l.shown())
	}
}

// WaitText waits until want appears on the screen, failing the test on timeout or if the application exits first.
func (l *Live) WaitText(want string) {
	l.Helper()
	isShown := func() bool {
		l.Show()
		return strings.Contains(l.screen.String(), want)
	}
	wait(patience, func() bool {
		ended := l.ended() // sample exit state before draining output so final writes are not missed
		return isShown() || ended
	})
	if !isShown() {
		l.Fatalf("%q is not on the screen%s\n%s", want, l.gone(), l.shown())
	}
}

// Wait blocks until the application exits and returns its error, failing the test if timeout elapses first.
func (l *Live) Wait(timeout time.Duration) error {
	l.Helper()
	if !wait(timeout, l.ended) {
		l.Fatalf("the program has not ended within %v\n%s", timeout, l.shown())
		return context.DeadlineExceeded
	}
	return l.result()
}

// Stop cancels the application, waits for it to exit, and returns its error (treating [context.Canceled] as nil).
func (l *Live) Stop() error {
	l.Helper()
	if !l.halt() {
		return context.DeadlineExceeded
	}
	return l.result()
}

// halt cancels the application and waits for shutdown, failing the test and returning false on timeout.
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

// end runs during test cleanup to stop the application and report any unhandled panic or error.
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

// result returns the exited application's error, re-panicking on the test goroutine if root.Run panicked.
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

// ended reports whether root.Run has returned.
func (l *Live) ended() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

// gone returns a failure-message suffix describing why the application exited, or "" if it is still running.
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

// tapped tees writes to a [term.Terminal] into a separate buffer for [Live.Show] so test reads of Output do not interfere.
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

// take returns and clears all output captured since the previous call.
func (t *tapped) take() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	output := t.output.String()
	t.output.Reset()
	return output
}
