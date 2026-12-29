package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/style"
)

// Clock provides time and timers for a [Root]. It mirrors app.Clock.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) (stop func())
	Every(d time.Duration, fn func()) (stop func())
}

// Options configures a [Root]. It mirrors app.Options and adds internal hooks
// supplied by package app.
type Options struct {
	Window Window // Default outer window settings.
	Theme  style.Seed

	Terminal     session.Terminal
	Size         style.Size
	Env          []string
	Capabilities *session.Caps
	ColorProfile session.Profile
	ProbeTimeout time.Duration

	FPS               int
	TimeSlice         time.Duration
	Clock             Clock
	SpatialNavigation bool
	IDPrefix          string

	Filter func(event.Event) event.Event

	OnCaughtError      func(err error, info element.ErrorInfo)
	OnUncaughtError    func(err error, info element.ErrorInfo)
	OnRecoverableError func(err error, info element.ErrorInfo)
	Repanic            bool

	// Open creates the terminal session (wired by package app to session.New).
	Open func(t session.Terminal, cfg session.Config) (*session.Session, error)

	Current any               // Context key for app.Current.
	App     func(r *Root) any // Constructs the app.Current context value for r.

	Errors Errors
}

// Errors holds sentinel errors provided by package app.
type Errors struct {
	Interrupted, Panic, NoClipboard, InputSignaled error
}

const (
	defaultFPS   = 60
	maxFPS       = 1000
	defaultSlice = 4 * time.Millisecond
)

// interval returns the minimum duration between consecutive frames.
func (o *Options) interval() time.Duration {
	if o.FPS <= 0 {
		return time.Second / defaultFPS
	}
	return time.Second / time.Duration(min(o.FPS, maxFPS))
}

func (o *Options) slice() time.Duration {
	if o.TimeSlice <= 0 {
		return defaultSlice
	}
	return o.TimeSlice
}

// detect determines initial terminal capabilities without probing the device.
func (o *Options) detect() session.Caps {
	if o.Capabilities != nil {
		return o.fix(*o.Capabilities)
	}
	return o.fix(session.Detect(o.Env))
}

// fix applies any explicit [Options.ColorProfile] override to caps.
func (o *Options) fix(caps session.Caps) session.Caps {
	if o.ColorProfile != session.ProfileAuto {
		caps.ColorProfile = o.ColorProfile
	}
	return caps
}

// CapsOf converts c to a [*session.Caps], returning nil if c is nil.
func CapsOf[C session.CapsShape[P], P ~uint8](c *C) *session.Caps {
	if c == nil {
		return nil
	}
	caps := session.CapsOf(*c)
	return &caps
}
