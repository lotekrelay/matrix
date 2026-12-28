// Package harness runs programs in tests: step by step in a [Harness], on goroutines of their own in a [Live], and
// against a terminal emulator in a [Stage]. It is behind the types of the same names in package utility.
package harness

import (
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/internal/sim/clock"
	"github.com/lotekrelay/matrix/internal/sim/term"
	"github.com/lotekrelay/matrix/style"
)

// Options is how a program is run. It has the parts of utility.Options.
type Options struct {
	App      app.Options    // Options of the root. Its Terminal is not used.
	Terminal *term.Terminal // Terminal to run on; nil is a new one of the size in App.
	Clock    *clock.Clock   // Clock to run on. Only a [Live] can do without.
	Probe    bool           // Has the program ask the terminal what it can do.
}

// terminal returns the terminal to run on.
func (o *Options) terminal() *term.Terminal {
	if o.Terminal != nil {
		return o.Terminal
	}
	size := o.App.Size
	if size.W <= 0 {
		size.W = 80
	}
	if size.H <= 0 {
		size.H = 24
	}
	return term.New(size)
}

// know gives the root what t can do, so that it has no need to find out. What the options say about that comes first.
func (o *Options) know(t *term.Terminal) {
	if o.App.Capabilities == nil && o.App.Env == nil {
		caps := t.Capabilities()
		o.App.Capabilities = &caps
		o.App.Env = []string{} // The environment of the test says nothing about this terminal.
	}
}

// Harness is a program that does what it is told, and nothing in between. It is for the goroutine of the test.
type Harness struct {
	sim.TB
	root     *app.Root
	rt       *runtime.Root
	terminal *term.Terminal
	clock    *clock.Clock
	frame    time.Duration // Time from one frame to the next.

	filter  func(event.Event) event.Event // The filter in the options, or nil.
	resizes atomic.Int64                  // How many new sizes have come from the terminal.

	info     element.ErrorInfo // Where the error comes from that has ended the program.
	expected bool              // The test takes care of such errors itself.
	told     bool              // The test has failed because of it.
}

// Render mounts node until the end of the test.
func Render(tb sim.TB, node element.Node, opts Options) *Harness {
	tb.Helper()
	h := &Harness{
		TB: tb, terminal: opts.terminal(), clock: opts.Clock, frame: frameTime(opts.App.FPS),
		filter: opts.App.Filter, expected: opts.App.OnUncaughtError != nil,
	}
	if opts.Probe && opts.App.Capabilities == nil {
		if err := probe(h.terminal, &opts.App); err != nil {
			tb.Fatalf("the terminal cannot be asked what it can do: %v", err)
		}
		opts.App.Env = nil
	}
	opts.know(h.terminal)
	opts.App.Terminal, opts.App.Clock = h.terminal, h.clock
	opts.App.Filter = h.receive
	if !h.expected {
		opts.App.OnUncaughtError = func(_ error, info element.ErrorInfo) { h.info = info }
	}
	root, err := app.CreateRoot(&opts.App)
	if err != nil {
		tb.Fatalf("the program cannot be started: %v", err)
		return h
	}
	h.root, h.rt = root, root.Read(runtime.Self)
	tb.Cleanup(func() {
		tb.Helper()
		h.Unmount()
	})
	h.rt.Render(node)
	if err := h.rt.Drive(); err != nil {
		tb.Fatalf("the program cannot be started: %v", err)
	}
	h.check()
	return h
}

// frameTime returns the time from one frame to the next at a rate that is 0 for the default one.
func frameTime(fps int) time.Duration {
	if fps <= 0 {
		fps = 60
	}
	return time.Second / time.Duration(min(fps, 1000))
}

// Root returns the root that the tree is mounted in.
func (h *Harness) Root() *app.Root { return h.root }

// Clock returns the clock that the tree runs on.
func (h *Harness) Clock() *clock.Clock { return h.clock }

// Terminal returns the terminal that the tree is drawn to.
func (h *Harness) Terminal() *term.Terminal { return h.terminal }

// Screen returns what is on the screen.
func (h *Harness) Screen() *graphics.Buffer { return h.rt.Screen() }

// Render shows node in place of what was mounted.
func (h *Harness) Render(node element.Node) {
	h.Helper()
	h.rt.Render(node)
	h.check()
}

// Act runs fn and draws what comes of it. The tree is not locked meanwhile, so that fn may wait for a goroutine that
// needs it.
func (h *Harness) Act(fn func()) {
	h.Helper()
	fn()
	h.rt.Flush()
	h.check()
}

// maxTimers is how many timers can come due one after the other before the next frame.
const maxTimers = 1000

// Advance moves the clock on by d, frame by frame. What a timer changes is rendered at the time that it is due, so that
// one that is set in answer to another one starts from there. Everything that moves does so once a frame.
func (h *Harness) Advance(d time.Duration) {
	h.Helper()
	h.rt.Flush()
	for d > 0 && h.rt.Err() == nil {
		step := min(d, h.frame)
		d -= step
		end := h.clock.Now().Add(step)
		for range maxTimers {
			due, ok := h.clock.NextDeadline()
			if !ok || !due.Before(end) {
				break
			}
			h.clock.Advance(due.Sub(h.clock.Now()))
			h.rt.Flush()
		}
		h.clock.Advance(end.Sub(h.clock.Now()))
		h.rt.Step(step)
	}
	h.check()
}

// WaitFor waits for work on other goroutines until ok returns true, and draws what comes of it meanwhile. It fails the
// test if that takes longer than timeout.
func (h *Harness) WaitFor(ok func() bool, timeout time.Duration) {
	h.Helper()
	done := wait(timeout, func() bool {
		h.rt.Flush()
		return h.failed() || ok()
	})
	if h.check() && !done {
		h.Fatalf("what the test waits for has not happened within %v%s\n%s", timeout, h.gone(), show(h.Screen()))
	}
}

// wait calls ok until it returns true, and reports whether it has done so within the time timeout.
func wait(timeout time.Duration, ok func() bool) bool {
	for start := time.Now(); !ok(); time.Sleep(time.Millisecond) {
		if time.Since(start) >= timeout {
			return false
		}
	}
	return true
}

// Resize gives the terminal another size.
func (h *Harness) Resize(size style.Size) {
	h.Helper()
	before := h.resizes.Load()
	h.terminal.SetSize(size)
	// The news comes by way of the goroutine that reads from the terminal. There is none if the program has ended.
	arrived := wait(patience, func() bool {
		h.rt.Flush()
		return h.resizes.Load() > before || !h.terminal.Raw()
	})
	if h.check() && !arrived {
		h.Fatalf("the program has not heard of the new size %dx%d within %v", size.W, size.H, patience)
	}
}

// receive gets every event before the tree does.
func (h *Harness) receive(ev event.Event) event.Event {
	if _, ok := ev.(*event.ResizeEvent); ok {
		h.resizes.Add(1)
	}
	if h.filter == nil {
		return ev
	}
	return h.filter(ev)
}

// Unmount unmounts the tree before the test is over.
func (h *Harness) Unmount() {
	h.Helper()
	h.rt.Unmount()
	h.check()
}

// failed reports whether an error has ended the program that the test does not expect.
func (h *Harness) failed() bool { return !h.expected && h.rt.Err() != nil }

// check fails the test if [Harness.failed], but only once. It reports whether all is well.
func (h *Harness) check() bool {
	h.Helper()
	if !h.failed() {
		return true
	}
	if !h.told {
		h.told = true
		h.Fatalf("the program has failed: %v%s", h.rt.Err(), trace(h.info))
	}
	return false
}

// gone returns a remark for a failure if the program has ended, which may be the reason for it.
func (h *Harness) gone() string {
	if h.terminal.Raw() {
		return ""
	}
	return " (the program has ended)"
}
