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

// Errors that [Run] and [Root.Run] return.
var (
	ErrInterrupted = errors.New("app: interrupted")      // Ctrl+C or a signal has ended the program.
	ErrPanic       = errors.New("app: program panicked") // The program has panicked. The terminal is restored.
)

// Options configures a [Root]. A field at its zero value has a default, and a nil *Options has all of them.
type Options struct {
	WindowProps // The outermost [Window].

	Theme style.Seed // What the theme grows from. If it has no Scheme, it follows the terminal between dark and light.

	Terminal     Terminal      // Terminal to run on. Nil is the one that the process was started from.
	Size         style.Size    // Size to assume until the terminal reports one.
	Env          []string      // Environment to learn about the terminal from. Nil is that of the process.
	Capabilities *Capabilities // What the terminal can do. Nil finds out.
	ColorProfile ColorProfile  // Colors that the terminal can show, whatever is found out.
	ProbeTimeout time.Duration // Time for the terminal to answer what it can do. Zero is 120ms, and negative does not ask.

	FPS               int           // Most frames per second. Zero is 60.
	TimeSlice         time.Duration // Time to render in the background before looking for input again.
	Clock             Clock         // Clock to run on. Nil is that of the system.
	SpatialNavigation bool          // Lets Alt and an arrow key move the focus in that direction.
	IDPrefix          string        // Prefix for [state.UseID], for a process with several roots.

	Filter func(event.Event) event.Event // Gets every event before the tree does, and returns the one to go on with, or nil for none.

	// Called with errors. A nil OnUncaughtError prints the error once the terminal is restored.

	OnCaughtError      func(err error, info element.ErrorInfo) // An ErrorBoundary has caught it.
	OnUncaughtError    func(err error, info element.ErrorInfo) // Nothing has caught it, so the program ends.
	OnRecoverableError func(err error, info element.ErrorInfo) // It was gone when the tree was rendered again.
	Repanic            bool                                    // Panics again once the terminal is restored, instead of returning [ErrPanic].
}

// Run shows node in the terminal, and returns when the program has quit or ctx has ended.
func Run(ctx context.Context, node element.Node, opts *Options) error {
	r, err := CreateRoot(opts)
	if err != nil {
		return err
	}
	r.Render(node)
	return r.Run(ctx)
}

// Root is an [App] for whoever starts it: with a tree to show, and a loop to run.
type Root struct {
	App
}

// CreateRoot returns a root with nothing to show yet. [Run] does all that most programs need.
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

// Render shows node, in place of what the root has shown before.
func (r *Root) Render(node element.Node) {
	r.rt.Render(node)
}

// Run handles input and draws until the program has quit or ctx has ended. A root can run only once.
func (r *Root) Run(ctx context.Context) error {
	return r.rt.Run(ctx)
}

// Unmount ends the program, unmounts its components and restores the terminal.
func (r *Root) Unmount() {
	r.rt.Unmount()
}

// Dispatch handles ev as if it came from the terminal.
func (r *Root) Dispatch(ev event.Event) {
	r.rt.Dispatch(ev)
}

// Screen returns a copy of what the terminal shows.
func (r *Root) Screen() *graphics.Buffer {
	return r.rt.Screen()
}

// Image returns a picture of what the terminal shows, with cells of the given size in pixels.
func (r *Root) Image(cell image.Point) *graphics.Framebuffer {
	return r.rt.Image(cell)
}

// ReleaseTerminal stops reading input and puts the terminal back as it was before the program. Calling restore takes it
// again.
func (r *Root) ReleaseTerminal() (restore func() error, err error) {
	return r.rt.Release()
}

// QueryCursorPosition asks the terminal which cell its cursor is in.
func (r *Root) QueryCursorPosition(ctx context.Context) (style.Point, error) {
	return r.rt.CursorPosition(ctx)
}

// QueryCursorColor asks the terminal which color its cursor has.
func (r *Root) QueryCursorColor(ctx context.Context) (style.Color, error) {
	return r.rt.CursorColor(ctx)
}
