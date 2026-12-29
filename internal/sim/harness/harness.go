// Package harness provides test drivers for Matrix applications: synchronous
// step-by-step execution ([Harness]), concurrent terminal I/O ([Live]), and
// terminal-emulator verification ([Stage]). It backs the corresponding types in
// package utility.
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

// Options configures a test driver, mirroring utility.Options.
type Options struct {
	App      app.Options    // root options; App.Terminal is ignored
	Terminal *term.Terminal // target terminal; nil allocates a new terminal using App.Size
	Clock    *clock.Clock   // fake clock; optional only for [Live]
	Probe    bool           // probe terminal capabilities instead of copying them directly
}

// terminal returns o.Terminal, or a new terminal sized from o.App.Size (default 80x24).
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

// know populates o.App.Capabilities from t unless the caller supplied capabilities or env.
func (o *Options) know(t *term.Terminal) {
	if o.App.Capabilities == nil && o.App.Env == nil {
		caps := t.Capabilities()
		o.App.Capabilities = &caps
		o.App.Env = []string{} // isolate simulated terminal from host test environment
	}
}

// Harness drives a Matrix application synchronously from the test goroutine.
type Harness struct {
	sim.TB
	root     *app.Root
	rt       *runtime.Root
	terminal *term.Terminal
	clock    *clock.Clock
	frame    time.Duration // target frame interval

	filter  func(event.Event) event.Event // user-supplied event filter, or nil
	resizes atomic.Int64                  // count of resize events delivered by the terminal

	info     element.ErrorInfo // stack info for the fatal uncaught error
	expected bool              // true when the test supplies OnUncaughtError
	told     bool              // true once the fatal error has been reported to sim.TB
}

// Render mounts node in a [Harness] and registers cleanup to unmount it when tb ends.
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

// frameTime returns the interval between frames for fps, defaulting to 60 FPS and capping at 1000 FPS.
func frameTime(fps int) time.Duration {
	if fps <= 0 {
		fps = 60
	}
	return time.Second / time.Duration(min(fps, 1000))
}

// Root returns the mounted [app.Root].
func (h *Harness) Root() *app.Root { return h.root }

// Clock returns the simulated clock driving h.
func (h *Harness) Clock() *clock.Clock { return h.clock }

// Terminal returns the in-memory terminal backing h.
func (h *Harness) Terminal() *term.Terminal { return h.terminal }

// Screen returns the current rendered screen buffer.
func (h *Harness) Screen() *graphics.Buffer { return h.rt.Screen() }

// Render replaces the mounted root element with node and renders it.
func (h *Harness) Render(node element.Node) {
	h.Helper()
	h.rt.Render(node)
	h.check()
}

// Act invokes fn and flushes any resulting updates.
// The tree lock is not held during fn, so fn may synchronize with background goroutines that access the tree.
func (h *Harness) Act(fn func()) {
	h.Helper()
	fn()
	h.rt.Flush()
	h.check()
}

// maxTimers caps chained timer firings within a single frame interval.
const maxTimers = 1000

// Advance steps the clock forward by d in frame-sized increments.
// Timers due within a frame flush at their exact deadlines so chained timers start from the right timestamp;
// frame-driven animations step once per frame.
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

// WaitFor polls ok while flushing tree updates until ok returns true, or fails the test after timeout.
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

// wait polls ok every millisecond until it returns true or timeout elapses.
func wait(timeout time.Duration, ok func() bool) bool {
	for start := time.Now(); !ok(); time.Sleep(time.Millisecond) {
		if time.Since(start) >= timeout {
			return false
		}
	}
	return true
}

// Resize changes the terminal dimensions and waits for the resize event to be processed.
func (h *Harness) Resize(size style.Size) {
	h.Helper()
	before := h.resizes.Load()
	h.terminal.SetSize(size)
	// Resize events arrive asynchronously from the terminal reader goroutine, which stops once the app exits.
	arrived := wait(patience, func() bool {
		h.rt.Flush()
		return h.resizes.Load() > before || !h.terminal.Raw()
	})
	if h.check() && !arrived {
		h.Fatalf("the program has not heard of the new size %dx%d within %v", size.W, size.H, patience)
	}
}

// receive intercepts dispatched events to track resizes before forwarding to h.filter.
func (h *Harness) receive(ev event.Event) event.Event {
	if _, ok := ev.(*event.ResizeEvent); ok {
		h.resizes.Add(1)
	}
	if h.filter == nil {
		return ev
	}
	return h.filter(ev)
}

// Unmount tears down the mounted tree.
func (h *Harness) Unmount() {
	h.Helper()
	h.rt.Unmount()
	h.check()
}

// failed reports whether the application terminated with an unexpected error.
func (h *Harness) failed() bool { return !h.expected && h.rt.Err() != nil }

// check reports any unexpected application error to sim.TB at most once and returns true if no failure occurred.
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

// gone returns a failure-message suffix noting that the application has already exited, or "" if still running.
func (h *Harness) gone() string {
	if h.terminal.Raw() {
		return ""
	}
	return " (the program has ended)"
}
