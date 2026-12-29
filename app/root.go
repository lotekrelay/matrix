package app

import (
	"context"
	"errors"
	"image"
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/runtime"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/style"
)

// Sentinel errors returned by [Run] and [Root.Run].
var (
	ErrInterrupted = errors.New("app: interrupted")      // Stopped by Ctrl+C or a termination signal.
	ErrPanic       = errors.New("app: program panicked") // Uncaught panic; the terminal has been restored.
)

// Options configures a [Root]. Zero-valued fields use defaults, and a nil
// *Options uses all defaults.
type Options struct {
	WindowProps // Default settings for the outermost [Window].

	Theme style.Seed // Base theme seed; if Scheme is unset, follows the terminal light/dark preference.

	Terminal     Terminal      // Target terminal; nil uses the process controlling terminal.
	Size         style.Size    // Initial size assumed until the terminal reports its dimensions.
	Env          []string      // Environment variables used for capability detection; nil uses os.Environ.
	Capabilities *Capabilities // Explicit terminal capabilities; nil triggers automatic detection and probing.
	ColorProfile ColorProfile  // Overrides the detected terminal color profile when non-zero.
	ProbeTimeout time.Duration // Timeout for terminal capability queries; 0 defaults to 120ms, negative disables probing.

	FPS               int           // Maximum frame rate; 0 defaults to 60.
	TimeSlice         time.Duration // Time budget for background rendering before yielding to process input.
	Clock             Clock         // Clock for timers and animations; nil uses the system clock.
	SpatialNavigation bool          // Enables Alt+Arrow directional focus navigation.
	IDPrefix          string        // Prefix for [state.UseID] to avoid collisions across multiple roots.

	Filter func(event.Event) event.Event // Intercepts every event before dispatch; returns the event to dispatch or nil to drop it.

	// Error callbacks. If OnUncaughtError is nil, uncaught errors print after the terminal is restored.

	OnCaughtError      func(err error, info element.ErrorInfo) // Called when an [element.ErrorBoundary] catches an error.
	OnUncaughtError    func(err error, info element.ErrorInfo) // Called when an uncaught error terminates the application; if nil, prints after restoring the terminal.
	OnRecoverableError func(err error, info element.ErrorInfo) // Called when a render error resolves on retry.
	Repanic            bool                                    // Re-panics after restoring the terminal instead of returning [ErrPanic].
}

// Run mounts node in the terminal and blocks until the application quits or ctx
// is canceled.
func Run(ctx context.Context, node element.Node, opts *Options) error {
	r, err := CreateRoot(opts)
	if err != nil {
		return err
	}
	r.Render(node)
	return r.Run(ctx)
}

// Root manages the lifecycle, component tree, and event loop of an [App].
type Root struct {
	App
}

// CreateRoot creates a new [Root] without an initial tree. Most callers should
// use [Run] instead.
func CreateRoot(opts *Options) (*Root, error) {
	if opts == nil {
		opts = new(Options)
	}
	return &Root{App{runtime.New(runtime.Options{
		Window: runtime.Window{
			Title: opts.Title, Modes: session.ModesOf(opts.Modes), FG: opts.FG, BG: opts.BG,
			Status: session.StatusOf(opts.Status), Resume: (*session.Resume)(opts.Resume),
		},
		Theme:    opts.Theme,
		Terminal: opts.Terminal, Size: opts.Size, Env: opts.Env, Capabilities: runtime.CapsOf(opts.Capabilities),
		ColorProfile: session.Profile(opts.ColorProfile), ProbeTimeout: opts.ProbeTimeout,
		FPS: opts.FPS, TimeSlice: opts.TimeSlice, Clock: opts.Clock,
		SpatialNavigation: opts.SpatialNavigation, IDPrefix: opts.IDPrefix, Filter: opts.Filter,
		OnCaughtError: opts.OnCaughtError, OnUncaughtError: opts.OnUncaughtError,
		OnRecoverableError: opts.OnRecoverableError, Repanic: opts.Repanic,
		Open:    session.New[Capabilities, Modes],
		Current: Current, App: func(rt *runtime.Root) any { return &App{rt} },
		Errors: runtime.Errors{
			Interrupted: ErrInterrupted, Panic: ErrPanic, NoClipboard: ErrNoClipboard, InputSignaled: ErrInputSignaled,
		},
	})}}, nil
}

// Render replaces the root's rendered component tree with node.
func (r *Root) Render(node element.Node) {
	r.rt.Render(node)
}

// Run starts the event and render loop until the application quits or ctx is
// canceled. A Root can only be run once.
func (r *Root) Run(ctx context.Context) error {
	return r.rt.Run(ctx)
}

// Unmount stops the application, unmounts all components, and restores the
// terminal.
func (r *Root) Unmount() {
	r.rt.Unmount()
}

// Dispatch injects ev into the event loop as if it came from the terminal.
func (r *Root) Dispatch(ev event.Event) {
	r.rt.Dispatch(ev)
}

// Screen returns a snapshot copy of the current terminal cell buffer.
func (r *Root) Screen() *graphics.Buffer {
	return r.rt.Screen()
}

// Image renders the current screen into a [graphics.Framebuffer] using the
// given pixel dimensions per cell.
func (r *Root) Image(cell image.Point) *graphics.Framebuffer {
	return r.rt.Image(cell)
}

// ReleaseTerminal pauses input reading and restores the terminal to its prior
// state. Call the returned restore function to resume.
func (r *Root) ReleaseTerminal() (restore func() error, err error) {
	return r.rt.Release()
}

// QueryCursorPosition queries the terminal for the current cursor cell
// position.
func (r *Root) QueryCursorPosition(ctx context.Context) (style.Point, error) {
	return r.rt.CursorPosition(ctx)
}

// QueryCursorColor queries the terminal for the current cursor color.
func (r *Root) QueryCursorColor(ctx context.Context) (style.Color, error) {
	return r.rt.CursorColor(ctx)
}
