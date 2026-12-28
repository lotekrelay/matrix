package runtime

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/style"
)

// Clock is the time that a [Root] runs on. It has the methods of app.Clock.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) (stop func())
	Every(d time.Duration, fn func()) (stop func())
}

// Options configures a [Root]. The fields are those of app.Options, and after them what only package app has.
type Options struct {
	Window Window // The outermost window.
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

	// Open is session.New for the types that package app declares.
	Open func(t session.Terminal, cfg session.Config) (*session.Session, error)

	Current any               // The context app.Current,
	App     func(r *Root) any // and its value in the tree of r.

	Errors Errors
}

// Errors are those of package app.
type Errors struct {
	Interrupted, Panic, NoClipboard, InputSignaled error
}

const (
	defaultFPS   = 60
	maxFPS       = 1000
	defaultSlice = 4 * time.Millisecond
)

// interval returns the least time between two frames.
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

// detect returns what can be told about the terminal without asking it.
func (o *Options) detect() session.Caps {
	if o.Capabilities != nil {
		return o.fix(*o.Capabilities)
	}
	return o.fix(session.Detect(o.Env))
}

// fix returns caps with the colors that the options ask for.
func (o *Options) fix(caps session.Caps) session.Caps {
	if o.ColorProfile != session.ProfileAuto {
		caps.ColorProfile = o.ColorProfile
	}
	return caps
}

// CapsOf returns *c as session.Caps, or nil if c is nil.
func CapsOf[C session.CapsShape[P], P ~uint8](c *C) *session.Caps {
	if c == nil {
		return nil
	}
	caps := session.CapsOf(*c)
	return &caps
}
