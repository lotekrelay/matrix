package app

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Lifecycle sentinel errors returned by [Run], [RunContext], and [Root.Run].
var (
	ErrInterrupted = errors.New("app: program interrupted")
	ErrPanic       = errors.New("app: program panicked")
)

// Feature is a bitmask of default terminal runtime features that can be disabled via [Without].
type Feature uint8

// Default terminal runtime features.
const (
	FeatureSignals        Feature = 1 << iota // OS signal interception (SIGINT, SIGTERM, SIGWINCH, job control).
	FeatureSyncOutput                         // DEC mode 2026 synchronized output framing.
	FeatureScrollRegions                      // VT102 DECSTBM scroll-region diff optimization.
	FeatureBracketedPaste                     // DEC mode 2004 bracketed paste framing.
	FeatureFocusReporting                     // DEC mode 1004 terminal window focus reporting.
)

// Clock supplies wall time and timers so time-driven behavior can run deterministically in tests.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) func()
	Every(d time.Duration, fn func()) func()
}

// Handle exposes the component-facing runtime controls of a [Root].
type Handle interface {
	Quit()
	Suspend() error
	Exec(cmd *exec.Cmd) error
	PrintAbove(nodes ...element.Node)
	SetTheme(style.Theme)
	Theme() style.Theme
	Capabilities() Capabilities
	MoveFocus(dir event.FocusDirection) bool
	SetFocus(id string)
	Blur()
	StartTransition(fn func())
	Clock() Clock
	Bell()
	Notify(Notification)
}

// Root owns the terminal backend, event loop, host tree, focus manager, and renderer.
type Root struct{}

// CreateRoot configures and returns a mounted [Root].
func CreateRoot(opts ...Option) (*Root, error) {
	panic("not implemented")
}

// Render replaces the root element tree and schedules an urgent reconciliation.
func (r *Root) Render(el element.Node) {
	panic("not implemented")
}

// Run executes the terminal event and render loop until exit, interrupt, panic, or ctx cancellation.
func (r *Root) Run(ctx context.Context) error {
	panic("not implemented")
}

// Quit requests a graceful exit after evaluating before-quit guards.
func (r *Root) Quit() {
	panic("not implemented")
}

// Unmount stops the runtime, runs cleanup effects, and restores the terminal.
func (r *Root) Unmount() {
	panic("not implemented")
}

// FlushSync runs fn on the urgent lane and wakes the loop, or flushes synchronously when headless.
func (r *Root) FlushSync(fn func()) {
	panic("not implemented")
}

// StartTransition runs fn with state updates scheduled on the interruptible transition lane.
func (r *Root) StartTransition(fn func()) {
	panic("not implemented")
}

// Dispatch delivers ev into the event loop, or processes and flushes it synchronously when headless.
func (r *Root) Dispatch(ev event.Event) {
	panic("not implemented")
}

// Screen returns a snapshot copy of the current committed front [Buffer].
func (r *Root) Screen() *Buffer {
	panic("not implemented")
}

// SetTheme replaces the active root [style.Theme] and schedules a re-render if changed.
func (r *Root) SetTheme(th style.Theme) {
	panic("not implemented")
}

// Theme returns the currently resolved root [style.Theme].
func (r *Root) Theme() style.Theme {
	panic("not implemented")
}

// WindowSize returns the current viewport dimensions in terminal cells.
func (r *Root) WindowSize() style.Rect {
	panic("not implemented")
}

// WindowFocused reports whether the terminal window currently holds OS focus.
func (r *Root) WindowFocused() bool {
	panic("not implemented")
}

// LastInputAt returns the timestamp of the most recent keyboard, mouse, or paste event.
func (r *Root) LastInputAt() time.Time {
	panic("not implemented")
}

// Bell writes ASCII BEL to the terminal when live and not using [ProfilePlain].
func (r *Root) Bell() {
	panic("not implemented")
}

// Notify sends a desktop notification using the best supported terminal protocol.
func (r *Root) Notify(n Notification) {
	panic("not implemented")
}

// ActiveFocusID returns the ID of the currently focused element, or an empty string.
func (r *Root) ActiveFocusID() string {
	panic("not implemented")
}

// FocusVisible reports whether the focused element should display a keyboard focus indicator.
func (r *Root) FocusVisible() bool {
	panic("not implemented")
}

// SetFocus moves focus to id.
func (r *Root) SetFocus(id string) {
	panic("not implemented")
}

// Blur clears active keyboard focus.
func (r *Root) Blur() {
	panic("not implemented")
}

// MoveFocus moves keyboard focus geometrically in dir and reports whether focus changed.
func (r *Root) MoveFocus(dir event.FocusDirection) bool {
	panic("not implemented")
}

// Clock returns the active [Clock] used by r.
func (r *Root) Clock() Clock {
	panic("not implemented")
}

// Capabilities returns the negotiated or configured terminal [Capabilities].
func (r *Root) Capabilities() Capabilities {
	panic("not implemented")
}

// PrintAbove renders nodes once above an active inline UI block.
func (r *Root) PrintAbove(nodes ...element.Node) {
	panic("not implemented")
}

// Suspend pauses the process via POSIX job control and restores the TUI on resume.
func (r *Root) Suspend() error {
	panic("not implemented")
}

// ReleaseTerminal pauses input reading and restores cooked mode for an external command.
func (r *Root) ReleaseTerminal() error {
	panic("not implemented")
}

// RestoreTerminal re-enters raw mode after [Root.ReleaseTerminal] and forces a full redraw.
func (r *Root) RestoreTerminal() error {
	panic("not implemented")
}

// Exec releases the terminal, runs cmd attached to the TTY, and restores the TUI.
func (r *Root) Exec(cmd *exec.Cmd) error {
	panic("not implemented")
}

// QueryCursorPosition queries the terminal's 0-based cursor coordinates via DSR.
func (r *Root) QueryCursorPosition(ctx context.Context) (x, y int, err error) {
	panic("not implemented")
}

// QueryCursorColor queries the terminal's hardware cursor color via OSC 12.
func (r *Root) QueryCursorColor(ctx context.Context) (style.Color, error) {
	panic("not implemented")
}

// RenderFramebuffer composites the mounted tree into an RGBA [graphics.Framebuffer].
func (r *Root) RenderFramebuffer(cellW, cellH int) *graphics.Framebuffer {
	panic("not implemented")
}

// Typing reports whether the currently focused element displays an active text caret.
func (r *Root) Typing() bool {
	panic("not implemented")
}

// Run creates a [Root], renders el, and runs until exit using [context.Background].
func Run(el element.Node, opts ...Option) error {
	panic("not implemented")
}

// RunContext creates a [Root], renders el, and runs until exit or ctx cancellation.
func RunContext(ctx context.Context, el element.Node, opts ...Option) error {
	panic("not implemented")
}
