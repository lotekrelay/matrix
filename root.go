package matrix

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// ErrInterrupted is returned by [Run], [RunContext], and [Root.Run] when the application exits
// due to an unhandled Ctrl+C interrupt or a termination signal (SIGINT, SIGTERM or SIGHUP).
var ErrInterrupted = errors.New("matrix: program interrupted")

// ErrPanic is wrapped in the error returned by [Run], [RunContext], and [Root.Run] when the
// main loop recovers from an uncaught panic after restoring the terminal.
var ErrPanic = errors.New("matrix: program panicked")

// Clock abstracts wall-clock time and scheduled timers so time-dependent UI logic can be
// driven deterministically in tests.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) Cleanup
	Every(d time.Duration, fn func()) Cleanup
}

// Option configures a [Root] passed to [Run], [RunContext], or [CreateRoot],
// or one-shot static output passed to [RenderString] and [Fprint].
type Option func(*options)

// WithTheme sets the active Neo [Theme]. A zero Theme{} is not a theme and is ignored, here as in
// [WithAutoTheme] and [Root.SetTheme]: start from [BuildTheme] or one of the default themes.
func WithTheme(th Theme) Option {
	return func(o *options) {
		if th.initialized {
			o.Theme = th
			o.HasTheme = true
		}
	}
}

// WithAutoTheme detects dark or light terminal backgrounds via OSC 11 and live DEC mode 2031
// notifications. Optional custom (dark, light) themes may be passed; otherwise [DefaultDarkTheme]
// and [DefaultLightTheme] are used.
func WithAutoTheme(themes ...Theme) Option {
	return func(o *options) {
		o.AutoTheme = true
		if len(themes) >= 1 && themes[0].initialized {
			o.DarkTheme = themes[0]
		}
		if len(themes) >= 2 && themes[1].initialized {
			o.LightTheme = themes[1]
		}
	}
}

// WithInline renders an auto-sizing interactive UI block inline below the shell prompt instead of
// on the full-screen alternate buffer.
func WithInline() Option { return func(o *options) { o.Inline = true } }

// WithMouse configures baseline terminal pointer tracking ([MouseModeNone], [MouseModeCell], or [MouseModeAll])
// in either alt-screen or inline mode.
func WithMouse(mode MouseMode) Option { return func(o *options) { o.Mouse = mode } }

// WithFPS sets the target frame rate cap (default 60).
func WithFPS(fps int) Option { return func(o *options) { o.TargetFPS = fps } }

// WithTimeSlice sets how long a concurrent transition render may run before yielding to input.
func WithTimeSlice(d time.Duration) Option { return func(o *options) { o.TimeSlice = d } }

// WithTerminal runs on a custom [Terminal] backend (for SSH, WebSockets, or headless tests).
// WithTerminal and [WithIO] each replace the backend the other chose, so the last one given wins.
func WithTerminal(t Terminal) Option {
	return func(o *options) {
		o.Terminal = t
		o.CustomIO, o.Input, o.Output = false, nil, nil
	}
}

// WithIO binds custom input and output streams, such as WithIO(os.Stdin, os.Stderr) to keep
// stdout free for piping. Where in or out is an [os.File] open on a terminal, that terminal is put in
// raw mode and decides the size and its changes, and its signals are handled. Between other streams,
// such as those of an SSH session, there is neither raw mode nor signals: the viewport is that of
// [WithWindowSize], or 80 by 24, until [Root.Dispatch] delivers a [ResizeEvent]. Passing a nil in
// disables input reading and suppresses all terminal capability queries.
//
// Input is left alone while [Root.Exec] or [Root.ReleaseTerminal] gives the terminal away and once Run
// has returned. To stop a read that is waiting then, in has to be an [os.File], or have a
// SetReadDeadline method like [net.Conn]; the deadline is cleared afterwards. The wait on any other
// reader goes on until its Read returns, so the first input after that point still goes to Matrix: it
// is handled once the terminal is restored, and lost if Run has returned. A reader that does not
// survive an expired deadline, as with some WebSocket packages, must not expose that method.
//
// A carriage return is Enter and a line feed is Ctrl+J, which acts as Enter where nothing handles it. If
// in is a file or a pipe, a line feed is always Enter, so a script can feed lines. A carriage return with
// a line feed right behind it is a single Enter: in the same read, in the next one within 15 milliseconds,
// or, from a file or a pipe, in the next one at any time. A line feed that comes later is a Ctrl+J of its
// own. So the two count as Enter and Ctrl+J if the transport holds up the line feed for longer, and as one
// Enter if it holds up the keys of a person until they arrive in one read. Bracketed pastes keep their
// line ends.
//
// WithIO and [WithTerminal] each replace the backend the other chose, so the last one given wins.
func WithIO(in io.Reader, out io.Writer) Option {
	return func(o *options) {
		o.Terminal = nil
		o.CustomIO, o.Input, o.Output = true, in, out
	}
}

// WithEnv supplies explicit KEY=VALUE environment variables for capability detection (such as
// per-session SSH environments) instead of reading process-global [os.Getenv]. It decides the color
// profile and the protocols on every backend, including a [Terminal] that reports its own.
func WithEnv(env []string) Option {
	return func(o *options) {
		o.Env = slices.Clone(env)
		o.HasEnv = true
	}
}

// WithClock replaces the runtime [Clock].
func WithClock(clk Clock) Option { return func(o *options) { o.Clock = clk } }

// WithSpatialNavigation enables Alt+Arrow geometric focus movement.
func WithSpatialNavigation() Option { return func(o *options) { o.SpatialNavigation = true } }

// WithProbeTimeout bounds the startup terminal capability probe (default 120ms, which 0 also
// selects). A negative d turns the probe off, as do [WithCapabilities], a [ProfilePlain] terminal
// and one without input.
func WithProbeTimeout(d time.Duration) Option { return func(o *options) { o.ProbeTimeout = d } }

// Feature is a terminal feature a live [Root] uses unless [Without] turns it off.
type Feature uint8

// Feature constants name the terminal features [Without] can turn off.
const (
	// FeatureSignals is the interception of OS signals by the backend of a local terminal (SIGINT,
	// SIGTERM, SIGHUP, SIGTSTP, SIGCONT, SIGWINCH), and of SIGINT and SIGQUIT while [Root.Exec] or
	// [Root.ReleaseTerminal] lends such a terminal to another program. Without it the host application
	// owns the process's signal handlers, and [Root.Suspend] is not available. On a custom [Terminal]
	// only the part about lending the terminal applies, and only if that is a local one.
	FeatureSignals Feature = 1 << iota
	// FeatureSyncOutput is DEC mode 2026 synchronized output framing.
	FeatureSyncOutput
	// FeatureScrollRegions is scrolling with VT102 DECSTBM margins. Without it scrolled rows are
	// rewritten.
	FeatureScrollRegions
	// FeatureBracketedPaste is DEC mode 2004 bracketed paste. [WindowProps.Paste] overrides it
	// while a [Window] is mounted.
	FeatureBracketedPaste
	// FeatureFocusReporting is DEC mode 1004 terminal window focus reporting.
	FeatureFocusReporting
)

func (f Feature) has(x Feature) bool { return f&x != 0 }

// Without turns off terminal features that are otherwise used wherever the terminal supports them.
func Without(features ...Feature) Option {
	return func(o *options) {
		for _, f := range features {
			o.Without |= f
		}
	}
}

// WithRenderMode selects how Matrix renders surfaces and controls:
//   - [RenderAuto] (default): pixels where the terminal can place them under its own text,
//     and text rendering otherwise. Text is always the terminal's own.
//   - [RenderPixels]: pixels wherever the terminal can show them, drawing the whole screen as
//     one image where that is the only way, and falling back to text when unavailable.
//   - [RenderText]: forces the text renderer across every terminal.
//
// The mode replaces the one in every theme the root is given: by [WithTheme], as either half of
// [WithAutoTheme], by default, or later by [Root.SetTheme]. Use it to set the mode for the whole
// application, and [Theme.WithRenderMode] to give one theme a mode of its own.
func WithRenderMode(mode SurfaceRenderMode) Option {
	return func(o *options) {
		o.RenderMode = mode
		o.HasRenderMode = true
	}
}

// WithColorProfile overrides the terminal's [ColorProfile] and nothing else, in live and static
// rendering alike: every other capability is still detected and, in a live [Root], probed.
// Only [ProfilePlain] reaches further, since it rules out escape sequences altogether. Use
// [WithCapabilities] to fix the whole set.
func WithColorProfile(p ColorProfile) Option {
	return func(o *options) {
		o.ColorProfile = p
		o.HasColorProfile = true
	}
}

// WithCapabilities supplies explicit terminal [Capabilities] for live or static rendering,
// in place of detecting them. It also turns off the startup probe, so the terminal cannot change
// them; [WithColorProfile] overrides one field and keeps the probe.
func WithCapabilities(caps Capabilities) Option {
	return func(o *options) {
		o.Caps = caps
		o.HasCaps = true
	}
}

// WithWindowSize sets the initial viewport width and/or height in terminal cells (values <= 0 are ignored).
// For [RenderString] and [Fprint], an omitted or non-positive height auto-sizes to content height (up to 4096 rows).
// In a live [Root] the size holds, also across [Root.Exec], [Root.Suspend] and [Root.RestoreTerminal],
// until the terminal itself is resized. From then on the viewport follows the terminal.
func WithWindowSize(w, h int) Option {
	return func(o *options) {
		if w > 0 {
			o.WindowWidth = w
		}
		if h > 0 {
			o.WindowHeight = h
		}
	}
}

// WithEventFilter registers a middleware callback invoked before each input [Event]
// ([KeyEvent], [MouseEvent], [PasteEvent], or [ResizeEvent]) is dispatched. Returning nil
// drops the event; returning a modified event dispatches the replacement.
func WithEventFilter(fn func(Event) Event) Option {
	return func(o *options) { o.EventFilter = fn }
}

// WithoutCatchPanics disables default panic-to-[ErrPanic] conversion in [Root.Run]. The terminal
// is still restored before the original panic is re-raised.
func WithoutCatchPanics() Option {
	return func(o *options) { o.WithoutCatchPanics = true }
}

// Root coordinates terminal input, fiber reconciliation, layout, painting and VT output.
type Root struct {
	opts         options
	term         Terminal
	job          jobController // term, if it is one.
	ownModes     *modeTracker  // The modes of a term that is no ModeSetter, guarded by termWriteMu.
	interrupts   chan os.Signal
	clock        Clock
	renderer     *diffRenderer
	compositor   *pixelCompositor
	wasFullPixel bool
	pixelOut     []byte
	host         *hostTree
	reconciler   *reconciler
	focus        *focusManager
	overlay      overlayState

	updateTheme func(func(*Override)) // What [UseThemeControls] returns outside a [ThemeProvider].
	rootEl      Node

	mu               sync.Mutex
	width, height    int
	termSize         Rect // What the terminal reported last.
	viewport         Rect // The viewport used until the terminal reports another size than termSize.
	theme            Theme
	override         Override
	caps             Capabilities
	probeState       *probeState
	winState         appliedWindowState
	windowFocused    bool
	lastInputAt      time.Time
	hoveredNode      *HostNode
	hoverPath        []*HostNode
	mouseShape       MouseShape
	capturedNode     *HostNode // Receives the drags and the release of the left mouse button while it is down.
	lastPress        mousePress
	hoverScratch     []*HostNode
	flushing         bool
	forceFull        bool
	needFrame        bool
	committed        bool
	gfxErrIDs        []uint32
	gfxHealDue       bool
	gfxHealArmed     bool
	gfxHealed        bool
	gfxHealAt        time.Time
	lastClipboard    string
	hasClipboard     bool
	lastPrimary      string
	hasPrimary       bool
	abovePending     []string
	terminalReleased atomic.Bool
	releasedFromRaw  bool
	osc7577Token     string

	cursorPosQ          queryQueue[cursorPositionEvent]
	cursorPosLateCount  int
	cursorPosGraceUntil time.Time
	cursorColorQ        queryQueue[cursorColorEvent]
	clipboardInFlight   atomic.Int32
	queryPendingCount   atomic.Int32

	keySubs           [KeyPhaseRelease + 1]subList[func(*KeyEvent)]
	pasteSubs         subList[func(*PasteEvent)]
	activitySubs      subList[func()]
	sizeSubs          subList[func()]
	winFocusSubs      subList[func()]
	held              map[heldInput]uint64 // The hold of each input that is down.
	holds             uint64
	heldSubs          subList[func()]
	pressSubs         subList[func(*HostNode)] // Told what each mouse press hit, after its handlers.
	typing            bool
	typingSubs        subList[func()]
	clipboardSubs     subList[func(string, bool)]
	quitGuards        subList[func() bool]
	resumeSubs        subList[func()]
	frameSubs         subList[func(time.Duration)]
	frameSubSnap      []func(time.Duration)
	frameClockActive  bool
	lastHeadlessFrame time.Time
	hasFrameSubs      atomic.Bool
	focusQ            []focusMove
	lastWriteDur      atomic.Int64
	interrupted       atomic.Bool

	events        *eventQueue
	requests      chan loopRequest
	wakeCh        chan struct{}
	flushCh       chan []byte
	writeErr      error
	freeBufCh     chan []byte
	flushDoneCh   chan struct{}
	flushInFlight atomic.Int32
	flushWG       sync.WaitGroup
	termWriteMu   sync.Mutex
	termRestored  atomic.Bool
	rawEntered    atomic.Bool
	quitOnce      sync.Once
	quitCh        chan struct{}
	inputStopOnce sync.Once
	inputStopCh   chan struct{}
	inputDone     chan struct{}
	workerWG      sync.WaitGroup
	workerMu      sync.Mutex
	workersClosed bool
	baseDoneOnce  sync.Once
	baseDone      chan struct{}

	// driveMu is held by the goroutine that owns the tree while no Run is active, and driverGID names
	// the owner, whether that is one or the goroutine of an active Run.
	driveMu            sync.Mutex
	driverGID          atomic.Uint64
	loopActive         atomic.Bool
	pointerPressGID    atomic.Uint64
	loopBusySince      atomic.Int64
	resetTickAfterExec atomic.Bool
	ran                atomic.Bool
	runDone            chan struct{}
	abandoned          atomic.Bool
	unmountAsked       atomic.Bool
	shuttingDown       atomic.Bool
	tornDown           bool // Only the owner of the tree uses it.
	emergencyOnce      sync.Once
}

// CreateRoot opens (or wraps) the configured terminal and returns a [Root] ready to render into.
func CreateRoot(opts ...Option) (*Root, error) {
	return newRoot(buildOptions(opts))
}

// Render sets the root element tree, replacing any previous one. It may be called before [Root.Run]
// and safely from any goroutine while the application is running.
func (e *Root) Render(element Node) {
	e.mu.Lock()
	e.rootEl = element
	e.mu.Unlock()
	e.reconciler.Render(e.buildRootElement())
}

// Run starts the terminal event and render loop and blocks until [Root.Quit], [Root.Unmount],
// Ctrl+C ([ErrInterrupted]), the end of the input, or ctx cancellation. A root that was stopped before
// Run stays stopped, and Run returns at once. A root runs only once: every further call returns an
// error, whether the first is still running or not.
func (e *Root) Run(ctx context.Context) error {
	if !e.ran.CompareAndSwap(false, true) {
		return errors.New("matrix: Root.Run was already called")
	}
	defer close(e.runDone)
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		e.forceQuit()
	}
	stop := context.AfterFunc(ctx, e.forceQuit)
	defer stop()
	if err := e.run(); err != nil {
		return err
	}
	return ctx.Err()
}

// Quit requests a graceful application exit, consulting any mounted [UseBeforeQuit] guards first. The
// guards run on the goroutine that renders: called from another one while [Root.Run] is active, Quit
// returns without waiting for their answer.
func (e *Root) Quit() {
	e.mu.Lock()
	guarded := e.quitGuards.len() > 0
	e.mu.Unlock()
	switch {
	case !guarded:
		e.forceQuit()
	case e.isStopping():
	case !e.drive(func() {
		if e.allowQuit() {
			e.forceQuit()
		}
	}):
		e.events.push(loopCall(e.Quit))
	}
}

// Unmount unconditionally stops the root, runs effect cleanups, detaches refs, and restores and closes
// the terminal. It returns when that is done, unless it is called from inside the root's own work, such
// as an event handler, a ref or an effect: then the root stops as soon as that work is finished.
func (e *Root) Unmount() {
	e.forceQuit()
	if !e.drive(func() { e.unmountAsked.Store(true) }) {
		e.waitRunDone()
	}
}

// FlushSync runs fn (when non-nil) on the urgent priority lane and asks for a frame. While [Root.Run]
// is active the loop draws that frame after FlushSync returns. In headless mode FlushSync drives
// reconciliation, layout, paint, and passive effects itself before it returns, and once the root has
// stopped it draws nothing. The [FlushSync] function for components only sets the priority of the updates.
func (e *Root) FlushSync(fn func()) {
	if fn != nil {
		e.reconciler.RunWithUrgentLane(fn)
	}
	if e.loopActive.Load() || !e.drive(e.flushSync) {
		e.wake()
	}
}

// StartTransition schedules every state update inside fn on an interruptible transition lane.
func (e *Root) StartTransition(fn func()) {
	switch {
	case fn == nil:
	case e.static():
		// There is no later frame to leave the updates to.
		fn()
	default:
		e.reconciler.StartTransition(fn)
	}
}

// Dispatch delivers an input [Event] ([KeyEvent], [MouseEvent], [PasteEvent], or [ResizeEvent])
// to the root. A root that has stopped ignores it. The size of a [ResizeEvent] holds until the terminal
// reports a new one, which the streams of [WithIO] never do.
func (e *Root) Dispatch(ev Event) {
	if ev == nil {
		return
	}
	if rs, ok := ev.(ResizeEvent); ok && rs.Width > 0 && rs.Height > 0 {
		e.mu.Lock()
		e.viewport = Rect{W: rs.Width, H: rs.Height}
		e.mu.Unlock()
	}
	if e.loopActive.Load() || !e.drive(func() {
		if !e.shuttingDown.Load() {
			e.injectEvent(ev)
			e.flushSync()
		}
	}) {
		e.events.push(ev)
	}
}

// Screen returns a copy of the cells most recently flushed by the renderer. It may be called from any
// goroutine.
func (e *Root) Screen() *Buffer {
	return e.renderer.screen()
}

// SetTheme replaces the application Neo [Theme] at runtime, and drops the [Override] that was laid over the
// theme before it. Under [WithAutoTheme] th takes the place of the dark or the light theme, whichever it
// is, and [Override.Mode] is set to its mode, so that it stays when the terminal changes between
// dark and light; an update that sets it to [ModeAuto] has the root follow the terminal again.
//
// It is the theme of the root that changes, also when called from inside a [ThemeProvider]. Use
// [UseThemeControls] to change the theme of the provider.
func (e *Root) SetTheme(th Theme) {
	if !th.initialized || e.static() {
		return
	}
	e.mu.Lock()
	e.opts.replace(e.opts.withRenderMode(th))
	e.override = Override{}
	if e.opts.AutoTheme {
		e.override.Mode = th.Mode
	}
	changed := e.resolveThemeLocked()
	e.mu.Unlock()
	if changed {
		e.scheduleRootRefresh()
	}
}

// Theme returns the currently active Neo [Theme] of the root. Inside a [ThemeProvider], [UseTheme] and
// [UseThemeControls] return the theme of the provider.
func (e *Root) Theme() Theme {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.theme
}

// WindowSize returns the current terminal viewport rectangle.
func (e *Root) WindowSize() Rect {
	e.mu.Lock()
	defer e.mu.Unlock()
	return Rect{W: e.width, H: e.height}
}

// WindowFocused reports whether the terminal emulator window currently has OS focus (DECSET 1004).
func (e *Root) WindowFocused() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.windowFocused
}

// LastInputAt returns the timestamp of the most recent keyboard, mouse, or paste input event,
// or the root creation timestamp if no input has arrived yet.
func (e *Root) LastInputAt() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastInputAt
}

// Bell emits the terminal alert bell (BEL, 0x07) unless the terminal uses [ProfilePlain]
// or output is inactive.
func (e *Root) Bell() {
	_ = e.whileLive(func(Capabilities) error {
		_, err := io.WriteString(e.term, "\x07")
		return err
	})
}

// parked reports whether another program has the terminal: a command run by [Root.Exec], or the shell
// that a suspended process went back to, until the loop has handled the resume.
func (e *Root) parked() bool {
	return e.terminalReleased.Load() || (e.job != nil && e.job.outputHeld())
}

// whileLive runs write holding the terminal's write lock, passing the current capabilities. It
// returns an error without running write when the root is stopping, has let another program have the
// terminal, or draws in [ProfilePlain].
func (e *Root) whileLive(write func(Capabilities) error) error {
	live := func() error {
		if e.isStopping() {
			return context.Canceled
		}
		if e.parked() {
			return errors.New("matrix: terminal is released")
		}
		return nil
	}
	if err := live(); err != nil {
		return err
	}
	if !e.lockTermWrite() {
		return errOutputUnavailable
	}
	defer e.termWriteMu.Unlock()
	if err := live(); err != nil {
		return err
	}
	caps := e.Capabilities()
	if caps.ColorProfile == ProfilePlain {
		return errors.New("matrix: escape sequences disabled in plain profile")
	}
	return write(caps)
}

var errOutputUnavailable = errors.New("matrix: terminal output unavailable")

// Notify emits a terminal desktop notification using the best protocol supported by the active
// terminal capabilities (OSC 99 for Kitty, OSC 777 for rxvt/WezTerm/Ghostty/foot/VTE, or OSC 9
// fallback). It is a no-op under [ProfilePlain], when both Title and Body are empty, or when
// [Notification.OnlyWhenUnfocused] is set while the terminal window has focus.
func (e *Root) Notify(n Notification) {
	_ = e.whileLive(func(caps Capabilities) error {
		// With focus reports off the window's focus is unknown, which must not read as focused.
		if n.OnlyWhenUnfocused && !e.opts.Without.has(FeatureFocusReporting) && e.WindowFocused() {
			return nil
		}
		seq := encodeNotification(n, caps)
		if seq == "" {
			return nil
		}
		_, err := io.WriteString(e.term, seq)
		return err
	})
}

// ActiveFocusID returns the ID of the currently focused element, or "" when nothing is focused.
func (e *Root) ActiveFocusID() string {
	return e.focus.Active()
}

// FocusVisible reports whether the focused element should draw a focus indicator
// (:focus-visible): always, except after a pointer press put focus there and before the
// keyboard is used again.
func (e *Root) FocusVisible() bool {
	return e.focus.FocusVisible()
}

// SetFocus moves keyboard focus to the element identified by id and marks it as focused. Called
// from a handler answering a pointer press, it places focus the way the press itself does:
// without a focus indicator until the keyboard is used. An element behind an open focus trap
// ([Props.FocusTrap]) cannot take focus from it: it gets the focus if what the caller goes on to
// render closes the trap.
func (e *Root) SetFocus(id string) {
	if e.static() {
		return
	}
	if gid := e.pointerPressGID.Load(); gid != 0 && gid == currentGoroutineID() {
		e.focus.SetPointerFocus(id)
		return
	}
	e.focus.SetFocus(id)
}

// Blur clears active keyboard focus so no element is focused.
func (e *Root) Blur() {
	e.focus.Blur()
}

// MoveFocus moves keyboard focus geometrically in dir using computed host layout rectangles, and
// reports whether it moved. Called from another goroutine while [Root.Run] is active, it waits for the
// loop to do it between frames.
func (e *Root) MoveFocus(dir FocusDirection) (moved bool) {
	if e.static() {
		return false
	}
	_ = e.onLoop(func() error {
		moved = e.focus.MoveSpatial(e.host.Root, e.host.Portals, dir)
		return nil
	}, nil)
	return moved
}

// Clock returns the active [Clock] used by timers and time-based hooks.
func (e *Root) Clock() Clock {
	return e.clock
}

// Capabilities returns the negotiated or simulated terminal [Capabilities].
func (e *Root) Capabilities() Capabilities {
	var caps Capabilities
	if cn, ok := e.term.(CapabilityNegotiator); ok {
		caps = cn.Capabilities()
	} else {
		e.mu.Lock()
		caps = e.caps
		e.mu.Unlock()
	}
	e.opts.overrideColorProfile(&caps)
	return caps
}

// drawCaps is [Root.Capabilities] with the default colors that the mounted [Window]s give the terminal.
func (e *Root) drawCaps() Capabilities {
	caps := e.Capabilities()
	e.mu.Lock()
	fg, bg := e.winState.termFG, e.winState.termBG
	e.mu.Unlock()
	if fg.IsSet() && !fg.IsDefault() {
		caps.ForegroundColor, caps.HasForeground = fg, true
	}
	if bg.IsSet() && !bg.IsDefault() {
		caps.BackgroundColor, caps.HasBackground, caps.BackgroundIsDark = bg, true, bg.Luminance() < 0.5
	}
	return caps
}

// PrintAbove renders each non-nil node once at the root's live width, theme, and capabilities
// and inserts the resulting styled output above the live inline UI block.
// On the alternate screen, PrintAbove is a safe no-op.
func (e *Root) PrintAbove(nodes ...Node) {
	if len(nodes) == 0 || e.static() {
		return
	}
	e.mu.Lock()
	w := e.width
	th := e.theme
	e.mu.Unlock()
	if w <= 0 {
		w = 80
	}
	opts := options{
		WindowWidth: w,
		Theme:       th,
		HasTheme:    true,
		Caps:        e.drawCaps(),
		HasCaps:     true,
		Clock:       e.clock,
	}
	var lines []string
	for _, node := range nodes {
		if node == nil {
			continue
		}
		lines = append(lines, renderNodeString(node, opts))
	}
	if len(lines) == 0 {
		return
	}
	e.mu.Lock()
	e.abovePending = append(e.abovePending, lines...)
	e.needFrame = true
	e.mu.Unlock()
	if e.loopActive.Load() {
		e.wake()
	}
}

// Suspend hands control back to the parent shell via POSIX job control (Ctrl+Z / SIGTSTP) and
// automatically restores raw rendering and invokes [UseResume] callbacks on fg (SIGCONT). It returns
// [errors.ErrUnsupported] where there is no such shell or [FeatureSignals] is off: only the Unix backends
// of this package can suspend, not a custom [Terminal].
func (e *Root) Suspend() error {
	return e.onLoop(func() error { return e.suspendImmediate(false) }, nil)
}

// ReleaseTerminal temporarily parks Matrix's input reader and flusher, clears graphics/window
// overrides, and restores normal cooked terminal modes so external interactive commands can run. Until
// [Root.RestoreTerminal], Ctrl+C and Ctrl+\ at a local terminal do not end this process, only such a
// command (see [FeatureSignals]). A custom [Terminal] gives up its input if it is a [TerminalReleaser].
func (e *Root) ReleaseTerminal() error {
	return e.onLoop(e.releaseTerminalImmediate, nil)
}

// RestoreTerminal re-enters raw terminal mode after [Root.ReleaseTerminal], refreshes viewport
// dimensions, reapplies declarative [Window] state, forces a clean full redraw, and notifies [UseResume].
func (e *Root) RestoreTerminal() error {
	return e.onLoop(e.restoreTerminalImmediate, nil)
}

// Exec suspends the TUI via [Root.ReleaseTerminal], attaches the active TTY to cmd's nil standard
// streams, scrubs OSC7577_TOKEN from the child environment, executes cmd.Run(), and restores the
// TUI via [Root.RestoreTerminal]. A custom [Terminal] names its TTY as a [TerminalReleaser]; without
// that cmd gets the standard streams of this process.
func (e *Root) Exec(cmd *exec.Cmd) error {
	if cmd == nil {
		return nil
	}
	return e.onLoop(func() error { return e.runExecImmediate(cmd) }, context.Canceled)
}

// QueryCursorPosition queries the terminal's current 0-based cursor column and row via DSR (CSI 6 n).
func (e *Root) QueryCursorPosition(ctx context.Context) (x, y int, err error) {
	ev, err := queryTerminal(ctx, e, &e.cursorPosQ, seqQueryCursorPosition, e.noteCursorPosCancelLocked)
	if err != nil {
		return 0, 0, err
	}
	return ev.X, ev.Y, nil
}

// QueryCursorColor queries the terminal's current hardware cursor color via OSC 12.
func (e *Root) QueryCursorColor(ctx context.Context) (Color, error) {
	ev, err := queryTerminal(ctx, e, &e.cursorColorQ, seqQueryOSC12Cursor, nil)
	if err != nil {
		return NoColor, err
	}
	return ev.Color, nil
}

// Run mounts element, renders it on the terminal, and blocks until the application quits.
// If the user exits via an unhandled Ctrl+C, Run returns [ErrInterrupted].
func Run(element Node, opts ...Option) error {
	return RunContext(context.Background(), element, opts...)
}

// RunContext mounts element like [Run] and stops when ctx is canceled.
func RunContext(ctx context.Context, element Node, opts ...Option) error {
	root, err := CreateRoot(opts...)
	if err != nil {
		return err
	}
	root.Render(element)
	return root.Run(ctx)
}

const (
	defaultWorkerGrace        = 250 * time.Millisecond
	defaultFlushGrace         = 500 * time.Millisecond
	defaultUnmountGrace       = time.Second
	defaultEmergencyGrace     = 2 * time.Second
	defaultInputStallPatience = 2 * time.Second
)

type options struct {
	Terminal           Terminal
	CustomIO           bool
	Input              io.Reader
	Output             io.Writer
	Env                []string
	HasEnv             bool
	Clock              Clock
	TargetFPS          int
	TimeSlice          time.Duration
	Theme              Theme
	HasTheme           bool
	AutoTheme          bool
	DarkTheme          Theme
	LightTheme         Theme
	Inline             bool
	Mouse              MouseMode
	Without            Feature
	ProbeTimeout       time.Duration
	SpatialNavigation  bool
	RenderMode         SurfaceRenderMode
	HasRenderMode      bool
	ColorProfile       ColorProfile
	HasColorProfile    bool
	Caps               Capabilities
	HasCaps            bool
	WindowWidth        int
	WindowHeight       int
	EventFilter        func(Event) Event
	WithoutCatchPanics bool
}

func buildOptions(opts []Option) options {
	dark := DefaultDarkTheme()
	o := options{Theme: dark, DarkTheme: dark, LightTheme: DefaultLightTheme()}
	for _, fn := range opts {
		if fn != nil {
			fn(&o)
		}
	}
	for _, th := range []*Theme{&o.Theme, &o.DarkTheme, &o.LightTheme} {
		*th = o.withRenderMode(*th)
	}
	return o
}

// withRenderMode returns th in the mode of [WithRenderMode], if that was given.
func (o *options) withRenderMode(th Theme) Theme {
	if o.HasRenderMode {
		th.RenderMode = o.RenderMode
	}
	return th
}

// overrideColorProfile puts the profile of [WithColorProfile], if given, in caps.
func (o *options) overrideColorProfile(caps *Capabilities) {
	if o.HasColorProfile {
		caps.ColorProfile = o.ColorProfile
	}
	sanitizePlainCapabilities(caps)
}

// pick returns the theme for mode. Under [WithAutoTheme] that is the dark or the light one, for
// [ModeAuto] the one that suits the terminal background once that is known; otherwise it is the
// configured one.
func (o *options) pick(mode ThemeMode, caps Capabilities) Theme {
	light := caps.HasBackground && !caps.BackgroundIsDark
	if mode != ModeAuto {
		light = mode == ModeLight
	}
	switch {
	case !o.AutoTheme || mode == ModeAuto && !caps.HasBackground && o.HasTheme:
		return o.Theme
	case light:
		return o.LightTheme
	default:
		return o.DarkTheme
	}
}

// replace puts th in the place of the configured theme, and under [WithAutoTheme] of the dark or light
// one as well.
func (o *options) replace(th Theme) {
	o.Theme, o.HasTheme = th, true
	switch {
	case !o.AutoTheme:
	case th.Mode == ModeLight:
		o.LightTheme = th
	default:
		o.DarkTheme = th
	}
}

// modes are the terminal modes the root asks for while no [Window] changes them.
func (o *options) modes() TerminalModes {
	return TerminalModes{
		AltScreen:      !o.Inline,
		Mouse:          o.Mouse,
		BracketedPaste: !o.Without.has(FeatureBracketedPaste),
		FocusReporting: !o.Without.has(FeatureFocusReporting),
		KittyKeyboard:  defaultKittyKeyboardFlags,
	}
}

type focusMove struct{ prev, next string }

type queryQueue[T any] struct {
	mu      sync.Mutex
	waiters []chan T
}

func (q *queryQueue[T]) enqueue(ch chan T) {
	q.mu.Lock()
	q.waiters = append(q.waiters, ch)
	q.mu.Unlock()
}

func (q *queryQueue[T]) removeLocked(target chan T) bool {
	for i, ch := range q.waiters {
		if ch == target {
			copy(q.waiters[i:], q.waiters[i+1:])
			q.waiters[len(q.waiters)-1] = nil
			q.waiters = q.waiters[:len(q.waiters)-1]
			return true
		}
	}
	return false
}

func (q *queryQueue[T]) remove(target chan T) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.removeLocked(target)
}

func (q *queryQueue[T]) removeWith(target chan T, onRemovedLocked func()) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.removeLocked(target) {
		return false
	}
	if onRemovedLocked != nil {
		onRemovedLocked()
	}
	return true
}

func (q *queryQueue[T]) popLocked() (chan T, bool) {
	if len(q.waiters) == 0 {
		return nil, false
	}
	ch := q.waiters[0]
	copy(q.waiters, q.waiters[1:])
	q.waiters[len(q.waiters)-1] = nil
	q.waiters = q.waiters[:len(q.waiters)-1]
	return ch, true
}

func (q *queryQueue[T]) deliver(ev T) bool {
	q.mu.Lock()
	ch, ok := q.popLocked()
	q.mu.Unlock()
	if !ok {
		return false
	}
	if ch != nil {
		ch <- ev
	}
	return true
}

func decPositive(a *atomic.Int32) bool {
	for {
		cur := a.Load()
		if cur <= 0 {
			return false
		}
		if a.CompareAndSwap(cur, cur-1) {
			return true
		}
	}
}

type appliedWindowState struct {
	modes       TerminalModes
	title       string
	hasTitle    bool
	termFG      Color
	termBG      Color
	progress    ProgressBar
	hasProgress bool
	status      ProgramStatus
	hasStatus   bool
	resume      ProgramResume
	hasResume   bool
}

func (a appliedWindowState) equal(b appliedWindowState) bool {
	return a.modes == b.modes &&
		a.title == b.title &&
		a.hasTitle == b.hasTitle &&
		a.termFG == b.termFG &&
		a.termBG == b.termBG &&
		a.progress == b.progress &&
		a.hasProgress == b.hasProgress &&
		a.status == b.status &&
		a.hasStatus == b.hasStatus &&
		a.hasResume == b.hasResume &&
		(!a.hasResume || a.resume.equal(b.resume))
}

func openConfiguredTerminal(opts options) (Terminal, error) {
	if opts.Terminal != nil {
		return opts.Terminal, nil
	}
	if !opts.CustomIO {
		return openDefaultTTY()
	}
	return openIO(opts.Input, opts.Output)
}

func newRoot(opts options) (*Root, error) {
	const maxTargetFPS = int(time.Second / time.Microsecond)
	if opts.TargetFPS <= 0 {
		opts.TargetFPS = 60
	} else if opts.TargetFPS > maxTargetFPS {
		opts.TargetFPS = maxTargetFPS
	}
	if opts.TimeSlice <= 0 {
		opts.TimeSlice = 4 * time.Millisecond
	}
	if opts.ProbeTimeout == 0 {
		opts.ProbeTimeout = defaultProbeTimeout
	}

	t, err := openConfiguredTerminal(opts)
	if err != nil {
		return nil, err
	}
	if sc, ok := t.(signalController); ok && opts.Without.has(FeatureSignals) {
		sc.setWithoutSignals(true)
	}

	w, h, err := t.Size()
	if err != nil || w <= 0 || h <= 0 {
		w, h = 80, 24
	}
	termSize := Rect{W: w, H: h}
	if opts.WindowWidth > 0 {
		w = opts.WindowWidth
	}
	if opts.WindowHeight > 0 {
		h = opts.WindowHeight
	}

	var initialCaps Capabilities
	negotiator, negotiates := t.(CapabilityNegotiator)
	switch {
	case opts.HasCaps:
		initialCaps = opts.Caps
		opts.ProbeTimeout = -1
	case opts.HasEnv:
		initialCaps = detectCapabilitiesFromEnv(envLookup(opts.Env))
		if negotiates {
			// What an environment cannot tell.
			own := negotiator.Capabilities()
			initialCaps.NoInput = own.NoInput
			initialCaps.TerminalName = own.TerminalName
			initialCaps.CellWidthPx, initialCaps.CellHeightPx = own.CellWidthPx, own.CellHeightPx
		}
	case negotiates:
		initialCaps = negotiator.Capabilities()
	default:
		initialCaps = DetectCapabilities([]string{})
		initialCaps.ColorProfile = t.ColorProfile()
	}
	opts.overrideColorProfile(&initialCaps)
	if negotiates && (opts.HasCaps || opts.HasEnv || opts.HasColorProfile) {
		negotiator.ApplyCapabilities(initialCaps)
		initialCaps = negotiator.Capabilities()
	}

	e := &Root{
		opts:          opts,
		term:          t,
		interrupts:    make(chan os.Signal, 1),
		width:         w,
		height:        h,
		termSize:      termSize,
		viewport:      Rect{W: w, H: h},
		theme:         opts.pick(ModeAuto, initialCaps),
		caps:          initialCaps,
		osc7577Token:  envLookupOrOS(opts)(osc7577TokenEnv),
		windowFocused: true,
		winState:      appliedWindowState{modes: opts.modes()},
		events:        newEventQueue(),
		requests:      make(chan loopRequest, 4),
		wakeCh:        make(chan struct{}, 1),
		quitCh:        make(chan struct{}),
		inputStopCh:   make(chan struct{}),
		inputDone:     make(chan struct{}),
		baseDone:      make(chan struct{}),
		runDone:       make(chan struct{}),
	}
	e.job, _ = t.(jobController)
	if _, ok := t.(ModeSetter); !ok {
		own := newModeTracker(TerminalModes{})
		e.ownModes = &own
	}
	e.applyModes(e.winState.modes)
	e.termRestored.Store(true)
	e.updateTheme = e.updateOverride
	if opts.Clock != nil {
		e.clock = opts.Clock
	} else {
		e.clock = &engineRealClock{engine: e}
	}
	e.lastInputAt = e.clock.Now()

	e.renderer = newDiffRenderer(w, h, initialCaps.ColorProfile)
	e.renderer.Inline = opts.Inline
	e.renderer.NoScrollRegions = opts.Without.has(FeatureScrollRegions)
	e.renderer.SyncOutput = initialCaps.SyncOutput && !opts.Without.has(FeatureSyncOutput)
	e.renderer.SyncHold = initialCaps.SyncHold
	e.renderer.Now = e.clock.Now

	e.focus = newFocusManager(func(prev, next string) {
		e.focusChanged(prev, next)
		e.scheduleRootRefresh()
	})

	e.host = newHostTree()
	e.host.Root.style.Width = Cells(w)
	e.host.Root.style.Height = Cells(h)

	e.reconciler = newReconciler(e.host, e)
	e.reconciler.SetOnSchedule(func(_ laneMask) {
		e.wake()
	})
	e.reconciler.SetShouldYield(func() bool {
		return e.events.pending() > 0
	})
	return e, nil
}

var rootShell = Component(rootShellComponent)

func (e *Root) buildRootElement() Node {
	return rootShell(e)
}

func rootShellComponent(_ *Ctx, e *Root) Node {
	e.mu.Lock()
	th, el := e.theme, e.rootEl
	e.mu.Unlock()
	return defaultColorsContext.Provider(e.drawCaps().defaultColors(),
		themeControlsContext.Provider(themeControls{theme: th, update: e.updateTheme}, ThemeContext.Provider(th, el)))
}

func (e *Root) waitRunDone() {
	select {
	case <-e.runDone:
		return
	default:
	}
	timer := time.NewTimer(defaultEmergencyGrace + defaultUnmountGrace)
	defer timer.Stop()
	select {
	case <-e.runDone:
	case <-timer.C:
	}
}

// resolveThemeLocked makes the theme what the base themes, the override and the terminal give, and
// reports whether that changed it.
func (e *Root) resolveThemeLocked() bool {
	th := e.override.resolve(e.opts.pick(e.override.Mode, e.caps))
	if th == e.theme {
		return false
	}
	e.theme, e.forceFull = th, true
	return true
}

func (e *Root) updateOverride(edit func(*Override)) {
	if editOverride(&e.mu, &e.override, edit, func() { e.resolveThemeLocked() }) {
		e.scheduleRootRefresh()
	}
}

func (e *Root) hasOtherFocusable(id string) bool {
	scope, _, trapped := focusScope(e.host.Root, e.host.Portals)
	candidates := tabStops(scope)
	if len(candidates) == 0 && !trapped {
		e.focus.mu.Lock()
		n := len(e.focus.order)
		hasSelf := slices.Contains(e.focus.order, id)
		e.focus.mu.Unlock()
		return n > 1 || (n == 1 && !hasSelf)
	}
	return slices.ContainsFunc(candidates, func(cand string) bool { return cand != id })
}

// suspendImmediate gives the terminal to the shell and stops the process. asked says that the terminal
// asked for it rather than the application.
func (e *Root) suspendImmediate(asked bool) error {
	if e.job == nil || e.opts.Without.has(FeatureSignals) {
		return errors.ErrUnsupported
	}
	if e.isStopping() || e.terminalReleased.Load() || !e.rawEntered.Load() || (asked && !e.job.suspendAsked()) {
		// Clearing the screen state for a suspension that will not happen would leave it cleared.
		return nil
	}
	e.loopBusySince.Store(0)
	defer e.resetTickAfterExec.Store(true)
	e.waitFlusherIdle()
	e.clearScreen()
	e.job.suspendProcess(asked)
	return nil
}

// clearScreen takes everything but the text the root drew off the terminal: its images, cursor look
// and window overrides. It reports whether the terminal can be written to.
func (e *Root) clearScreen() bool {
	if !e.lockTermWrite() {
		return false
	}
	defer e.termWriteMu.Unlock()
	_ = e.renderer.clearGraphics(e.term)
	if osc := e.takeWindowOverrides(); len(osc) > 0 {
		_, _ = e.term.Write(osc)
	}
	return true
}

func (e *Root) isStopping() bool {
	if e.shuttingDown.Load() {
		return true
	}
	select {
	case <-e.quitCh:
		return true
	default:
		return false
	}
}

// enterRaw puts the terminal in raw mode and in its modes. The caller holds termWriteMu.
func (e *Root) enterRaw() error {
	if err := e.term.EnterRaw(); err != nil {
		return err
	}
	e.termRestored.Store(false)
	e.rawEntered.Store(true)
	if e.ownModes != nil {
		e.ownModes.Raw = true
		e.writeOwnModes()
	}
	return nil
}

// writeOwnModes brings a terminal that is no [ModeSetter] to its modes. The caller holds termWriteMu.
func (e *Root) writeOwnModes() {
	if seq := e.ownModes.sync(e.Capabilities()); seq != "" {
		_, _ = io.WriteString(e.term, seq)
	}
}

// resetOwnModes takes such a terminal out of its modes. It comes before [Terminal.Restore].
func (e *Root) resetOwnModes() {
	if e.ownModes != nil {
		writeBounded(&e.termWriteMu, e.term, func() string {
			e.ownModes.Raw = false
			return e.ownModes.sync(e.Capabilities())
		})
	}
}

// ttyFiles returns the files through which another program uses the terminal.
func (e *Root) ttyFiles() (in, out, errOut *os.File) {
	in, out, errOut = os.Stdin, os.Stdout, os.Stderr
	if tr, ok := e.term.(TerminalReleaser); ok {
		ttyIn, ttyOut := tr.TTYFiles()
		if ttyIn != nil {
			in = ttyIn
		}
		if ttyOut != nil {
			out, errOut = ttyOut, ttyOut
		}
	}
	return in, out, errOut
}

// discardInterrupts catches the signals of Ctrl+C and Ctrl+\, which reach this process along with the
// program it lends the terminal to.
func (e *Root) discardInterrupts() {
	in, out, _ := e.ttyFiles()
	if e.opts.Without.has(FeatureSignals) || (!isTTY(in) && !isTTY(out)) {
		return
	}
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGQUIT} {
		if !signal.Ignored(sig) {
			signal.Notify(e.interrupts, sig)
		}
	}
}

func (e *Root) releaseTerminalImmediate() error {
	if e.shuttingDown.Load() || e.terminalReleased.Load() {
		return nil
	}
	e.terminalReleased.Store(true)

	e.waitFlusherIdle()
	releaser, releases := e.term.(TerminalReleaser)
	if releases {
		releaser.PauseInput()
	}
	e.discardInterrupts()
	var err error
	wasRaw := e.rawEntered.Load()
	cleared := e.clearScreen()
	switch {
	case !wasRaw:
	case !cleared:
		err = errOutputUnavailable
	default:
		e.resetOwnModes()
		err = e.term.Restore()
		if err == nil {
			e.termRestored.Store(true)
			e.rawEntered.Store(false)
		}
	}
	if err != nil {
		e.terminalReleased.Store(false)
		signal.Stop(e.interrupts)
		if releases {
			releaser.ResumeInput()
		}
		return err
	}
	e.releasedFromRaw = wasRaw
	return nil
}

// restoreTerminalImmediate takes the terminal back. It does so even for a root that is told to quit,
// which has yet to draw what is pending.
func (e *Root) restoreTerminalImmediate() error {
	if e.shuttingDown.Load() || !e.terminalReleased.Load() {
		return nil
	}
	defer e.resetTickAfterExec.Store(true)
	if e.releasedFromRaw {
		if !e.lockTermWrite() {
			return errOutputUnavailable
		}
		err := e.enterRaw()
		e.termWriteMu.Unlock()
		if err != nil {
			return err
		}
	}
	signal.Stop(e.interrupts)
	e.terminalReleased.Store(false)
	e.releasedFromRaw = false

	if tr, ok := e.term.(TerminalReleaser); ok {
		tr.ResumeInput()
	}

	w, h, err := e.term.Size()
	if err != nil {
		w, h = 0, 0
	}
	w, h = e.viewportFor(w, h)
	e.mu.Lock()
	e.forceFull = true
	e.needFrame = true
	e.mu.Unlock()

	e.syncWindows()
	if resized := (ResizeEvent{Width: w, Height: h, Resumed: true}); e.loopActive.Load() && !e.isStopping() {
		e.events.push(resized)
	} else {
		e.handleEvent(resized)
	}
	return nil
}

// viewportFor returns the viewport for a terminal that reports w by h cells, which are 0 if it cannot
// tell. A size that [WithWindowSize] or [Root.Dispatch] set holds until the terminal reports a new one.
func (e *Root) viewportFor(w, h int) (int, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if size := (Rect{W: w, H: h}); w > 0 && h > 0 && size != e.termSize {
		e.termSize, e.viewport = size, size
	}
	return e.viewport.W, e.viewport.H
}

func (e *Root) runExecImmediate(cmd *exec.Cmd) error {
	if e.isStopping() {
		return context.Canceled
	}
	e.loopBusySince.Store(0)
	defer e.resetTickAfterExec.Store(true)
	if err := e.releaseTerminalImmediate(); err != nil {
		return err
	}
	in, out, errOut := e.ttyFiles()
	if cmd.Stdin == nil {
		cmd.Stdin = in
	}
	if cmd.Stdout == nil {
		cmd.Stdout = out
	}
	if cmd.Stderr == nil {
		cmd.Stderr = errOut
	}
	if cmd.Env == nil {
		if _, ok := os.LookupEnv(osc7577TokenEnv); ok {
			cmd.Env = stripEnvKey(os.Environ(), osc7577TokenEnv)
		}
	} else {
		cmd.Env = stripEnvKey(cmd.Env, osc7577TokenEnv)
	}
	runErr := cmd.Run()
	restoreErr := e.restoreTerminalImmediate()
	if runErr != nil {
		return runErr
	}
	return restoreErr
}

// stripEnvKey returns env without key, leaving env itself alone.
func stripEnvKey(env []string, key string) []string {
	return slices.DeleteFunc(slices.Clone(env), func(entry string) bool { return strings.HasPrefix(entry, key+"=") })
}

const cursorPosCancelGrace = 200 * time.Millisecond

func queryTerminal[T any](ctx context.Context, e *Root, q *queryQueue[T], seq string, onCancelLocked func()) (T, error) {
	var zero T
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	ch := make(chan T, 1)
	err := e.whileLive(func(caps Capabilities) error {
		if caps.NoInput {
			return errors.New("matrix: terminal input unavailable")
		}
		if !e.loopActive.Load() || !e.rawEntered.Load() {
			return errors.New("matrix: root is not running")
		}
		q.enqueue(ch)
		e.queryPendingCount.Add(1)
		_, err := io.WriteString(e.term, seq)
		if err != nil && q.remove(ch) {
			decPositive(&e.queryPendingCount)
		}
		return err
	})
	if err != nil {
		return zero, err
	}

	select {
	case ev := <-ch:
		return ev, nil
	case <-e.inputDone:
		q.remove(ch)
		select {
		case ev := <-ch:
			return ev, nil
		default:
			return zero, io.EOF
		}
	case <-ctx.Done():
		q.removeWith(ch, onCancelLocked)
		return zero, ctx.Err()
	case <-e.quitCh:
		q.removeWith(ch, onCancelLocked)
		return zero, context.Canceled
	}
}

func (e *Root) noteCursorPosCancelLocked() {
	now := time.Now()
	if e.cursorPosLateCount > 0 && now.After(e.cursorPosGraceUntil) {
		e.cursorPosLateCount = 0
		e.cursorPosGraceUntil = time.Time{}
	}
	e.cursorPosLateCount++
	e.cursorPosGraceUntil = now.Add(cursorPosCancelGrace)
}

func (e *Root) cursorPosPending() int {
	e.cursorPosQ.mu.Lock()
	defer e.cursorPosQ.mu.Unlock()
	active := len(e.cursorPosQ.waiters)
	if e.cursorPosLateCount > 0 {
		if time.Now().After(e.cursorPosGraceUntil) {
			e.cursorPosLateCount = 0
			e.cursorPosGraceUntil = time.Time{}
		} else {
			active += e.cursorPosLateCount
		}
	}
	return active
}

func (e *Root) deliverCursorPosition(ev cursorPositionEvent) bool {
	e.cursorPosQ.mu.Lock()
	ch, ok := e.cursorPosQ.popLocked()
	consumed := ok
	if !ok && e.cursorPosLateCount > 0 {
		if !time.Now().After(e.cursorPosGraceUntil) {
			e.cursorPosLateCount--
			if e.cursorPosLateCount == 0 {
				e.cursorPosGraceUntil = time.Time{}
			}
			consumed = true
		} else {
			e.cursorPosLateCount = 0
			e.cursorPosGraceUntil = time.Time{}
		}
	}
	e.cursorPosQ.mu.Unlock()
	if ch != nil {
		ch <- ev
	}
	if consumed {
		decPositive(&e.queryPendingCount)
	}
	return consumed
}

func (e *Root) deliverCursorColor(ev cursorColorEvent) bool {
	decPositive(&e.queryPendingCount)
	return e.cursorColorQ.deliver(ev)
}

func (e *Root) setWindowFocused(focused bool) {
	e.mu.Lock()
	if e.windowFocused == focused {
		e.mu.Unlock()
		return
	}
	e.windowFocused = focused
	subs := e.winFocusSubs.snapshot(nil)
	e.mu.Unlock()
	if !focused {
		e.letGo() // The releases go to another window.
	}
	for _, fn := range subs {
		fn()
	}
}

// heldInput is something the user holds down: a key, or the left mouse button for the zero value.
type heldInput struct{ key Key }

// hold is one press of an input. The zero value is none.
type hold struct {
	input heldInput
	n     uint64
}

// hold returns the press of an input that is down.
func (e *Root) hold(in heldInput) hold {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.held[in] == 0 {
		if e.held == nil {
			e.held = map[heldInput]uint64{}
		}
		e.holds++
		e.held[in] = e.holds
	}
	return hold{in, e.held[in]}
}

// holding reports whether h has not ended.
func (e *Root) holding(h hold) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return h.n != 0 && e.held[h.input] == h.n
}

// letGo ends the presses of the inputs, or of all. The pointer capture ends with that of the mouse button.
func (e *Root) letGo(inputs ...heldInput) {
	e.mu.Lock()
	before := len(e.held)
	for _, in := range inputs {
		delete(e.held, in)
	}
	if len(inputs) == 0 {
		clear(e.held)
	}
	if len(inputs) == 0 || slices.Contains(inputs, heldInput{}) {
		e.capturedNode = nil
	}
	var subs []func()
	if len(e.held) != before {
		subs = e.heldSubs.snapshot(nil)
	}
	e.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

// Typing reports whether the focused element shows a text caret, so the keys the user presses are text for it.
func (e *Root) Typing() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.typing
}

// syncTyping reads whether the focused element shows a caret from the laid-out tree and tells the subscribers when that changed.
func (e *Root) syncTyping() {
	focused := findFocusedNode(e.host.Root, e.host.Portals, e.focus.Active())
	typing := focused != nil && !activeCaret(focused).Empty()
	e.mu.Lock()
	if e.typing == typing {
		e.mu.Unlock()
		return
	}
	e.typing = typing
	subs := e.typingSubs.snapshot(nil)
	e.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

func (e *Root) recordInputActivity() {
	now := time.Now()
	if e.clock != nil {
		now = e.clock.Now()
	}
	e.mu.Lock()
	if e.lastInputAt.IsZero() || !now.Before(e.lastInputAt) {
		e.lastInputAt = now
	}
	subs := e.activitySubs.snapshot(nil)
	e.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

// publishClipboard records text as what the clipboard holds and tells the subscribers.
func (e *Root) publishClipboard(text string, primary bool) {
	e.mu.Lock()
	if primary {
		e.lastPrimary = text
		e.hasPrimary = true
	} else {
		e.lastClipboard = text
		e.hasClipboard = true
	}
	subs := e.clipboardSubs.snapshot(nil)
	e.mu.Unlock()
	for _, fn := range subs {
		fn(text, primary)
	}
}

// deliverClipboard takes the terminal's answer to a clipboard query.
func (e *Root) deliverClipboard(text string, primary bool) {
	if decPositive(&e.clipboardInFlight) {
		decPositive(&e.queryPendingCount)
	}
	e.publishClipboard(text, primary)
}

func (e *Root) copyClipboard(text string, primary bool) error {
	if e.isStopping() {
		return context.Canceled
	}
	err := e.whileLive(func(caps Capabilities) error {
		if !primary {
			return e.term.CopyClipboard(text)
		}
		if !caps.OSC52 {
			return ErrNoClipboard
		}
		_, err := io.WriteString(e.term, formatOSC52Selection("p", text))
		return err
	})
	e.publishClipboard(text, primary)
	return err
}

func (e *Root) requestClipboardRead(primary bool) {
	if e.isStopping() {
		return
	}
	caps := e.Capabilities()
	canQuery := caps.OSC52 && !caps.NoInput
	read := e.readClipboard
	if canQuery {
		read = e.askClipboardReader
	}
	txt, ok := read(primary)
	switch {
	case ok:
		e.publishClipboard(txt, primary)
	case canQuery:
		_ = e.whileLive(func(Capabilities) error {
			e.clipboardInFlight.Add(1)
			e.queryPendingCount.Add(1)
			_, err := io.WriteString(e.term, formatOSC52Query(primary))
			if err != nil && decPositive(&e.clipboardInFlight) {
				decPositive(&e.queryPendingCount)
			}
			return err
		})
	}
}

// askClipboardReader reads the system clipboard through the terminal's [ClipboardReader], if it is one.
func (e *Root) askClipboardReader(primary bool) (string, bool) {
	r, ok := e.term.(ClipboardReader)
	if !ok || primary {
		return "", false
	}
	txt, err := r.ReadClipboard()
	return txt, err == nil
}

func (e *Root) readClipboard(primary bool) (string, bool) {
	if txt, ok := e.askClipboardReader(primary); ok {
		return txt, true
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if primary {
		return e.lastPrimary, e.hasPrimary
	}
	return e.lastClipboard, e.hasClipboard
}

func (e *Root) registerFrame(fn func(dt time.Duration)) Cleanup {
	if fn == nil {
		return func() {}
	}
	e.mu.Lock()
	wasEmpty := e.frameSubs.len() == 0
	if wasEmpty && e.clock != nil {
		e.lastHeadlessFrame = e.clock.Now()
	}
	id := e.frameSubs.add(fn)
	e.hasFrameSubs.Store(true)
	e.mu.Unlock()
	if wasEmpty {
		e.wake()
	}
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.frameSubs.remove(id)
		if e.frameSubs.len() == 0 {
			e.hasFrameSubs.Store(false)
			e.frameClockActive = false
			e.lastHeadlessFrame = time.Time{}
		}
	}
}

func (e *Root) registerFocus(id string, autoFocus bool) Cleanup {
	if e.static() {
		return func() {}
	}
	e.focus.Register(id, autoFocus)
	return func() { e.focus.Unregister(id) }
}

func (e *Root) spawnWorker(ctx context.Context, fn func(context.Context)) {
	if e.static() {
		return
	}
	e.workerMu.Lock()
	tracked := !e.workersClosed
	if tracked {
		e.workerWG.Add(1)
	}
	e.workerMu.Unlock()
	go func() {
		if tracked {
			defer e.workerWG.Done()
		}
		defer func() {
			_ = recover()
		}()
		parent := ctx
		if parent == nil {
			parent = context.Background()
		}
		merged, cancel := context.WithCancel(parent)
		defer cancel()
		if e.baseStopped() {
			cancel()
		} else if merged.Err() == nil {
			watchDone := make(chan struct{})
			defer func() {
				cancel()
				<-watchDone
			}()
			go func() {
				defer close(watchDone)
				select {
				case <-e.baseDone:
					cancel()
				case <-merged.Done():
				}
			}()
		}
		fn(merged)
	}()
}

func (e *Root) stopBase() {
	e.baseDoneOnce.Do(func() {
		close(e.baseDone)
	})
}

func (e *Root) baseStopped() bool {
	select {
	case <-e.baseDone:
		return true
	default:
		return false
	}
}

func (e *Root) wake() { notify(e.wakeCh) }

func (e *Root) scheduleRootRefresh() {
	e.mu.Lock()
	rendered := e.rootEl != nil
	if !rendered {
		e.needFrame = true
	}
	e.mu.Unlock()
	if !rendered {
		e.wake()
		return
	}
	e.reconciler.Render(e.buildRootElement())
}

func (e *Root) allowQuit() bool {
	e.mu.Lock()
	guards := e.quitGuards.snapshot(nil)
	e.mu.Unlock()
	for i := len(guards) - 1; i >= 0; i-- {
		if !guards[i]() {
			return false
		}
	}
	return true
}

func (e *Root) interrupt() {
	if !e.allowQuit() {
		return
	}
	e.interrupted.Store(true)
	e.forceQuit()
}

func (e *Root) forceQuit() {
	e.quitOnce.Do(func() {
		close(e.quitCh)
	})
}

func (e *Root) stopInput() {
	e.inputStopOnce.Do(func() {
		close(e.inputStopCh)
	})
}

func (e *Root) computeWindowState() appliedWindowState {
	st := appliedWindowState{modes: e.opts.modes()}
	for _, wp := range e.host.Windows {
		if wp.HasTitle || wp.Title != "" {
			st.title = wp.Title
			st.hasTitle = true
		}
		switch wp.Screen {
		case ScreenAlt:
			st.modes.AltScreen = true
		case ScreenInline:
			st.modes.AltScreen = false
		}
		if wp.Mouse != MouseModeInherit {
			st.modes.Mouse = wp.Mouse
		}
		if wp.Paste != PasteModeInherit {
			st.modes.BracketedPaste = wp.Paste == PasteModeBracketed
		}
		if wp.TerminalFG.IsSet() {
			st.termFG = wp.TerminalFG.toCellColor()
		}
		if wp.TerminalBG.IsSet() {
			st.termBG = wp.TerminalBG.toCellColor()
		}
		if wp.Progress != nil {
			st.progress = *wp.Progress
			st.hasProgress = wp.Progress.State != ProgressNone
		}
		if wp.Status != nil {
			st.status = *wp.Status
			st.hasStatus = wp.Status.State != "" && wp.Status.State != StatusClear
		}
		if wp.Resume != nil {
			st.resume = ProgramResume{
				Command: wp.Resume.Command,
				Args:    slices.Clone(wp.Resume.Args),
				Dir:     wp.Resume.Dir,
				Label:   wp.Resume.Label,
			}
			st.hasResume = st.resume.active()
		}
		if wp.Keyboard.Set {
			st.modes.KittyKeyboard = kittyFlagsForEnhancements(wp.Keyboard)
		}
	}
	return st
}

// reportsRelease reports whether the terminal says when key is let go. For Enter it does only while it
// reports all keys as escape codes.
func (e *Root) reportsRelease(key Key) bool {
	caps := e.Capabilities()
	e.mu.Lock()
	flags := e.winState.modes.KittyKeyboard
	e.mu.Unlock()
	return caps.KittyKeyboard && flags&2 != 0 && (key != KeyEnter || flags&8 != 0)
}

func (e *Root) syncWindows() (screenSwitched bool) {
	next := e.computeWindowState()

	e.mu.Lock()
	// Checked under the lock, which takeWindowOverrides needs after the output is held.
	if e.parked() {
		e.mu.Unlock()
		return false
	}
	prev := e.winState
	if next.equal(prev) {
		e.mu.Unlock()
		return false
	}
	e.winState = next
	w, h := e.width, e.height
	e.mu.Unlock()

	if next.termFG != prev.termFG || next.termBG != prev.termBG {
		e.scheduleRootRefresh()
	}
	screenSwitched = next.modes.AltScreen != prev.modes.AltScreen
	if screenSwitched {
		e.waitFlusherIdle()
	}
	if next.modes != prev.modes && e.lockTermWrite() {
		if screenSwitched {
			_ = e.renderer.clearGraphics(e.term)
		}
		e.applyModes(next.modes)
		e.termWriteMu.Unlock()
	}
	if screenSwitched {
		e.renderer.Inline = !next.modes.AltScreen
		e.renderer.resetInline()
		if e.renderer.Inline {
			e.renderer.resize(w, max(1, min(e.renderer.Back.Height, h)))
		} else {
			e.renderer.resize(w, h)
		}
		e.host.Root.markDirty()
		e.mu.Lock()
		e.forceFull = true
		e.mu.Unlock()
	}

	if e.Capabilities().ColorProfile == ProfilePlain {
		return screenSwitched
	}

	retitled := next.hasTitle != prev.hasTitle || next.title != prev.title
	osc := windowOSC(prev, next, e.osc7577Token)
	if (retitled || len(osc) > 0) && e.lockTermWrite() {
		if retitled {
			_ = e.term.SetTitle(next.title)
		}
		if len(osc) > 0 {
			_, _ = e.term.Write(osc)
		}
		e.termWriteMu.Unlock()
	}
	return screenSwitched
}

// applyModes has the terminal be in modes, now if it is raw and else once it is. The caller holds
// termWriteMu.
func (e *Root) applyModes(modes TerminalModes) {
	if modes.Mouse == MouseModeInherit {
		modes.Mouse = MouseModeNone
		if modes.AltScreen {
			modes.Mouse = MouseModeAll
		}
	}
	if ms, ok := e.term.(ModeSetter); ok {
		ms.SetModes(modes)
		return
	}
	e.ownModes.TerminalModes = modes
	e.writeOwnModes()
}

// windowOSC encodes what turns the colors, progress, status and resume command a terminal shows for
// prev into those of next.
func windowOSC(prev, next appliedWindowState, token string) []byte {
	var out []byte
	color := func(code int, prev, next Color, reset string) {
		switch {
		case next == prev:
		case next.IsSet() && !next.IsDefault():
			out = append(out, formatOSCColor(code, next)...)
		case prev.IsSet() && !prev.IsDefault():
			out = append(out, reset...)
		}
	}
	color(10, prev.termFG, next.termFG, seqResetTerminalFG)
	color(11, prev.termBG, next.termBG, seqResetTerminalBG)
	switch {
	case next.hasProgress && (!prev.hasProgress || next.progress != prev.progress):
		out = append(out, formatProgressBar(&next.progress)...)
	case prev.hasProgress && !next.hasProgress:
		out = append(out, seqResetProgressBar...)
	}
	switch {
	case next.hasStatus && (!prev.hasStatus || next.status != prev.status):
		out = append(out, formatProgramStatus(&next.status)...)
	case prev.hasStatus && !next.hasStatus:
		out = append(out, seqResetProgramStatus...)
	}
	switch {
	case next.hasResume && (!prev.hasResume || !next.resume.equal(prev.resume)):
		out = append(out, formatProgramResume(token, next.resume)...)
	case prev.hasResume && !next.hasResume:
		out = append(out, seqClearProgramResume(token)...)
	}
	return out
}

// takeWindowOverrides returns what gives the terminal back its own colors, progress, status, resume
// command and pointer shape. The next syncWindows applies the mounted [Window] state, title included,
// again.
func (e *Root) takeWindowOverrides() []byte {
	caps := e.Capabilities()
	e.mu.Lock()
	prev, shape := e.winState, e.mouseShape
	e.winState = appliedWindowState{modes: prev.modes}
	e.mouseShape = MouseShapeAuto
	e.mu.Unlock()
	if caps.ColorProfile == ProfilePlain {
		return nil
	}
	osc := windowOSC(prev, appliedWindowState{}, e.osc7577Token)
	if shape != MouseShapeAuto {
		osc = append(osc, formatMouseShape(MouseShapeAuto, caps.mouseShapeX11Names())...)
	}
	return osc
}
