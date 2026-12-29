package utility

import (
	"cmp"
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/sim/harness"
	emulator "github.com/lotekrelay/matrix/internal/sim/vt"
	"github.com/lotekrelay/matrix/style"
)

// TB is the subset of [*testing.T], [*testing.B], and [*testing.F] required by this package.
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
	Cleanup(func())
}

// Options configures [Render], [Run], and [NewStage]. A nil *Options defaults to an 80x24 terminal supporting all
// capabilities except graphics.
type Options struct {
	app.Options
	Terminal *Terminal // Terminal to attach; nil creates a new in-memory terminal.
	Clock    *Clock    // Clock to use; nil creates a new deterministic clock.
	Probe    bool      // Enables terminal capability probing on startup.
}

// Query matches mounted elements by one or more criteria. Zero-valued fields are ignored.
type Query struct {
	ID    string      // Exact element ID.
	Role  string      // ARIA role.
	Label string      // Accessible label.
	Text  string      // Substring contained in rendered text.
	State style.State // Required state flags (all specified flags must be set).
}

// Harness drives a mounted component tree synchronously without a real terminal. Actions flush and paint before
// returning, except asynchronous work on background goroutines (such as a state.Action), which can be awaited with
// [Harness.WaitFor].
type Harness struct{ h *harness.Harness }

// Render mounts node in a new [Harness] and registers automatic cleanup on tb.
func Render(tb TB, node element.Node, opts *Options) *Harness {
	tb.Helper()
	o := cmp.Or(opts, new(Options))
	return &Harness{harness.Render(tb, node, harness.Options{
		App: o.Options, Terminal: cmp.Or(o.Terminal, new(Terminal)).t,
		Clock: cmp.Or(o.Clock, NewClock(time.Time{})).c, Probe: o.Probe,
	})}
}

// Root returns the mounted [app.Root].
func (h *Harness) Root() *app.Root {
	return h.h.Root()
}

// Clock returns the [Clock] driving h.
func (h *Harness) Clock() *Clock {
	return &Clock{h.h.Clock()}
}

// Terminal returns the in-memory [Terminal] attached to h.
func (h *Harness) Terminal() *Terminal {
	return &Terminal{h.h.Terminal()}
}

// Screen returns the current rendered frame buffer.
func (h *Harness) Screen() *graphics.Buffer {
	return h.h.Screen()
}

// Get returns the unique element matching q, failing the test if zero or multiple elements match.
func (h *Harness) Get(q Query) *element.Host {
	h.h.Helper()
	return h.h.Get(harness.Query(q))
}

// Find returns all elements matching q in tree order.
func (h *Harness) Find(q Query) []*element.Host {
	h.h.Helper()
	return h.h.Find(harness.Query(q))
}

// ExpectText fails the test if want does not appear on the screen.
func (h *Harness) ExpectText(want string) {
	h.h.Helper()
	h.h.ExpectText(want)
}

// Render replaces the mounted tree with node and repaints.
func (h *Harness) Render(node element.Node) {
	h.h.Helper()
	h.h.Render(node)
}

// Act executes fn and flushes resulting updates and paint, analogous to React's act.
func (h *Harness) Act(fn func()) {
	h.h.Helper()
	h.h.Act(fn)
}

// Dispatch delivers ev into the mounted tree.
func (h *Harness) Dispatch(ev event.Event) {
	h.h.Helper()
	h.h.Dispatch(ev)
}

// Type synthesizes key press and release events for each character in text.
func (h *Harness) Type(text string) {
	h.h.Helper()
	h.h.Type(text)
}

// Press synthesizes a key press matching pattern (using [event.KeyEvent.Matches] syntax).
func (h *Harness) Press(pattern string) {
	h.h.Helper()
	h.h.Press(pattern)
}

// Release synthesizes a key release matching pattern.
func (h *Harness) Release(pattern string) {
	h.h.Helper()
	h.h.Release(pattern)
}

// Click clicks the center cell of host.
func (h *Harness) Click(host *element.Host) {
	h.h.Helper()
	h.h.Click(host)
}

// ClickAt clicks the cell at coordinate at.
func (h *Harness) ClickAt(at style.Point) {
	h.h.Helper()
	h.h.ClickAt(at)
}

// MoveMouse moves the mouse pointer to cell to.
func (h *Harness) MoveMouse(to style.Point) {
	h.h.Helper()
	h.h.MoveMouse(to)
}

// Drag drags the mouse from from to to while holding the primary button.
func (h *Harness) Drag(from, to style.Point) {
	h.h.Helper()
	h.h.Drag(from, to)
}

// Drop simulates dropping external files onto cell at.
func (h *Harness) Drop(at style.Point, files ...event.File) {
	h.h.Helper()
	h.h.Drop(at, files...)
}

// Wheel dispatches a mouse wheel scroll event of delta at cell at.
func (h *Harness) Wheel(at, delta style.Point) {
	h.h.Helper()
	h.h.Wheel(at, delta)
}

// Paste dispatches a bracketed paste event containing text.
func (h *Harness) Paste(text string) {
	h.h.Helper()
	h.h.Paste(text)
}

// Resize changes the simulated terminal size and re-renders.
func (h *Harness) Resize(size style.Size) {
	h.h.Helper()
	h.h.Resize(size)
}

// Advance steps the clock forward by d one frame at a time.
func (h *Harness) Advance(d time.Duration) {
	h.h.Helper()
	h.h.Advance(d)
}

// WaitFor polls until ok returns true, failing the test if timeout expires first.
func (h *Harness) WaitFor(ok func() bool, timeout time.Duration) {
	h.h.Helper()
	h.h.WaitFor(ok, timeout)
}

// Unmount tears down the mounted tree before test cleanup runs.
func (h *Harness) Unmount() {
	h.h.Helper()
	h.h.Unmount()
}

// Live runs a Matrix application asynchronously in background goroutines over an in-memory terminal byte stream.
type Live struct {
	l  *harness.Live
	vt *VT
}

// Run starts node as a [Live] application and registers automatic teardown on tb.
func Run(tb TB, node element.Node, opts *Options) *Live {
	tb.Helper()
	o, screen := cmp.Or(opts, new(Options)), NewVT(style.Size{})
	return &Live{harness.Run(tb, node, harness.Options{
		App: o.Options, Terminal: cmp.Or(o.Terminal, new(Terminal)).t,
		Clock: cmp.Or(o.Clock, new(Clock)).c, Probe: o.Probe,
	}, screen.m), screen}
}

// Root returns the running [app.Root].
func (l *Live) Root() *app.Root {
	return l.l.Root()
}

// Terminal returns the in-memory [Terminal] attached to l.
func (l *Live) Terminal() *Terminal {
	return &Terminal{l.l.Terminal()}
}

// Input writes raw terminal bytes into the program's input stream.
func (l *Live) Input(data string) {
	l.l.Input(data)
}

// Screen flushes pending terminal output into the emulator and returns the current [VT] state.
func (l *Live) Screen() *VT {
	l.l.Show()
	return l.vt
}

// Resize resizes the simulated terminal.
func (l *Live) Resize(size style.Size) {
	l.l.Resize(size)
}

// WaitFor polls until ok returns true, failing the test if timeout expires first.
func (l *Live) WaitFor(ok func() bool, timeout time.Duration) {
	l.l.Helper()
	l.l.WaitFor(ok, timeout)
}

// WaitText waits until want appears on the simulated screen.
func (l *Live) WaitText(want string) {
	l.l.Helper()
	l.l.WaitText(want)
}

// Wait blocks up to timeout for the program to exit on its own and returns its exit error.
func (l *Live) Wait(timeout time.Duration) error {
	l.l.Helper()
	return l.l.Wait(timeout)
}

// Stop shuts down the program and returns its exit error.
func (l *Live) Stop() error {
	l.l.Helper()
	return l.l.Stop()
}

// Stage pairs a [Harness] with a [VT] emulator to verify that terminal escape output reproduces the painted buffer.
type Stage struct {
	Harness *Harness     // Underlying harness, populated after the first Frame call.
	VT      *VT          // Target virtual terminal emulator.
	Node    element.Node // Root node rendered on each Frame call.
	Height  int          // Viewport height in rows.
	CaretAt *style.Point // Expected cursor position, or nil if hidden.
	Caret   style.Caret  // Expected cursor appearance.

	s *harness.Stage
}

// NewStage creates a [Stage] targeting vt.
func NewStage(tb TB, vt *VT, opts *Options) *Stage {
	o, s := cmp.Or(opts, new(Options)), &Stage{VT: vt, Height: vt.H}
	s.s = harness.NewStage(tb, harness.Options{
		App: o.Options, Terminal: cmp.Or(o.Terminal, new(Terminal)).t,
		Clock: cmp.Or(o.Clock, NewClock(time.Time{})).c, Probe: o.Probe,
	}, harness.Scene{
		VT:   func() *emulator.Machine { return s.VT.m },
		Node: &s.Node, Height: &s.Height, CaretAt: &s.CaretAt, Caret: &s.Caret,
		Mounted: func(h *harness.Harness) { s.Harness = &Harness{h} },
	})
	return s
}

// Frame renders Node, feeds the emitted bytes into VT, and returns the raw output.
func (s *Stage) Frame() string {
	s.s.Helper()
	return s.s.Frame()
}

// Redraw forces a full repaint, feeds the emitted bytes into VT, and returns the raw output.
func (s *Stage) Redraw() string {
	s.s.Helper()
	return s.s.Redraw()
}

// Sync feeds any non-frame terminal output into VT and returns the raw bytes.
func (s *Stage) Sync() string {
	return s.s.Sync()
}

// Mismatch compares VT (starting at row top) against the painted buffer and returns a diff description, or "" if equal.
func (s *Stage) Mismatch(top int) string {
	return s.s.Mismatch(top)
}
