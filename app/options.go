package app

import (
	"io"
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Option configures a [Root] or one-shot static render.
type Option func(*options)

// WithTheme sets the initial [style.Theme] for the root.
func WithTheme(th style.Theme) Option {
	panic("not implemented")
}

// WithAutoTheme enables automatic dark and light switching with optional dark and light themes.
func WithAutoTheme(themes ...style.Theme) Option {
	panic("not implemented")
}

// WithInline renders inline below the shell prompt instead of entering the alternate screen.
func WithInline() Option {
	panic("not implemented")
}

// WithMouse sets the baseline terminal mouse tracking mode.
func WithMouse(mode element.MouseMode) Option {
	panic("not implemented")
}

// WithFPS sets the render loop frame-rate limit.
func WithFPS(fps int) Option {
	panic("not implemented")
}

// WithTimeSlice sets the cooperative yield budget for non-urgent transition renders.
func WithTimeSlice(d time.Duration) Option {
	panic("not implemented")
}

// WithTerminal binds a custom [Terminal] backend, clearing any [WithIO] streams.
func WithTerminal(t Terminal) Option {
	panic("not implemented")
}

// WithIO binds custom input and output streams, clearing any [WithTerminal] backend.
func WithIO(in io.Reader, out io.Writer) Option {
	panic("not implemented")
}

// WithEnv supplies an isolated environment slice for terminal capability detection.
func WithEnv(env []string) Option {
	panic("not implemented")
}

// WithClock replaces the default wall clock with clk.
func WithClock(clk Clock) Option {
	panic("not implemented")
}

// WithSpatialNavigation enables Alt+Arrow geometric focus movement.
func WithSpatialNavigation() Option {
	panic("not implemented")
}

// WithProbeTimeout sets the startup terminal capability probe timeout; negative values disable probing.
func WithProbeTimeout(d time.Duration) Option {
	panic("not implemented")
}

// Without disables one or more default terminal runtime features.
func Without(features ...Feature) Option {
	panic("not implemented")
}

// WithRenderMode pins the [style.SurfaceRenderMode] across all themes applied to the root.
func WithRenderMode(mode style.SurfaceRenderMode) Option {
	panic("not implemented")
}

// WithColorProfile overrides only [Capabilities.ColorProfile].
func WithColorProfile(p ColorProfile) Option {
	panic("not implemented")
}

// WithCapabilities sets explicit terminal [Capabilities] and disables startup probing.
func WithCapabilities(caps Capabilities) Option {
	panic("not implemented")
}

// WithWindowSize sets initial viewport dimensions until a real terminal resize occurs.
func WithWindowSize(w, h int) Option {
	panic("not implemented")
}

// WithEventFilter installs pre-dispatch middleware that can rewrite or drop (return nil) events.
func WithEventFilter(fn func(event.Event) event.Event) Option {
	panic("not implemented")
}

// WithoutCatchPanics re-raises recovered panics after terminal restoration instead of returning [ErrPanic].
func WithoutCatchPanics() Option {
	panic("not implemented")
}

type options struct{}
