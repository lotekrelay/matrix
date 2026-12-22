package matrix

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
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

// WithTheme sets the active Neo [Theme].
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

// WithTitle sets the terminal window title on startup.
func WithTitle(title string) Option { return func(o *options) { o.Title = title } }

// WithAltScreen renders on the full-screen alternate terminal buffer (the default).
func WithAltScreen() Option { return func(o *options) { o.Inline = false } }

// WithInline renders an auto-sizing interactive UI block inline below the shell prompt.
func WithInline() Option { return func(o *options) { o.Inline = true } }

// WithMouse configures baseline terminal pointer tracking ([MouseModeNone], [MouseModeCell], or [MouseModeAll])
// in either alt-screen or inline mode.
func WithMouse(mode MouseMode) Option { return func(o *options) { o.Mouse = mode } }

// WithFPS sets the target frame rate cap (default 60).
func WithFPS(fps int) Option { return func(o *options) { o.TargetFPS = fps } }

// WithTimeSlice sets how long a concurrent transition render may run before yielding to input.
func WithTimeSlice(d time.Duration) Option { return func(o *options) { o.TimeSlice = d } }

// WithTerminal runs on a custom [Terminal] backend (for SSH, WebSockets, or headless tests).
func WithTerminal(t Terminal) Option { return func(o *options) { o.Terminal = t } }

// WithIO binds custom input and output streams. Passing a nil in disables input reading and suppresses
// all terminal capability queries.
func WithIO(in io.Reader, out io.Writer) Option {
	return func(o *options) {
		o.CustomIO = true
		o.Input = in
		o.Output = out
	}
}

// WithOutput directs rendered terminal output to out while reading input from the default TTY.
func WithOutput(out io.Writer) Option {
	return func(o *options) {
		o.Output = out
	}
}

// WithEnv supplies explicit KEY=VALUE environment variables for capability detection (such as
// per-session SSH environments) instead of reading process-global [os.Getenv].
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

// WithStrictMode double-invokes render functions and effects to expose impure components.
func WithStrictMode() Option { return func(o *options) { o.StrictMode = true } }

// WithProbeTimeout bounds the startup terminal capability probe duration.
func WithProbeTimeout(d time.Duration) Option { return func(o *options) { o.ProbeTimeout = d } }

// WithoutProbe skips the startup terminal capability probe.
func WithoutProbe() Option { return func(o *options) { o.DisableProbe = true } }

// WithoutSignals disables OS signal interception (SIGINT, SIGTERM, SIGHUP, SIGTSTP, SIGCONT, SIGWINCH)
// so host applications retain full ownership of process signal handlers.
func WithoutSignals() Option { return func(o *options) { o.WithoutSignals = true } }

// WithoutSyncOutput disables DEC mode 2026 synchronized output framing.
func WithoutSyncOutput() Option { return func(o *options) { o.SyncOutput = false } }

// WithoutScrollRegions makes the renderer rewrite scrolled rows instead of using VT102 DECSTBM margins.
func WithoutScrollRegions() Option { return func(o *options) { o.DisableScrollRegions = true } }

// WithoutBracketedPaste disables DEC mode 2004 bracketed paste tracking by default.
func WithoutBracketedPaste() Option { return func(o *options) { o.DisableBracketPaste = true } }

// WithoutFocusReporting disables DEC mode 1004 terminal window focus reporting.
func WithoutFocusReporting() Option { return func(o *options) { o.DisableFocusReport = true } }

// WithRenderMode selects how Matrix renders surfaces and controls:
//   - [RenderAuto] (default): pixels where the terminal can place them under its own text,
//     and text rendering otherwise. Text is always the terminal's own.
//   - [RenderPixels]: pixels wherever the terminal can show them, drawing the whole screen as
//     one image where that is the only way, and falling back to text when unavailable.
//   - [RenderText]: forces the text renderer across every terminal.
func WithRenderMode(mode SurfaceRenderMode) Option {
	return func(o *options) {
		o.RenderMode = mode
		o.HasRenderMode = true
	}
}

// WithColorProfile overrides the detected terminal [ColorProfile] for rendering and survives
// startup capability probing.
func WithColorProfile(p ColorProfile) Option {
	return func(o *options) {
		o.ColorProfile = p
		o.HasColorProfile = true
	}
}

// WithCapabilities supplies explicit terminal [Capabilities] for live or static rendering,
// disabling the startup capability probe so caller-provided capabilities are preserved.
func WithCapabilities(caps Capabilities) Option {
	return func(o *options) {
		o.Caps = caps
		o.HasCaps = true
	}
}

// WithWindowSize sets the initial viewport width and/or height in terminal cells (values <= 0 are ignored).
// For [RenderString] and [Fprint], an omitted or non-positive height auto-sizes to content height (up to 4096 rows).
// For live [Root] sessions, a subsequent terminal resize updates the viewport.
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
	clock        Clock
	renderer     *diffRenderer
	compositor   *pixelCompositor
	wasFullPixel bool
	pixelSeq     uint32
	pixelOut     []byte
	host         *hostTree
	reconciler   *reconciler
	focus        *focusManager
	overlay      overlayState
	app          AppHandle
	themeFuncs   ThemeControls

	rootEl Node

	mu                sync.Mutex
	width, height     int
	theme             Theme
	themeBase         Theme
	themeOverrides    themeModeOverrides
	useAutoPair       bool
	manualTheme       bool
	hasUserLight      bool
	userLight         LightSource
	hasUserRenderMode bool
	userRenderMode    SurfaceRenderMode
	hasUserDensity    bool
	userDensity       Density
	caps              Capabilities
	probeState        *probeState
	winState          appliedWindowState
	windowFocused     bool
	lastInputAt       time.Time
	hoveredNode       *HostNode
	hoverPath         []*HostNode
	mouseShape        MouseShape
	capturedNode      *HostNode
	hoverScratch      []*HostNode
	flushing          bool
	forceFull         bool
	needFrame         bool
	committed         bool
	gfxErrIDs         []uint32
	gfxHealDue        bool
	gfxHealArmed      bool
	gfxHealed         bool
	gfxHealAt         time.Time
	lastClipboard     string
	hasClipboard      bool
	lastPrimary       string
	hasPrimary        bool
	abovePending      []string
	releaseMu         sync.Mutex
	terminalReleased  atomic.Bool
	releasedFromRaw   bool
	osc7577Token      string

	cursorPosQ          queryQueue[cursorPositionEvent]
	cursorPosLateCount  int
	cursorPosGraceUntil time.Time
	cursorColorQ        queryQueue[cursorColorEvent]
	clipboardInFlight   atomic.Int32
	queryPendingCount   atomic.Int32

	keySubs           subList[func(*KeyEvent)]
	keyUpSubs         subList[func(*KeyEvent)]
	pasteSubs         subList[func(*PasteEvent)]
	activitySubs      subList[func()]
	sizeSubs          subList[func(Rect)]
	winFocusSubs      subList[func(bool)]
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
	lastFilteredCtrlC time.Time

	events        *eventQueue
	execCh        chan execRequest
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

	loopActive         atomic.Bool
	loopGID            atomic.Uint64
	pointerPressGID    atomic.Uint64
	lastLoopBeat       atomic.Int64
	loopBusySince      atomic.Int64
	resetTickAfterExec atomic.Bool
	runDone            chan struct{}
	runDoneOnce        sync.Once
	abandoned          atomic.Bool
	shuttingDown       atomic.Bool
	tornDown           bool
	teardownByRun      bool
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
// Ctrl+C ([ErrInterrupted]), or ctx cancellation.
func (e *Root) Run(ctx context.Context) error {
	if ctx == nil {
		return e.run()
	}
	if err := ctx.Err(); err != nil {
		e.abortStart(true)
		return err
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			e.forceQuit()
		case <-done:
		}
	}()
	err := e.run()
	if err == nil && ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// Quit requests a graceful application exit, consulting any mounted [UseBeforeQuit] guards first.
func (e *Root) Quit() {
	e.quit()
}

// Unmount unconditionally stops the root, runs effect cleanups, detaches refs, and restores the terminal.
func (e *Root) Unmount() {
	e.forceQuit()
	e.mu.Lock()
	if !e.loopActive.Load() {
		e.shuttingDown.Store(true)
		already := e.tornDown
		e.tornDown = true
		waitForRun := already && e.teardownByRun
		gid := e.loopGID.Load()
		e.mu.Unlock()
		if !already {
			if e.rawEntered.Load() {
				e.restoreTerm()
			}
			e.stopWorkersAndUnmount(false)
			return
		}
		if waitForRun && currentGoroutineID() != gid {
			e.waitRunDone()
		}
		return
	}
	// The loop goroutine runs the cleanups and restores the terminal; wait for it
	// unless it is the one asking, which tears down as soon as it returns.
	gid := e.loopGID.Load()
	e.mu.Unlock()
	if currentGoroutineID() != gid {
		e.waitRunDone()
	}
}

// FlushSync runs fn (when non-nil) on the urgent priority lane. In headless mode (when [Root.Run]
// is not active), it drives reconciliation, layout, paint, and passive effects synchronously.
func (e *Root) FlushSync(fn func()) {
	if fn != nil {
		e.reconciler.RunWithUrgentLane(fn)
	}
	if e.loopActive.Load() {
		e.wake()
		return
	}
	e.flushSync()
}

// StartTransition schedules every state update inside fn on an interruptible transition lane.
func (e *Root) StartTransition(fn func()) {
	if fn != nil {
		e.reconciler.StartTransition(fn)
	}
}

// Dispatch delivers an input [Event] ([KeyEvent], [MouseEvent], [PasteEvent], or [ResizeEvent])
// to the root.
func (e *Root) Dispatch(ev Event) {
	if ev == nil {
		return
	}
	if e.loopActive.Load() {
		e.events.push(ev)
		return
	}
	e.injectEvent(ev)
	e.flushSync()
}

// Screen returns the front [Buffer] containing the cells most recently flushed by the renderer.
func (e *Root) Screen() *Buffer {
	return e.renderer.Front
}

// SetTheme dynamically switches the application Neo [Theme] at runtime and locks out automatic
// OSC 11 / DEC mode 2031 theme overrides.
func (e *Root) SetTheme(th Theme) {
	if !th.initialized {
		return
	}
	e.mu.Lock()
	if e.theme == th && e.manualTheme && !e.useAutoPair && e.themeBase == th &&
		e.themeOverrides == (themeModeOverrides{}) &&
		!e.hasUserLight && !e.hasUserRenderMode && !e.hasUserDensity {
		e.mu.Unlock()
		return
	}
	e.theme = th
	e.themeBase = th
	e.themeOverrides = themeModeOverrides{}
	e.hasUserLight = false
	e.hasUserRenderMode = false
	e.hasUserDensity = false
	e.useAutoPair = false
	e.manualTheme = true
	e.forceFull = true
	e.mu.Unlock()
	e.scheduleRootRefresh()
}

// Theme returns the currently active Neo [Theme].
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
	if e.isStopping() || e.terminalReleased.Load() {
		return
	}
	if e.Capabilities().ColorProfile == ProfilePlain {
		return
	}
	if !e.lockTermWrite() {
		return
	}
	defer e.termWriteMu.Unlock()
	if e.isStopping() || e.terminalReleased.Load() || e.Capabilities().ColorProfile == ProfilePlain {
		return
	}
	_, _ = io.WriteString(e.term, "\x07")
}

// Notify emits a terminal desktop notification using the best protocol supported by the active
// terminal capabilities (OSC 99 for Kitty, OSC 777 for rxvt/WezTerm/Ghostty/foot/VTE, or OSC 9
// fallback). It is a no-op under [ProfilePlain], when both Title and Body are empty, or when
// [Notification.OnlyWhenUnfocused] is set while the terminal window has focus.
func (e *Root) Notify(n Notification) {
	if e.isStopping() || e.terminalReleased.Load() {
		return
	}
	if n.OnlyWhenUnfocused && e.WindowFocused() {
		return
	}
	seq := encodeNotification(n, e.Capabilities())
	if seq == "" {
		return
	}
	if !e.lockTermWrite() {
		return
	}
	defer e.termWriteMu.Unlock()
	if e.isStopping() || e.terminalReleased.Load() {
		return
	}
	if n.OnlyWhenUnfocused && e.WindowFocused() {
		return
	}
	seq = encodeNotification(n, e.Capabilities())
	if seq == "" {
		return
	}
	_, _ = io.WriteString(e.term, seq)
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
// without a focus indicator until the keyboard is used.
func (e *Root) SetFocus(id string) {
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

// MoveFocus moves keyboard focus geometrically in dir using computed host layout rectangles.
func (e *Root) MoveFocus(dir FocusDirection) bool {
	return e.focus.MoveSpatial(e.host.Root, e.host.Portals, dir)
}

// Clock returns the active [Clock] used by timers and time-based hooks.
func (e *Root) Clock() Clock {
	return e.clock
}

// Capabilities returns the negotiated or simulated terminal [Capabilities].
func (e *Root) Capabilities() Capabilities {
	var caps Capabilities
	_, hasApplier := e.term.(CapabilityApplier)
	if cp, ok := e.term.(CapabilityProvider); ok && hasApplier {
		caps = cp.Capabilities()
	} else {
		// A read-only provider still describes the initial terminal after a
		// probe; its stale snapshot must not supersede negotiated capabilities.
		e.mu.Lock()
		caps = e.caps
		e.mu.Unlock()
	}
	if e.opts.HasColorProfile {
		caps.ColorProfile = e.opts.ColorProfile
	}
	sanitizePlainCapabilities(&caps)
	return caps
}

// PrintAbove renders each non-nil node once at the root's live width, theme, and capabilities
// and inserts the resulting styled output above the live inline UI block.
// On the alternate screen, PrintAbove is a safe no-op.
func (e *Root) PrintAbove(nodes ...Node) {
	if len(nodes) == 0 {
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
		Caps:        e.Capabilities(),
		HasCaps:     true,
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
// automatically restores raw rendering and invokes [UseResume] callbacks on fg (SIGCONT).
func (e *Root) Suspend() error {
	if _, ok := e.term.(suspendController); !ok {
		return nil
	}
	if e.loopActive.Load() && currentGoroutineID() != e.loopGID.Load() {
		return e.marshalCtrl(execRequest{kind: ctrlSuspend})
	}
	return e.suspendImmediate()
}

// ReleaseTerminal temporarily parks Matrix's input reader and flusher, clears graphics/window
// overrides, and restores normal cooked terminal modes so external interactive commands can run.
func (e *Root) ReleaseTerminal() error {
	if e.loopActive.Load() && currentGoroutineID() != e.loopGID.Load() {
		return e.marshalCtrl(execRequest{kind: ctrlRelease})
	}
	return e.releaseTerminalImmediate()
}

// RestoreTerminal re-enters raw terminal mode after [Root.ReleaseTerminal], refreshes viewport
// dimensions, reapplies declarative [Window] state, forces a clean full redraw, and notifies [UseResume].
func (e *Root) RestoreTerminal() error {
	if e.loopActive.Load() && currentGoroutineID() != e.loopGID.Load() {
		return e.marshalCtrl(execRequest{kind: ctrlRestore})
	}
	return e.restoreTerminalImmediate()
}

// Exec suspends the TUI via [Root.ReleaseTerminal], attaches the active TTY to cmd's nil standard
// streams, scrubs OSC7577_TOKEN from the child environment, executes cmd.Run(), and restores the
// TUI via [Root.RestoreTerminal].
func (e *Root) Exec(cmd *exec.Cmd) error {
	if cmd == nil {
		return nil
	}
	if e.isStopping() {
		return context.Canceled
	}
	if e.loopActive.Load() && currentGoroutineID() != e.loopGID.Load() {
		return e.marshalCtrl(execRequest{kind: ctrlExec, cmd: cmd})
	}
	return e.runExecImmediate(cmd)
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

var (
	_ runtimeServices        = (*Root)(nil)
	_ inputLifecycleServices = (*Root)(nil)
	_ attentionServices      = (*Root)(nil)
	_ screenProvider         = (*Root)(nil)
)

const (
	defaultWorkerGrace        = 250 * time.Millisecond
	defaultFlushGrace         = 500 * time.Millisecond
	defaultUnmountGrace       = time.Second
	defaultEmergencyGrace     = 2 * time.Second
	defaultInputStallPatience = 2 * time.Second
)

type options struct {
	Terminal             Terminal
	CustomIO             bool
	Input                io.Reader
	Output               io.Writer
	Env                  []string
	HasEnv               bool
	Clock                Clock
	TargetFPS            int
	TimeSlice            time.Duration
	Theme                Theme
	HasTheme             bool
	AutoTheme            bool
	DarkTheme            Theme
	LightTheme           Theme
	Title                string
	Inline               bool
	Mouse                MouseMode
	SyncOutput           bool
	DisableProbe         bool
	ProbeTimeout         time.Duration
	WithoutSignals       bool
	DisableBracketPaste  bool
	DisableFocusReport   bool
	DisableScrollRegions bool
	SpatialNavigation    bool
	StrictMode           bool
	RenderMode           SurfaceRenderMode
	HasRenderMode        bool
	ColorProfile         ColorProfile
	HasColorProfile      bool
	Caps                 Capabilities
	HasCaps              bool
	WindowWidth          int
	WindowHeight         int
	EventFilter          func(Event) Event
	WithoutCatchPanics   bool
}

func defaultOptions() options {
	dark := DefaultDarkTheme()
	light := DefaultLightTheme()
	return options{
		TargetFPS:    60,
		TimeSlice:    4 * time.Millisecond,
		Theme:        dark,
		DarkTheme:    dark,
		LightTheme:   light,
		Mouse:        MouseModeInherit,
		SyncOutput:   true,
		ProbeTimeout: defaultProbeTimeout,
	}
}

func buildOptions(opts []Option) options {
	o := defaultOptions()
	for _, fn := range opts {
		if fn != nil {
			fn(&o)
		}
	}
	return o
}

type focusMove struct{ prev, next string }

type ctrlKind uint8

const (
	ctrlExec ctrlKind = iota
	ctrlRelease
	ctrlRestore
	ctrlSuspend
)

func ctrlAbortErr(kind ctrlKind) error {
	if kind == ctrlExec {
		return context.Canceled
	}
	return nil
}

type execRequest struct {
	kind ctrlKind
	cmd  *exec.Cmd
	done chan error
}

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
	title        string
	hasTitle     bool
	inline       bool
	mouse        MouseMode
	bracketPaste bool
	kittyFlags   int
	termFG       Color
	termBG       Color
	progress     ProgressBar
	hasProgress  bool
	status       ProgramStatus
	hasStatus    bool
	resume       ProgramResume
	hasResume    bool
}

func (a appliedWindowState) equal(b appliedWindowState) bool {
	return a.title == b.title &&
		a.hasTitle == b.hasTitle &&
		a.inline == b.inline &&
		a.mouse == b.mouse &&
		a.bracketPaste == b.bracketPaste &&
		a.kittyFlags == b.kittyFlags &&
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
	applyEnv := func(t Terminal) Terminal {
		if opts.HasEnv {
			if ca, ok := t.(CapabilityApplier); ok {
				ca.ApplyCapabilities(DetectCapabilitiesEnv(opts.Env))
			}
		}
		return t
	}
	ioCaps := func() Capabilities {
		if opts.HasEnv {
			return DetectCapabilitiesEnv(opts.Env)
		}
		return DetectCapabilities()
	}
	if opts.CustomIO {
		inF, inOK := opts.Input.(*os.File)
		outF, outOK := opts.Output.(*os.File)
		if inOK && outOK && isFileTTY(inF) {
			t, err := OpenTTY(inF, outF)
			if err != nil {
				return nil, err
			}
			return applyEnv(t), nil
		}
		return newIOTerminal(opts.Input, opts.Output, ioCaps()), nil
	}
	if opts.Output != nil {
		if outF, ok := opts.Output.(*os.File); ok {
			if !isFileTTY(os.Stdin) {
				if inF, ownsIn := openTTYInput(); ownsIn {
					if t, err := openOwnedTTY(inF, outF, true, false); err == nil {
						return applyEnv(t), nil
					}
				}
			} else if isFileTTY(outF) {
				t, err := OpenTTY(os.Stdin, outF)
				if err != nil {
					return nil, err
				}
				return applyEnv(t), nil
			}
		}
		return newIOTerminal(os.Stdin, opts.Output, ioCaps()), nil
	}
	t, err := openDefaultTTY()
	if err != nil {
		return nil, err
	}
	return applyEnv(t), nil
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
	if !opts.Theme.initialized {
		opts.Theme = DefaultDarkTheme()
	}
	if !opts.DarkTheme.initialized {
		opts.DarkTheme = DefaultDarkTheme()
	}
	if !opts.LightTheme.initialized {
		opts.LightTheme = DefaultLightTheme()
	}
	if opts.ProbeTimeout <= 0 {
		opts.ProbeTimeout = defaultProbeTimeout
	}
	if opts.HasRenderMode {
		opts.Theme.RenderMode = opts.RenderMode
		opts.DarkTheme.RenderMode = opts.RenderMode
		opts.LightTheme.RenderMode = opts.RenderMode
	}

	t, err := openConfiguredTerminal(opts)
	if err != nil {
		return nil, err
	}
	if sc, ok := t.(signalController); ok && opts.WithoutSignals {
		sc.SetWithoutSignals(true)
	}
	if altSetter, ok := t.(AltScreenController); ok {
		altSetter.SetAltScreen(!opts.Inline)
	}
	if mm, ok := t.(mouseModeController); ok && opts.Mouse != MouseModeInherit {
		mm.SetMouseMode(opts.Mouse)
	}
	if bp, ok := t.(bracketedPasteController); ok && opts.DisableBracketPaste {
		bp.SetBracketedPaste(false)
	}
	if fr, ok := t.(focusReportingController); ok && opts.DisableFocusReport {
		fr.SetFocusReporting(false)
	}

	w, h, err := t.Size()
	if err != nil || w <= 0 || h <= 0 {
		w, h = 80, 24
	}
	if opts.WindowWidth > 0 {
		w = opts.WindowWidth
	}
	if opts.WindowHeight > 0 {
		h = opts.WindowHeight
	}
	if opts.WindowWidth > 0 || opts.WindowHeight > 0 {
		if iot, ok := t.(*ioTerminal); ok {
			iot.mu.Lock()
			iot.w, iot.h = w, h
			iot.mu.Unlock()
		}
	}

	var initialCaps Capabilities
	if opts.HasCaps {
		initialCaps = opts.Caps
		opts.DisableProbe = true
	} else if capProvider, ok := t.(CapabilityProvider); ok {
		initialCaps = capProvider.Capabilities()
	} else if opts.HasEnv {
		initialCaps = DetectCapabilitiesEnv(opts.Env)
		initialCaps.ColorProfile = t.ColorProfile()
	} else {
		initialCaps = Capabilities{ColorProfile: t.ColorProfile()}
	}
	if opts.HasColorProfile {
		initialCaps.ColorProfile = opts.ColorProfile
	}
	if initialCaps.ColorProfile == ProfilePlain {
		sanitizePlainCapabilities(&initialCaps)
		opts.DisableProbe = true
	}
	if opts.HasCaps || opts.HasColorProfile || initialCaps.ColorProfile == ProfilePlain {
		if ca, ok := t.(CapabilityApplier); ok {
			ca.ApplyCapabilities(initialCaps)
			if cp, ok := t.(CapabilityProvider); ok {
				initialCaps = cp.Capabilities()
			}
		}
	}
	if initialCaps.NoInput {
		opts.DisableProbe = true
	}

	osc7577Token := ""
	if opts.HasEnv {
		osc7577Token = envLookup(opts.Env)(osc7577TokenEnv)
	} else {
		osc7577Token = os.Getenv(osc7577TokenEnv)
	}

	initialTheme := opts.Theme
	if opts.AutoTheme {
		if initialCaps.HasBackground {
			if initialCaps.BackgroundIsDark {
				initialTheme = opts.DarkTheme
			} else {
				initialTheme = opts.LightTheme
			}
		} else if !opts.HasTheme {
			initialTheme = opts.DarkTheme
		}
	}

	e := &Root{
		opts:          opts,
		term:          t,
		width:         w,
		height:        h,
		theme:         initialTheme,
		themeBase:     initialTheme,
		useAutoPair:   opts.AutoTheme,
		manualTheme:   opts.HasTheme && !opts.AutoTheme,
		caps:          initialCaps,
		osc7577Token:  osc7577Token,
		windowFocused: true,
		winState: appliedWindowState{
			title:        opts.Title,
			hasTitle:     opts.Title != "",
			inline:       opts.Inline,
			mouse:        opts.Mouse,
			bracketPaste: !opts.DisableBracketPaste,
			kittyFlags:   defaultKittyKeyboardFlags,
		},
		events:      newEventQueue(),
		execCh:      make(chan execRequest, 4),
		wakeCh:      make(chan struct{}, 1),
		quitCh:      make(chan struct{}),
		inputStopCh: make(chan struct{}),
		baseDone:    make(chan struct{}),
		runDone:     make(chan struct{}),
	}
	e.termRestored.Store(true)
	e.themeFuncs = ThemeControls{
		SetMode:         e.setThemeMode,
		ToggleMode:      e.toggleThemeMode,
		SetLight:        e.setThemeLight,
		CycleLight:      e.cycleThemeLight,
		SetRenderMode:   e.setThemeRenderMode,
		CycleRenderMode: e.cycleThemeRenderMode,
		SetDensity:      e.setThemeDensity,
		SetBackground:   e.setThemeBackground,
		SetText:         e.setThemeText,
		ResetOverrides:  e.resetThemeOverrides,
		active:          true,
	}
	if opts.Clock != nil {
		e.clock = opts.Clock
	} else {
		e.clock = &engineRealClock{engine: e}
	}
	e.lastInputAt = e.clock.Now()

	e.renderer = newDiffRenderer(w, h, initialCaps.ColorProfile)
	e.renderer.Inline = opts.Inline
	e.renderer.NoScrollRegions = opts.DisableScrollRegions
	e.renderer.SyncOutput = opts.SyncOutput && initialCaps.SyncOutput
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
	e.reconciler.SetStrictMode(opts.StrictMode)
	e.reconciler.SetOnSchedule(func(_ laneMask) {
		e.wake()
	})
	e.reconciler.SetShouldYield(func() bool {
		return e.events.pending() > 0
	})
	e.app = newAppHandle(e)
	return e, nil
}

func (e *Root) appHandle() AppHandle { return e.app }

func (e *Root) overlays() *overlayState { return &e.overlay }

var rootShell = Component(rootShellComponent)

func (e *Root) buildRootElement() Node {
	return rootShell(e)
}

func rootShellComponent(_ *Ctx, e *Root) Node {
	e.mu.Lock()
	th, el := e.theme, e.rootEl
	e.mu.Unlock()
	return themeControlsContext.Provider(e.themeControls(th), ThemeContext.Provider(th, el))
}

func (e *Root) themeControls(th Theme) ThemeControls {
	tc := e.themeFuncs
	tc.Theme = th
	tc.Mode = th.Mode
	tc.Light = th.Light
	tc.RenderMode = th.RenderMode
	tc.Density = th.Density
	tc.ShadowIntensity = th.ShadowIntensity
	return tc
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

func (e *Root) applyThemeAdjustmentsLocked(base Theme) Theme {
	slot := themeSlot(base.Mode)
	bgOv := e.themeOverrides.bg[slot]
	fgOv := e.themeOverrides.text[slot]
	light := base.Light
	if e.hasUserLight {
		light = e.userLight
	}
	renderMode := base.RenderMode
	if e.hasUserRenderMode {
		renderMode = e.userRenderMode
	}
	density := base.Density
	if e.hasUserDensity {
		density = e.userDensity
	}
	if !bgOv.IsSet() && !fgOv.IsSet() {
		base.Light = light
		base.RenderMode = renderMode
		base.Density = density
		return base
	}
	o := base.rebuildOpts()
	o.Light = light
	o.RenderMode = renderMode
	o.Density = density
	if bgOv.IsSet() {
		o.Background = bgOv
	}
	if fgOv.IsSet() {
		o.Text = fgOv
	}
	return BuildTheme(o)
}

func (e *Root) setThemeModeLocked(mode ThemeMode) bool {
	if mode == ModeAuto {
		mode = ModeDark
	}
	e.manualTheme = true
	var base Theme
	if e.useAutoPair {
		base = e.autoThemeFor(mode == ModeDark)
	} else {
		o := e.themeBase.rebuildOpts()
		o.Mode = mode
		base = BuildTheme(o)
	}
	e.themeBase = base
	next := e.applyThemeAdjustmentsLocked(base)
	if next == e.theme {
		return false
	}
	e.theme = next
	e.forceFull = true
	return true
}

func (e *Root) setThemeMode(mode ThemeMode) {
	e.mu.Lock()
	changed := e.setThemeModeLocked(mode)
	e.mu.Unlock()
	if changed {
		e.scheduleRootRefresh()
	}
}

func (e *Root) toggleThemeMode() {
	e.mu.Lock()
	changed := e.setThemeModeLocked(e.theme.Mode.Toggle())
	e.mu.Unlock()
	if changed {
		e.scheduleRootRefresh()
	}
}

func (e *Root) applyThemeUpdate(mutate func()) {
	e.mu.Lock()
	mutate()
	next := e.applyThemeAdjustmentsLocked(e.themeBase)
	changed := next != e.theme
	if changed {
		e.theme = next
		e.forceFull = true
	}
	e.mu.Unlock()
	if changed {
		e.scheduleRootRefresh()
	}
}

func (e *Root) setThemeLight(src LightSource) {
	e.applyThemeUpdate(func() { e.hasUserLight, e.userLight = true, src })
}

func (e *Root) cycleThemeLight() {
	e.applyThemeUpdate(func() { e.hasUserLight, e.userLight = true, e.theme.Light.Next() })
}

func (e *Root) setThemeRenderMode(rm SurfaceRenderMode) {
	e.applyThemeUpdate(func() { e.hasUserRenderMode, e.userRenderMode = true, rm })
}

func (e *Root) cycleThemeRenderMode() {
	e.applyThemeUpdate(func() { e.hasUserRenderMode, e.userRenderMode = true, e.theme.RenderMode.Next() })
}

func (e *Root) setThemeDensity(d Density) {
	e.applyThemeUpdate(func() { e.hasUserDensity, e.userDensity = true, d })
}

func (e *Root) setThemeBackground(col Color) {
	e.applyThemeUpdate(func() { e.themeOverrides.bg[themeSlot(e.theme.Mode)] = col })
}

func (e *Root) setThemeText(col Color) {
	e.applyThemeUpdate(func() { e.themeOverrides.text[themeSlot(e.theme.Mode)] = col })
}

func (e *Root) resetThemeOverrides() {
	e.applyThemeUpdate(func() {
		slot := themeSlot(e.theme.Mode)
		e.themeOverrides.bg[slot] = NoColor
		e.themeOverrides.text[slot] = NoColor
	})
}

func (e *Root) hasOtherFocusable(id string) bool {
	scope, trapped := focusScope(e.host.Root, e.host.Portals)
	candidates := focusableIDs(scope)
	if len(candidates) == 0 && !trapped {
		e.focus.mu.Lock()
		n := len(e.focus.order)
		hasSelf := slices.Contains(e.focus.order, id)
		e.focus.mu.Unlock()
		return n > 1 || (n == 1 && !hasSelf)
	}
	for _, cand := range candidates {
		if cand != id {
			return true
		}
	}
	return false
}

func (e *Root) suspendImmediate() error {
	sc, ok := e.term.(suspendController)
	if !ok {
		return nil
	}
	if e.isStopping() || e.terminalReleased.Load() {
		return nil
	}
	e.loopBusySince.Store(0)
	defer e.resetTickAfterExec.Store(true)
	e.waitFlusherIdle()
	e.setMouseShape(MouseShapeAuto)
	if e.lockTermWrite() {
		_ = e.renderer.clearGraphics(e.term)
		e.resetWindowOverridesLocked()
		e.termWriteMu.Unlock()
	}
	return sc.SuspendProcess()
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

func (e *Root) marshalCtrl(req execRequest) error {
	if e.isStopping() {
		return ctrlAbortErr(req.kind)
	}
	select {
	case <-e.runDone:
		return ctrlAbortErr(req.kind)
	default:
	}
	req.done = make(chan error, 1)
	select {
	case e.execCh <- req:
		e.wake()
	case <-e.quitCh:
		return ctrlAbortErr(req.kind)
	case <-e.runDone:
		return ctrlAbortErr(req.kind)
	}
	select {
	case err := <-req.done:
		return err
	case <-e.runDone:
		select {
		case err := <-req.done:
			return err
		default:
			return ctrlAbortErr(req.kind)
		}
	}
}

func (e *Root) releaseTerminalImmediate() error {
	e.releaseMu.Lock()
	defer e.releaseMu.Unlock()
	if e.shuttingDown.Load() || e.terminalReleased.Load() {
		return nil
	}
	if !e.shuttingDown.Load() && e.Capabilities().ColorProfile != ProfilePlain {
		e.setMouseShape(MouseShapeAuto)
	}
	e.terminalReleased.Store(true)

	e.waitFlusherIdle()
	if ip, ok := e.term.(inputPauser); ok {
		ip.PauseInput()
	}
	var err error
	wasRaw := e.rawEntered.Load()
	if e.lockTermWrite() {
		_ = e.renderer.clearGraphics(e.term)
		e.resetWindowOverridesLocked()
		if wasRaw {
			err = e.term.Restore()
			if err == nil {
				e.termRestored.Store(true)
				e.rawEntered.Store(false)
			}
		}
		e.termWriteMu.Unlock()
	} else if wasRaw {
		err = errors.New("matrix: terminal output unavailable")
	}
	if err != nil {
		e.terminalReleased.Store(false)
		if ip, ok := e.term.(inputPauser); ok {
			ip.ResumeInput()
		}
		return err
	}
	e.releasedFromRaw = wasRaw
	return nil
}

func (e *Root) restoreTerminalImmediate() error {
	e.releaseMu.Lock()
	if e.isStopping() || !e.terminalReleased.Load() {
		e.releaseMu.Unlock()
		return nil
	}
	wasRaw := e.releasedFromRaw

	var err error
	if wasRaw {
		if e.lockTermWrite() {
			err = e.term.EnterRaw()
			if err == nil {
				e.termRestored.Store(false)
				e.rawEntered.Store(true)
			}
			e.termWriteMu.Unlock()
		} else {
			err = errors.New("matrix: terminal output unavailable")
		}
		if err != nil {
			e.releaseMu.Unlock()
			return err
		}
	}

	e.terminalReleased.Store(false)
	e.releasedFromRaw = false

	if ip, ok := e.term.(inputPauser); ok {
		ip.ResumeInput()
	}

	w, h, sErr := e.term.Size()
	if sErr != nil || w <= 0 || h <= 0 {
		e.mu.Lock()
		w, h = e.width, e.height
		e.mu.Unlock()
	}

	e.mu.Lock()
	e.winState = appliedWindowState{
		inline:       e.renderer.Inline,
		mouse:        e.winState.mouse,
		bracketPaste: e.winState.bracketPaste,
		kittyFlags:   e.winState.kittyFlags,
	}
	e.forceFull = true
	e.needFrame = true
	e.mu.Unlock()

	e.syncWindows()
	loopActive := e.loopActive.Load()
	if loopActive {
		e.events.push(ResizeEvent{Width: w, Height: h, Resumed: true})
	}
	e.releaseMu.Unlock()

	if !loopActive {
		e.handleEvent(ResizeEvent{Width: w, Height: h, Resumed: true})
	}
	e.wake()
	return nil
}

func (e *Root) runExecImmediate(cmd *exec.Cmd) error {
	if e.isStopping() {
		return context.Canceled
	}
	e.loopBusySince.Store(0)
	defer e.resetTickAfterExec.Store(true)
	if err := e.ReleaseTerminal(); err != nil {
		return err
	}
	var ttyIn, ttyOut *os.File
	if fp, ok := e.term.(ttyFilesProvider); ok {
		ttyIn, ttyOut = fp.TTYFiles()
	}
	var inR io.Reader = os.Stdin
	if ttyIn != nil {
		inR = ttyIn
	}
	var outW io.Writer = os.Stdout
	var errW io.Writer = os.Stderr
	if ttyOut != nil {
		outW = ttyOut
		errW = ttyOut
	}
	if cmd.Stdin == nil {
		cmd.Stdin = inR
	}
	if cmd.Stdout == nil {
		cmd.Stdout = outW
	}
	if cmd.Stderr == nil {
		cmd.Stderr = errW
	}
	if cmd.Env == nil {
		if _, ok := os.LookupEnv(osc7577TokenEnv); ok {
			cmd.Env = stripEnvKey(os.Environ(), osc7577TokenEnv)
		}
	} else {
		cmd.Env = stripEnvKey(cmd.Env, osc7577TokenEnv)
	}
	runErr := cmd.Run()
	restoreErr := e.RestoreTerminal()
	if runErr != nil {
		return runErr
	}
	return restoreErr
}

func stripEnvKey(env []string, key string) []string {
	if key == "" || len(env) == 0 {
		return env
	}
	prefix := key + "="
	found := false
	for _, entry := range env {
		if strings.HasPrefix(entry, prefix) {
			found = true
			break
		}
	}
	if !found {
		return env
	}
	out := make([]string, 0, len(env)-1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return out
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
	if e.isStopping() {
		return zero, context.Canceled
	}
	caps := e.Capabilities()
	if caps.NoInput {
		return zero, errors.New("matrix: terminal input unavailable")
	}
	if caps.ColorProfile == ProfilePlain {
		return zero, errors.New("matrix: terminal queries disabled in plain profile")
	}
	if !e.loopActive.Load() || !e.rawEntered.Load() {
		return zero, errors.New("matrix: root is not running")
	}
	if e.terminalReleased.Load() {
		return zero, errors.New("matrix: terminal is released")
	}

	if !e.lockTermWrite() {
		return zero, errors.New("matrix: terminal output unavailable")
	}
	if e.isStopping() {
		e.termWriteMu.Unlock()
		return zero, context.Canceled
	}
	if !e.loopActive.Load() || !e.rawEntered.Load() {
		e.termWriteMu.Unlock()
		return zero, errors.New("matrix: root is not running")
	}
	if e.terminalReleased.Load() {
		e.termWriteMu.Unlock()
		return zero, errors.New("matrix: terminal is released")
	}
	ch := make(chan T, 1)
	q.enqueue(ch)
	e.queryPendingCount.Add(1)
	_, wErr := io.WriteString(e.term, seq)
	if wErr != nil {
		if q.remove(ch) {
			decPositive(&e.queryPendingCount)
		}
	}
	e.termWriteMu.Unlock()
	if wErr != nil {
		return zero, wErr
	}

	select {
	case ev := <-ch:
		return ev, nil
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

func (e *Root) expectingCursorPosition() bool {
	return e.cursorPosPending() > 0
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
	subs := e.winFocusSubs.clone()
	e.mu.Unlock()
	for _, fn := range subs {
		fn(focused)
	}
}

func (e *Root) subscribeWindowFocus(fn func(bool)) Cleanup {
	return subscribeLocked(&e.mu, &e.winFocusSubs, fn)
}
func (e *Root) registerBeforeQuit(guard func() bool) Cleanup {
	return subscribeLocked(&e.mu, &e.quitGuards, guard)
}
func (e *Root) subscribeResume(fn func()) Cleanup { return subscribeLocked(&e.mu, &e.resumeSubs, fn) }
func (e *Root) subscribeClipboard(fn func(string, bool)) Cleanup {
	return subscribeLocked(&e.mu, &e.clipboardSubs, fn)
}
func (e *Root) subscribeWindowSize(fn func(Rect)) Cleanup {
	return subscribeLocked(&e.mu, &e.sizeSubs, fn)
}
func (e *Root) subscribeKey(fn func(*KeyEvent)) Cleanup {
	return subscribeLocked(&e.mu, &e.keySubs, fn)
}
func (e *Root) subscribeKeyUp(fn func(*KeyEvent)) Cleanup {
	return subscribeLocked(&e.mu, &e.keyUpSubs, fn)
}
func (e *Root) subscribePaste(fn func(*PasteEvent)) Cleanup {
	return subscribeLocked(&e.mu, &e.pasteSubs, fn)
}
func (e *Root) subscribeActivity(fn func()) Cleanup {
	return subscribeLocked(&e.mu, &e.activitySubs, fn)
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
	subs := e.activitySubs.clone()
	e.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
}

func (e *Root) storeClipboard(text string, primary bool) []func(string, bool) {
	e.mu.Lock()
	if primary {
		e.lastPrimary = text
		e.hasPrimary = true
	} else {
		e.lastClipboard = text
		e.hasClipboard = true
	}
	subs := e.clipboardSubs.clone()
	e.mu.Unlock()
	return subs
}

func (e *Root) deliverClipboard(text string, primary bool) {
	if decPositive(&e.clipboardInFlight) {
		decPositive(&e.queryPendingCount)
	}
	for _, fn := range e.storeClipboard(text, primary) {
		fn(text, primary)
	}
}

func (e *Root) copyClipboard(text string, primary bool) {
	subs := e.storeClipboard(text, primary)

	caps := e.Capabilities()
	if caps.ColorProfile != ProfilePlain && !e.isStopping() && !e.terminalReleased.Load() {
		if e.lockTermWrite() {
			if !e.isStopping() && !e.terminalReleased.Load() {
				if primary {
					if pc, ok := e.term.(primaryClipboardCopier); ok {
						_ = pc.CopyPrimaryClipboard(text)
					} else if caps.OSC52 {
						_, _ = io.WriteString(e.term, formatOSC52Selection("p", text))
					}
				} else {
					_ = e.term.CopyClipboard(text)
				}
			}
			e.termWriteMu.Unlock()
		}
	}

	for _, fn := range subs {
		fn(text, primary)
	}
}

func (e *Root) requestClipboardRead(primary bool) {
	if e.isStopping() {
		return
	}
	caps := e.Capabilities()
	if !caps.OSC52 || caps.NoInput || caps.ColorProfile == ProfilePlain {
		if txt, ok := e.readClipboard(primary); ok {
			e.deliverClipboard(txt, primary)
		}
		return
	}
	if e.terminalReleased.Load() {
		return
	}
	if e.lockTermWrite() {
		if e.isStopping() || e.terminalReleased.Load() {
			e.termWriteMu.Unlock()
			return
		}
		e.clipboardInFlight.Add(1)
		e.queryPendingCount.Add(1)
		_, err := io.WriteString(e.term, formatOSC52Query(primary))
		if err != nil {
			if decPositive(&e.clipboardInFlight) {
				decPositive(&e.queryPendingCount)
			}
		}
		e.termWriteMu.Unlock()
	}
}

func (e *Root) readClipboard(primary bool) (string, bool) {
	if !primary {
		if r, ok := e.term.(ClipboardReader); ok {
			if txt, err := r.ReadClipboard(); err == nil {
				return txt, true
			}
		}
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
	var once sync.Once
	return func() {
		once.Do(func() {
			e.mu.Lock()
			e.frameSubs.remove(id)
			active := e.frameSubs.len() > 0
			e.hasFrameSubs.Store(active)
			if !active {
				e.frameClockActive = false
				e.lastHeadlessFrame = time.Time{}
			}
			e.mu.Unlock()
		})
	}
}

func (e *Root) registerFocus(id string, autoFocus bool) Cleanup {
	e.focus.Register(id, autoFocus)
	return func() { e.focus.Unregister(id) }
}

func (e *Root) subscribeFocus(fn func(activeID string)) Cleanup {
	return e.focus.Subscribe(fn)
}

func (e *Root) spawnWorker(ctx context.Context, fn func(context.Context)) {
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

func (e *Root) wake() {
	select {
	case e.wakeCh <- struct{}{}:
	default:
	}
}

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
	guards := e.quitGuards.clone()
	e.mu.Unlock()
	for i := len(guards) - 1; i >= 0; i-- {
		if !guards[i]() {
			return false
		}
	}
	return true
}

func (e *Root) quit() {
	if !e.allowQuit() {
		return
	}
	e.forceQuit()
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
	st := appliedWindowState{
		title:        e.opts.Title,
		hasTitle:     e.opts.Title != "",
		inline:       e.opts.Inline,
		mouse:        e.opts.Mouse,
		bracketPaste: !e.opts.DisableBracketPaste,
		kittyFlags:   defaultKittyKeyboardFlags,
	}
	for _, wp := range e.host.Windows {
		if wp.HasTitle || wp.Title != "" {
			st.title = wp.Title
			st.hasTitle = true
		}
		switch wp.Screen {
		case ScreenAlt:
			st.inline = false
		case ScreenInline:
			st.inline = true
		}
		if wp.Mouse != MouseModeInherit {
			st.mouse = wp.Mouse
		}
		if wp.DisableBracketedPaste {
			st.bracketPaste = false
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
			st.kittyFlags = kittyFlagsForEnhancements(wp.Keyboard)
		}
	}
	return st
}

func (e *Root) syncWindows() (screenSwitched bool) {
	if e.terminalReleased.Load() {
		return false
	}
	next := e.computeWindowState()

	e.mu.Lock()
	if e.terminalReleased.Load() {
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

	if next.inline != prev.inline {
		screenSwitched = true
		e.waitFlusherIdle()
		if e.lockTermWrite() {
			_ = e.renderer.clearGraphics(e.term)
			if altSetter, ok := e.term.(AltScreenController); ok {
				altSetter.SetAltScreen(!next.inline)
			}
			e.termWriteMu.Unlock()
		}

		e.renderer.Inline = next.inline
		e.renderer.resetInline()
		if next.inline {
			e.renderer.resize(w, max(1, min(e.renderer.Back.Height, h)))
		} else {
			e.renderer.resize(w, h)
		}
		e.host.Root.markDirty()
		e.mu.Lock()
		e.forceFull = true
		e.mu.Unlock()
	}

	if next.mouse != prev.mouse {
		if mm, ok := e.term.(mouseModeController); ok {
			if e.lockTermWrite() {
				mm.SetMouseMode(next.mouse)
				e.termWriteMu.Unlock()
			}
		}
	}
	if next.bracketPaste != prev.bracketPaste {
		if bp, ok := e.term.(bracketedPasteController); ok {
			if e.lockTermWrite() {
				bp.SetBracketedPaste(next.bracketPaste)
				e.termWriteMu.Unlock()
			}
		}
	}
	if next.kittyFlags != prev.kittyFlags {
		if kk, ok := e.term.(kittyKeyboardController); ok {
			if e.lockTermWrite() {
				kk.SetKittyKeyboardFlags(next.kittyFlags)
				e.termWriteMu.Unlock()
			}
		}
	}

	if e.Capabilities().ColorProfile == ProfilePlain {
		return screenSwitched
	}

	if next.hasTitle != prev.hasTitle || next.title != prev.title {
		title := ""
		if next.hasTitle {
			title = next.title
		}
		if e.lockTermWrite() {
			_ = e.term.SetTitle(title)
			e.termWriteMu.Unlock()
		}
	}

	var oscOut []byte
	if next.termFG != prev.termFG {
		if next.termFG.IsSet() && !next.termFG.IsDefault() {
			oscOut = append(oscOut, formatOSCColor(10, next.termFG)...)
		} else if prev.termFG.IsSet() && !prev.termFG.IsDefault() {
			oscOut = append(oscOut, seqResetTerminalFG...)
		}
	}
	if next.termBG != prev.termBG {
		if next.termBG.IsSet() && !next.termBG.IsDefault() {
			oscOut = append(oscOut, formatOSCColor(11, next.termBG)...)
		} else if prev.termBG.IsSet() && !prev.termBG.IsDefault() {
			oscOut = append(oscOut, seqResetTerminalBG...)
		}
	}
	if next.hasProgress != prev.hasProgress || (next.hasProgress && next.progress != prev.progress) {
		if next.hasProgress {
			oscOut = append(oscOut, formatProgressBar(&next.progress)...)
		} else if prev.hasProgress {
			oscOut = append(oscOut, seqResetProgressBar...)
		}
	}
	if next.hasStatus != prev.hasStatus || (next.hasStatus && next.status != prev.status) {
		if next.hasStatus {
			oscOut = append(oscOut, formatProgramStatus(&next.status)...)
		} else if prev.hasStatus {
			oscOut = append(oscOut, seqResetProgramStatus...)
		}
	}
	if e.osc7577Token != "" && (next.hasResume != prev.hasResume || (next.hasResume && !next.resume.equal(prev.resume))) {
		if next.hasResume {
			if seq := formatProgramResume(e.osc7577Token, next.resume); seq != "" {
				oscOut = append(oscOut, seq...)
			} else {
				e.mu.Lock()
				if e.winState.hasResume && e.winState.resume.equal(next.resume) {
					e.winState.hasResume = false
					e.winState.resume = ProgramResume{}
				}
				e.mu.Unlock()
				if prev.hasResume {
					oscOut = append(oscOut, seqClearProgramResume(e.osc7577Token)...)
				}
			}
		} else if prev.hasResume {
			oscOut = append(oscOut, seqClearProgramResume(e.osc7577Token)...)
		}
	}
	if len(oscOut) > 0 {
		if e.lockTermWrite() {
			_, _ = e.term.Write(oscOut)
			e.termWriteMu.Unlock()
		}
	}
	return screenSwitched
}

func (e *Root) resetWindowOverridesLocked() {
	e.mu.Lock()
	prev := e.winState
	e.winState.termFG = NoColor
	e.winState.termBG = NoColor
	e.winState.hasProgress = false
	e.winState.progress = ProgressBar{}
	e.winState.hasStatus = false
	e.winState.status = ProgramStatus{}
	e.winState.hasResume = false
	e.winState.resume = ProgramResume{}
	e.mu.Unlock()

	if e.Capabilities().ColorProfile == ProfilePlain {
		return
	}

	var oscOut []byte
	if prev.termFG.IsSet() && !prev.termFG.IsDefault() {
		oscOut = append(oscOut, seqResetTerminalFG...)
	}
	if prev.termBG.IsSet() && !prev.termBG.IsDefault() {
		oscOut = append(oscOut, seqResetTerminalBG...)
	}
	if prev.hasProgress {
		oscOut = append(oscOut, seqResetProgressBar...)
	}
	if prev.hasStatus {
		oscOut = append(oscOut, seqResetProgramStatus...)
	}
	if prev.hasResume && e.osc7577Token != "" {
		oscOut = append(oscOut, seqClearProgramResume(e.osc7577Token)...)
	}
	if len(oscOut) > 0 {
		_, _ = e.term.Write(oscOut)
	}
}
