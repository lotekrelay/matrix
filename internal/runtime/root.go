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

// defaultSize is used when neither options nor the terminal provide dimensions.
var defaultSize = style.Size{W: 80, H: 24}

// Root owns a mounted component tree, its DOM, and its terminal session.
type Root struct {
	opts   Options
	clock  Clock
	static bool         // True for one-shot static renders without a live loop.
	app    any          // Value provided to the app.Current context.
	origin fiber.Origin // Call site where the root was created.
	caps   session.Caps // Initial terminal capabilities before a session opens.

	turns
	queue *queue
	wake  chan struct{} // Signaled when work may be ready for the loop.
	quit  chan struct{} // Closed when the program should stop.
	ended chan struct{} // Closed when Run exits.

	quitOnce    sync.Once
	ran         atomic.Bool
	interrupted atomic.Bool
	busySince   atomic.Int64 // Unix nanos when the current loop tick started, or 0 when idle.

	mu       sync.Mutex // Guards the fields in this block across goroutines.
	fibers   *fiber.Root
	terminal *session.Session // Nil until Run or Drive opens a session.
	seed     style.Seed       // Current theme seed.
	above    []printed        // Output queued to print above an inline frame.
	partial  []byte           // Incomplete console line buffered until '\n'.
	failure  *failure
	writeErr error

	// Reactive stores exposed to components.

	viewport  *state.Store[style.Size]
	focused   *state.Store[bool] // Terminal window focus state.
	active    *state.Store[*element.Host]
	surrounds *state.Store[surrounds]
	lastInput atomic.Int64 // Clock offset in nanoseconds since start of the last user input.
	start     time.Time

	// Fields owned exclusively by the root's goroutine.

	tree     *dom.Tree
	host     *host
	events   *dispatch.Dispatcher
	painter  paint.Painter
	writer   *screen.Writer
	rejects  func(*screen.Image) bool // Reports whether the terminal rejected an image.
	frame    screen.Frame
	views    animations
	windows  windows
	frames   registry[func(dt time.Duration)]
	guards   registry[func() bool]
	resumes  registry[func()]
	watchers registry[func()]
	idlers   registry[func()]
	pacing
	output *output // Nil when frames are written synchronously.

	printed   style.Size // Computed size for a static render.
	inline    bool
	rows      int  // Row count from the last inline layout.
	unsettled bool // Tree changed since layout watchers were last notified.
	relayout  bool // Viewport or screen mode changed; full layout needed.
	repaint   bool // Next frame requires a full repaint.
	redraw    bool // Next frame should paint even if the tree did not change.
	more      bool // Screen writer deferred remaining output to the next frame.
	away      bool // Terminal is currently lent to another process or released.
	drawing   bool // Reentrancy guard for draw.
	unmounted bool
	repairs   bool // An image-repair repaint timer is already scheduled.
}

// failure records a fatal error or panic that terminated the program.
type failure struct {
	value    any // Recovered panic value, or err if not panicked.
	err      error
	info     element.ErrorInfo
	panicked bool
}

var (
	errRan    = errors.New("matrix: a root can run only once")
	errStatic = errors.New("matrix: no program is running")
)

// New creates a [Root] configured with opts without opening or touching the
// terminal.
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

// mounted lazily initializes and returns the underlying [*fiber.Root].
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

// Of returns the [Root] owning the render context c.
func Of(c *state.Ctx) *Root { return ownerOf(usable.Render(c)) }

func ownerOf(r *fiber.Render) *Root { return r.Root().Owner().(*Root) }

// Self is a [state.Usable] that resolves to the active [*Root], allowing
// callers that only have a readable source (such as app.Root) to access it.
var Self = usable.Func(ownerOf)

// Render replaces the root element rendered by r with node. Under
// [Root.Drive], Render flushes and draws before returning.
func (r *Root) Render(node element.Node) {
	r.mounted().Render(topOf(node))
	if r.driven() {
		r.Flush()
	}
}

// Tree returns r's DOM tree. The tree must only be accessed on r's goroutine.
func (r *Root) Tree() *dom.Tree { return r.tree }

// Fibers returns r's fiber root, initializing it if needed.
func (r *Root) Fibers() *fiber.Root { return r.mounted() }

// Events returns r's event dispatcher, or nil for a static root. The
// dispatcher must only be accessed on r's goroutine.
func (r *Root) Events() *dispatch.Dispatcher {
	r.mounted()
	return r.events
}

// Frame returns the most recently painted frame. It must only be accessed on
// r's goroutine and remains valid until the next frame is painted.
func (r *Root) Frame() *screen.Frame { return &r.frame }

// Screen returns a snapshot of the current screen buffer.
func (r *Root) Screen() *graphics.Buffer { return r.writer.Screen() }

// Clock returns the [Clock] used by r.
func (r *Root) Clock() Clock { return r.clock }

// Static reports whether r was created for a one-shot static render.
func (r *Root) Static() bool { return r.static }

// device returns the active terminal session, or nil if none is open.
func (r *Root) device() *session.Session {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.terminal
}

// Caps returns the terminal's current capabilities.
func (r *Root) Caps() session.Caps {
	if s := r.device(); s != nil {
		return s.Caps()
	}
	return r.caps
}

// shownCaps returns terminal capabilities with active [Window] color overrides applied.
func (r *Root) shownCaps() session.Caps {
	if s := r.device(); s != nil {
		return s.ShownCaps()
	}
	return r.Caps()
}

// stopped reports whether shutdown has been requested.
func (r *Root) stopped() bool {
	select {
	case <-r.quit:
		return true
	default:
		return false
	}
}

// stop closes r.quit to signal shutdown.
func (r *Root) stop() { r.quitOnce.Do(func() { close(r.quit) }) }

// uncaught records an error that escaped all error boundaries.
func (r *Root) uncaught(err error, info fiber.ErrorInfo) {
	r.fail(&failure{value: err, err: err, info: element.ErrorInfo(info), panicked: info.Stack != ""})
}

// fail records f if no earlier failure exists, stops the program, and notifies
// [Options.OnUncaughtError] on the first failure.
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

// Err returns the first uncaught error that terminated the program, or nil.
func (r *Root) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failure == nil {
		return nil
	}
	return r.failure.err
}
