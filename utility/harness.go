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

// TB is what this package needs of a [*testing.T], a [*testing.B] or a [*testing.F].
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
	Cleanup(func())
}

// Options configures [Render], [Run] and [NewStage]. It has all that a program can be given. A nil *Options is a
// terminal of 80 by 24 cells that can do everything but show images.
type Options struct {
	app.Options
	Terminal *Terminal // Terminal to run on; nil is one of its own.
	Clock    *Clock    // Clock to run on; nil is one of its own.
	Probe    bool      // Has the program ask the terminal what it can do.
}

// Query describes an element to look for. Fields that are not set do not matter.
type Query struct {
	ID    string      // Its ID.
	Role  string      // What it is, as an ARIA role.
	Label string      // What it is called.
	Text  string      // Text that it contains.
	State style.State // States that it is in, among others.
}

// Harness is a tree that is mounted without a terminal. What it is told to do is done and drawn when the call returns,
// except for work on other goroutines, such as that of a state.Action. For that there is [Harness.WaitFor].
type Harness struct{ h *harness.Harness }

// Render mounts node until the end of the test.
func Render(tb TB, node element.Node, opts *Options) *Harness {
	tb.Helper()
	o := cmp.Or(opts, new(Options))
	return &Harness{harness.Render(tb, node, harness.Options{
		App: o.Options, Terminal: cmp.Or(o.Terminal, new(Terminal)).t,
		Clock: cmp.Or(o.Clock, NewClock(time.Time{})).c, Probe: o.Probe,
	})}
}

// Root returns the root that the tree is mounted in.
func (h *Harness) Root() *app.Root {
	return h.h.Root()
}

// Clock returns the clock that the tree runs on.
func (h *Harness) Clock() *Clock {
	return &Clock{h.h.Clock()}
}

// Terminal returns the terminal that the tree is drawn to.
func (h *Harness) Terminal() *Terminal {
	return &Terminal{h.h.Terminal()}
}

// Screen returns what is on the screen.
func (h *Harness) Screen() *graphics.Buffer {
	return h.h.Screen()
}

// Get returns the element that q describes. It fails the test if there is none, or more than one.
func (h *Harness) Get(q Query) *element.Host {
	h.h.Helper()
	return h.h.Get(harness.Query(q))
}

// Find returns all elements that q describes, in the order of the tree.
func (h *Harness) Find(q Query) []*element.Host {
	h.h.Helper()
	return h.h.Find(harness.Query(q))
}

// ExpectText fails the test if want is not on the screen.
func (h *Harness) ExpectText(want string) {
	h.h.Helper()
	h.h.ExpectText(want)
}

// Render shows node in place of what was mounted.
func (h *Harness) Render(node element.Node) {
	h.h.Helper()
	h.h.Render(node)
}

// Act runs fn and draws what comes of it, for changes that do not come from input. It is React's act.
func (h *Harness) Act(fn func()) {
	h.h.Helper()
	h.h.Act(fn)
}

// Dispatch sends ev through the tree.
func (h *Harness) Dispatch(ev event.Event) {
	h.h.Helper()
	h.h.Dispatch(ev)
}

// Type presses and releases the key for each character of text.
func (h *Harness) Type(text string) {
	h.h.Helper()
	h.h.Type(text)
}

// Press presses the key that pattern describes, as [event.KeyEvent.Matches] has it.
func (h *Harness) Press(pattern string) {
	h.h.Helper()
	h.h.Press(pattern)
}

// Release lets go of the key that pattern describes.
func (h *Harness) Release(pattern string) {
	h.h.Helper()
	h.h.Release(pattern)
}

// Click clicks in the middle of host.
func (h *Harness) Click(host *element.Host) {
	h.h.Helper()
	h.h.Click(host)
}

// ClickAt clicks on a cell.
func (h *Harness) ClickAt(at style.Point) {
	h.h.Helper()
	h.h.ClickAt(at)
}

// MoveMouse moves the mouse to a cell.
func (h *Harness) MoveMouse(to style.Point) {
	h.h.Helper()
	h.h.MoveMouse(to)
}

// Drag moves the mouse from one cell to another with the left button held.
func (h *Harness) Drag(from, to style.Point) {
	h.h.Helper()
	h.h.Drag(from, to)
}

// Drop drops files from outside on a cell.
func (h *Harness) Drop(at style.Point, files ...event.File) {
	h.h.Helper()
	h.h.Drop(at, files...)
}

// Wheel turns the wheel over a cell, to scroll by delta.
func (h *Harness) Wheel(at, delta style.Point) {
	h.h.Helper()
	h.h.Wheel(at, delta)
}

// Paste pastes text.
func (h *Harness) Paste(text string) {
	h.h.Helper()
	h.h.Paste(text)
}

// Resize gives the terminal another size.
func (h *Harness) Resize(size style.Size) {
	h.h.Helper()
	h.h.Resize(size)
}

// Advance moves the clock on by d, frame by frame.
func (h *Harness) Advance(d time.Duration) {
	h.h.Helper()
	h.h.Advance(d)
}

// WaitFor waits for work on other goroutines until ok returns true. It fails the test if that takes longer than timeout.
func (h *Harness) WaitFor(ok func() bool, timeout time.Duration) {
	h.h.Helper()
	h.h.WaitFor(ok, timeout)
}

// Unmount unmounts the tree before the test is over.
func (h *Harness) Unmount() {
	h.h.Helper()
	h.h.Unmount()
}

// Live is a program that runs on goroutines of its own, reading and writing bytes as it does in a terminal.
type Live struct {
	l  *harness.Live
	vt *VT
}

// Run runs node until the end of the test.
func Run(tb TB, node element.Node, opts *Options) *Live {
	tb.Helper()
	o, screen := cmp.Or(opts, new(Options)), NewVT(style.Size{})
	return &Live{harness.Run(tb, node, harness.Options{
		App: o.Options, Terminal: cmp.Or(o.Terminal, new(Terminal)).t,
		Clock: cmp.Or(o.Clock, new(Clock)).c, Probe: o.Probe,
	}, screen.m), screen}
}

// Root returns the root of the program.
func (l *Live) Root() *app.Root {
	return l.l.Root()
}

// Terminal returns the terminal that the program runs on.
func (l *Live) Terminal() *Terminal {
	return &Terminal{l.l.Terminal()}
}

// Input sends bytes to the program as if the terminal did.
func (l *Live) Input(data string) {
	l.l.Input(data)
}

// Screen returns what the terminal shows by now.
func (l *Live) Screen() *VT {
	l.l.Show()
	return l.vt
}

// Resize gives the terminal another size.
func (l *Live) Resize(size style.Size) {
	l.l.Resize(size)
}

// WaitFor waits until ok returns true, and fails the test if that takes longer than timeout.
func (l *Live) WaitFor(ok func() bool, timeout time.Duration) {
	l.l.Helper()
	l.l.WaitFor(ok, timeout)
}

// WaitText waits until want is on the screen.
func (l *Live) WaitText(want string) {
	l.l.Helper()
	l.l.WaitText(want)
}

// Wait waits for the program to end by itself, and returns its error.
func (l *Live) Wait(timeout time.Duration) error {
	l.l.Helper()
	return l.l.Wait(timeout)
}

// Stop ends the program and returns its error.
func (l *Live) Stop() error {
	l.l.Helper()
	return l.l.Stop()
}

// Stage checks that what a terminal shows after a frame is what was drawn. It has a [Harness] draw to a [VT].
type Stage struct {
	Harness *Harness     // The harness, from the first frame on.
	VT      *VT          // The terminal.
	Node    element.Node // What to draw.
	Height  int          // Rows to draw it in.
	CaretAt *style.Point // Where the caret has to be; nil is nowhere.
	Caret   style.Caret  // How it has to look.

	s *harness.Stage
}

// NewStage returns a stage on vt with nothing on it.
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

// Frame draws Node, and returns the output that the terminal got for it.
func (s *Stage) Frame() string {
	s.s.Helper()
	return s.s.Frame()
}

// Redraw draws everything again, and returns the output for that.
func (s *Stage) Redraw() string {
	s.s.Helper()
	return s.s.Redraw()
}

// Sync hands the terminal output that did not come from a frame, and returns it.
func (s *Stage) Sync() string {
	return s.s.Sync()
}

// Mismatch returns how the terminal differs from what was drawn, with the stage from row top on, or "" if it does not.
func (s *Stage) Mismatch(top int) string {
	return s.s.Mismatch(top)
}
