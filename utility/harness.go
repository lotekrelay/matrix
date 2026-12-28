package utility

import (
	"time"

	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
)

// TB is the minimal testing interface satisfied by [*testing.T], [*testing.B], and [*testing.F].
type TB interface {
	Helper()
	Fatalf(format string, args ...any)
	Cleanup(func())
}

// Option configures [Render], [Run], and [NewStage].
type Option func(*harnessConfig)

// WithSize sets the initial simulated viewport size in cells.
func WithSize(w, h int) Option {
	panic("not implemented")
}

// WithTerminal injects a preconfigured mock [Terminal].
func WithTerminal(term *Terminal) Option {
	panic("not implemented")
}

// WithClock injects a deterministic virtual [Clock].
func WithClock(clk *Clock) Option {
	panic("not implemented")
}

// WithCapabilities overrides the simulated terminal's [app.Capabilities].
func WithCapabilities(caps app.Capabilities) Option {
	panic("not implemented")
}

// WithProbe enables startup terminal capability probing in [Run].
func WithProbe() Option {
	panic("not implemented")
}

// WithRootOptions appends [app.Option] values forwarded to [app.CreateRoot].
func WithRootOptions(opts ...app.Option) Option {
	panic("not implemented")
}

// Harness drives a mounted [app.Root] synchronously with a mock [Terminal] and virtual [Clock].
type Harness struct{}

// Render mounts el in a headless [app.Root], flushes the initial frame, and registers unmount cleanup.
func Render(tb TB, el element.Node, opts ...Option) *Harness {
	panic("not implemented")
}

// Root returns the underlying [app.Root].
func (h *Harness) Root() *app.Root {
	panic("not implemented")
}

// Clock returns the harness's virtual [Clock].
func (h *Harness) Clock() *Clock {
	panic("not implemented")
}

// Terminal returns the harness's mock [Terminal].
func (h *Harness) Terminal() *Terminal {
	panic("not implemented")
}

// Screen returns the committed front [app.Buffer].
func (h *Harness) Screen() *app.Buffer {
	panic("not implemented")
}

// PlainText returns the visible plain text of the current screen buffer.
func (h *Harness) PlainText() string {
	panic("not implemented")
}

// Contains reports whether PlainText contains substr.
func (h *Harness) Contains(substr string) bool {
	panic("not implemented")
}

// ExpectText fails the test if PlainText does not contain substr.
func (h *Harness) ExpectText(substr string) {
	panic("not implemented")
}

// ReRender replaces the root element with el and flushes synchronously.
func (h *Harness) ReRender(el element.Node) {
	panic("not implemented")
}

// Flush synchronously reconciles, lays out, paints, and runs pending effects.
func (h *Harness) Flush() {
	panic("not implemented")
}

// Dispatch delivers ev synchronously to the mounted root.
func (h *Harness) Dispatch(ev event.Event) {
	panic("not implemented")
}

// Type dispatches one [event.KeyEvent] per rune in text.
func (h *Harness) Type(text string) {
	panic("not implemented")
}

// Press parses shortcut (such as "ctrl+c" or "shift+tab") and dispatches its key event.
func (h *Harness) Press(shortcut string) {
	panic("not implemented")
}

// PressKey dispatches a key-down [event.KeyEvent] for k with optional modifiers.
func (h *Harness) PressKey(k event.Key, mods ...event.ModMask) {
	panic("not implemented")
}

// ReleaseKey dispatches a key-up [event.KeyEvent] for k with optional modifiers.
func (h *Harness) ReleaseKey(k event.Key, mods ...event.ModMask) {
	panic("not implemented")
}

// Click dispatches a left mouse press and release at (x, y).
func (h *Harness) Click(x, y int) {
	panic("not implemented")
}

// MoveMouse dispatches a pointer move event at (x, y).
func (h *Harness) MoveMouse(x, y int) {
	panic("not implemented")
}

// Wheel dispatches a mouse wheel action at (x, y).
func (h *Harness) Wheel(x, y int, action event.MouseAction) {
	panic("not implemented")
}

// Paste dispatches a bracketed [event.PasteEvent] containing text.
func (h *Harness) Paste(text string) {
	panic("not implemented")
}

// Resize updates the mock terminal dimensions and dispatches a [event.ResizeEvent].
func (h *Harness) Resize(w, height int) {
	panic("not implemented")
}

// Advance steps the virtual clock forward by d in frame slices, flushing after each step.
func (h *Harness) Advance(d time.Duration) {
	panic("not implemented")
}

// WaitFor repeatedly flushes until pred returns true or timeout expires.
func (h *Harness) WaitFor(pred func() bool, timeout time.Duration) {
	panic("not implemented")
}

// Unmount tears down the mounted [app.Root].
func (h *Harness) Unmount() {
	panic("not implemented")
}

// Stage pairs a [Harness] with a [VT] emulator to check rendered terminal output and cursor state.
type Stage struct {
	Harness     *Harness              // Underlying headless harness, created on first Frame call.
	VT          *VT                   // Terminal emulator receiving rendered ANSI output.
	Element     element.Node          // Element rendered inside the stage wrapper when non-nil.
	Framebuffer *graphics.Framebuffer // Fallback framebuffer rendered when Element is nil.
	Mode        graphics.Mode         // Graphics mode used for Framebuffer rendering.
	Height      int                   // Stage wrapper height in rows.
	Cursor      element.Cursor        // Hardware cursor configuration asserted by Mismatch.
}

// NewStage constructs an unmounted [Stage] paired with vt.
func NewStage(tb TB, vt *VT, opts ...Option) *Stage {
	panic("not implemented")
}

// Frame mounts or re-renders the stage, feeds new ANSI output into VT, and returns the raw output.
func (s *Stage) Frame() string {
	panic("not implemented")
}

// Redraw forces a full repaint and feeds the resulting ANSI output into VT.
func (s *Stage) Redraw() string {
	panic("not implemented")
}

// Sync drains unread output from the mock terminal into VT and returns the raw string.
func (s *Stage) Sync() string {
	panic("not implemented")
}

// Mismatch verifies VT cells, control characters, and hardware cursor against the stage, returning "" on match.
func (s *Stage) Mismatch(top int) string {
	panic("not implemented")
}

// ShowsCursor reports whether Cursor is active and lies within visible stage bounds.
func (s *Stage) ShowsCursor() bool {
	panic("not implemented")
}

// Live runs [app.Root.Run] asynchronously on a background goroutine backed by a mock [Terminal] and [VT].
type Live struct{}

// Run mounts el, starts [app.Root.Run] in a goroutine, and registers [Live.Stop] cleanup on tb.
func Run(tb TB, el element.Node, opts ...Option) *Live {
	panic("not implemented")
}

// Root returns the running [app.Root].
func (l *Live) Root() *app.Root {
	panic("not implemented")
}

// Terminal returns the underlying mock [Terminal].
func (l *Live) Terminal() *Terminal {
	panic("not implemented")
}

// Input writes raw terminal input bytes into the mock terminal.
func (l *Live) Input(data string) {
	panic("not implemented")
}

// Screen feeds unread terminal output into the internal [VT] and returns it.
func (l *Live) Screen() *VT {
	panic("not implemented")
}

// Resize resizes both the internal [VT] and mock [Terminal].
func (l *Live) Resize(w, h int) {
	panic("not implemented")
}

// WaitFor polls pred until it returns true or timeout expires.
func (l *Live) WaitFor(pred func() bool, timeout time.Duration) {
	panic("not implemented")
}

// WaitText waits until Screen().Text() contains substr.
func (l *Live) WaitText(substr string) {
	panic("not implemented")
}

// Wait blocks up to timeout for [app.Root.Run] to exit naturally and returns its error.
func (l *Live) Wait(timeout time.Duration) error {
	panic("not implemented")
}

// Stop cancels the run context, waits for shutdown, and returns the error from [app.Root.Run].
func (l *Live) Stop() error {
	panic("not implemented")
}

type harnessConfig struct{}
