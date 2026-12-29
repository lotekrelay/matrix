package runtime

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dispatch"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/paint"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/internal/session"
	"github.com/lotekrelay/matrix/internal/usable"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// defaultSize is that of a terminal that does not tell its own.
var defaultSize = style.Size{W: 80, H: 24}

// Root is a tree and the terminal that it is drawn on.
type Root struct {
	opts   Options
	clock  Clock
	static bool         // The tree is drawn once, and no program is running.
	app    any          // The value of app.Current.
	origin fiber.Origin // Where r was made, which may be inside of an action.
	caps   session.Caps // What the terminal can do, as long as there is none to ask.

	turns
	queue *queue
	wake  chan struct{} // Has a token in it when there may be something to do.
	quit  chan struct{} // Closed when the program is to end.
	ended chan struct{} // Closed when Run is over.

	quitOnce    sync.Once
	ran         atomic.Bool
	interrupted atomic.Bool
	busySince   atomic.Int64 // Since when the loop has been at something, or 0.

	mu       sync.Mutex // Guards the fields up to the next blank line, for other goroutines.
	fibers   *fiber.Root
	terminal *session.Session // Nil until the root is told how to run.
	seed     style.Seed       // What the theme has grown from.
	above    []printed        // What is to be printed above the frame.
	partial  []byte           // The start of a line that was written to the console.
	failure  *failure
	writeErr error

	// What components can read.

	viewport  *state.Store[style.Size]
	focused   *state.Store[bool] // Whether the window has the focus.
	active    *state.Store[*element.Host]
	surrounds *state.Store[surrounds]
	lastInput atomic.Int64 // On the clock, in nanoseconds since the start.
	start     time.Time

	// What belongs to the goroutine of the root.

	tree     *dom.Tree
	host     *host
	events   *dispatch.Dispatcher
	painter  paint.Painter
	writer   *screen.Writer
	rejects  func(*screen.Image) bool // Whether the terminal does not take an image, for the painter to ask.
	frame    screen.Frame
	views    animations
	windows  windows
	frames   registry[func(dt time.Duration)]
	guards   registry[func() bool]
	resumes  registry[func()]
	watchers registry[func()]
	idlers   registry[func()]
	pacing
	output *output // Nil if frames are written on the spot.

	printed   style.Size // Size of a tree that is drawn once.
	inline    bool
	rows      int  // Rows of the last layout, if that is inline.
	unsettled bool // The tree has changed since those who want to know about that were told.
	relayout  bool // The room for the tree is another one.
	repaint   bool // The next frame is to be painted in full.
	redraw    bool // There is to be a next frame, whether or not the tree has changed.
	more      bool // The writer has held something back.
	away      bool // Another program has the terminal.
	drawing   bool // A frame is being made.
	unmounted bool
	repairs   bool // A frame that sends images again is due already.
}

// failure is why the program could not go on.
type failure struct {
	value    any // What it has panicked with, or the error.
	err      error
	info     element.ErrorInfo
	panicked bool
}

// Errors of a root that is asked for what it cannot do.
var (
	errRan    = errors.New("matrix: a root can run only once")
	errStatic = errors.New("matrix: no program is running")
)

// New returns a root that shows nothing yet. It does not touch the terminal.
func New(opts Options) *Root { return newRoot(opts, opts.detect(), false) }

func newRoot(opts Options, caps session.Caps, static bool) *Root {
	r := &Root{
		opts:   opts,
		clock:  opts.Clock,
		static: static,
		origin: fiber.Here(),
		caps:   caps,
		seed:   opts.Theme,
		queue:  newQueue(),
		wake:   make(chan struct{}, 1),
		quit:   make(chan struct{}),
		ended:  make(chan struct{}),
		inline: opts.Window.Modes.Screen == session.ScreenInline,
	}
	if r.clock == nil {
		r.clock = systemClock{}
	}
	r.start = r.clock.Now()
	size := opts.Size
	if size.W <= 0 {
		size.W = defaultSize.W
	}
	if size.H <= 0 {
		size.H = defaultSize.H
	}
	r.viewport = state.NewStore(size)
	r.focused = state.NewStore(true)
	r.active = state.NewStore[*element.Host](nil)
	r.writer = screen.New(terminalOf(caps, opts.Window.Modes.Without), r.inline || static, r.clock.Now)
	r.rejects = r.writer.Rejects
	r.surrounds = state.NewStore(surroundsOf(caps, r.writer.Graphics()))
	theme := r.grow(opts.Theme, r.surrounds.Get())
	r.tree = dom.New(&theme)
	r.tree.Owner = r
	r.host = newHost(r)
	if opts.App != nil {
		r.app = opts.App(r)
	}
	return r
}

// mounted returns the root of the fibers, which it makes when it is called for the first time.
func (r *Root) mounted() *fiber.Root {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fibers == nil {
		r.fibers = fiber.NewRoot(fiber.Config{
			Host:          r.host,
			Clock:         r.clock,
			Wake:          func() { notify(r.wake) },
			Invoke:        func(fn func()) { r.queue.push(call(fn)) },
			Sync:          r.sync,
			IDPrefix:      r.opts.IDPrefix,
			Static:        r.static,
			OnCaught:      told(r.opts.OnCaughtError),
			OnUncaught:    r.uncaught,
			OnRecoverable: told(r.opts.OnRecoverableError),
			Owner:         r,
			Origin:        r.origin,
		})
		if !r.static {
			r.events = r.newDispatcher(r.fibers)
		}
	}
	return r.fibers
}

func told(tell func(err error, info element.ErrorInfo)) func(err error, info fiber.ErrorInfo) {
	if tell == nil {
		return nil
	}
	return func(err error, info fiber.ErrorInfo) { tell(err, element.ErrorInfo(info)) }
}

// Of returns the root that c renders in.
func Of(c *state.Ctx) *Root { return ownerOf(usable.Render(c)) }

func ownerOf(r *fiber.Render) *Root { return r.Root().Owner().(*Root) }

// Self is the root as a source, to get to it from whatever can only read one, such as an app.Root.
var Self = usable.Func(ownerOf)

// Render shows node in place of what r has shown before. In a root that is driven by hand it is on the screen when
// this returns.
func (r *Root) Render(node element.Node) {
	r.mounted().Render(topOf(node))
	if r.driven() {
		r.Flush()
	}
}

// Tree returns the nodes on the screen. They belong to the goroutine of r.
func (r *Root) Tree() *dom.Tree { return r.tree }

// Fibers returns the tree of elements.
func (r *Root) Fibers() *fiber.Root { return r.mounted() }

// Events returns what takes events through the tree and has the focus, or nil if r is only drawn once. It belongs to the
// goroutine of r.
func (r *Root) Events() *dispatch.Dispatcher {
	r.mounted()
	return r.events
}

// Frame returns what was painted last. It belongs to the goroutine of r, and is good until the next frame.
func (r *Root) Frame() *screen.Frame { return &r.frame }

// Screen returns a copy of what the terminal shows.
func (r *Root) Screen() *graphics.Buffer { return r.writer.Screen() }

// Clock returns the clock that r runs on.
func (r *Root) Clock() Clock { return r.clock }

// Static reports whether the tree is only drawn once, with no program running.
func (r *Root) Static() bool { return r.static }

// device returns the terminal, or nil if there is none yet, or never will be.
func (r *Root) device() *session.Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.terminal
}

// Caps returns what the terminal can do.
func (r *Root) Caps() session.Caps {
	if s := r.device(); s != nil {
		return s.Caps()
	}
	return r.caps
}

// shownCaps is Caps with the colors that the windows give the terminal.
func (r *Root) shownCaps() session.Caps {
	if s := r.device(); s != nil {
		return s.ShownCaps()
	}
	return r.Caps()
}

// stopped reports whether the program is to end.
func (r *Root) stopped() bool {
	select {
	case <-r.quit:
		return true
	default:
		return false
	}
}

// stop ends the program as soon as whatever it is doing is done.
func (r *Root) stop() { r.quitOnce.Do(func() { close(r.quit) }) }

// uncaught takes an error that no boundary has caught.
func (r *Root) uncaught(err error, info fiber.ErrorInfo) {
	r.fail(&failure{value: err, err: err, info: element.ErrorInfo(info), panicked: info.Stack != ""})
}

// fail ends the program because of f. The first failure is the one that counts.
func (r *Root) fail(f *failure) {
	r.mu.Lock()
	first := r.failure == nil
	if first {
		r.failure = f
	}
	r.mu.Unlock()
	r.stop()
	if first && r.opts.OnUncaughtError != nil {
		r.opts.OnUncaughtError(f.err, f.info)
	}
}

// Err returns the error that has ended the program and that nothing has caught, or nil.
func (r *Root) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failure == nil {
		return nil
	}
	return r.failure.err
}
