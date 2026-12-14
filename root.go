package matrix

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

// ErrInterrupted is returned by [Run], [RunContext], and [Root.Run] when the application exits
// due to an unhandled Ctrl+C interrupt or a termination signal (SIGINT, SIGTERM or SIGHUP).
var ErrInterrupted = errors.New("matrix: program interrupted")

// Clock abstracts wall-clock time and scheduled timers so time-dependent UI logic can be
// driven deterministically in tests.
type Clock interface {
	Now() time.Time
	AfterFunc(d time.Duration, fn func()) Cleanup
	Every(d time.Duration, fn func()) Cleanup
}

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
	DebugHighlight       bool
	OnFrameStats         func(FrameStats)
	RenderMode           SurfaceRenderMode
	HasRenderMode        bool
}

// FrameStats reports per-frame timing, layout, paint, and terminal flush telemetry.
type FrameStats struct {
	ReconcileDuration time.Duration
	LayoutDuration    time.Duration
	PaintDuration     time.Duration
	DiffDuration      time.Duration
	FlushDuration     time.Duration
	BytesWritten      int
	LayoutVisited     int
	CellsPainted      int
	CellsChanged      int
	RowsScrolled      int
	IncrementalPaint  bool
	WriteError        error
	PixelsOnlyPaint   bool
	SkippedFrames     int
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

// Option configures a [Root] passed to [Run], [RunContext], or [CreateRoot].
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

// WithEnv supplies explicit `KEY=VALUE` environment variables for capability detection (such as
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

// WithDebugHighlight outlines repainted damage rectangles on each frame for visual performance debugging.
func WithDebugHighlight() Option { return func(o *options) { o.DebugHighlight = true } }

// WithFrameStats registers a callback invoked on the render loop after each frame finishes writing.
func WithFrameStats(fn func(FrameStats)) Option {
	return func(o *options) { o.OnFrameStats = fn }
}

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
//     and first-class text rendering otherwise. Text is always the terminal's own.
//   - [RenderPixels]: pixels wherever the terminal can show them, drawing the whole screen as
//     one image where that is the only way, and falling back to text when unavailable.
//   - [RenderText]: forces the first-class text renderer across every terminal.
func WithRenderMode(mode SurfaceRenderMode) Option {
	return func(o *options) {
		o.RenderMode = mode
		o.HasRenderMode = true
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

type keySub struct {
	id uint64
	fn func(*KeyEvent)
}

type sizeSub struct {
	id uint64
	fn func(Rect)
}

type winFocusSub struct {
	id uint64
	fn func(bool)
}

type clipboardSub struct {
	id uint64
	fn func(text string, primary bool)
}

type quitGuardSub struct {
	id uint64
	fn func() bool
}

type resumeSub struct {
	id uint64
	fn func()
}

type frameSub struct {
	id uint64
	fn func(time.Duration)
}

type focusMove struct{ prev, next string }

type execRequest struct {
	cmd  *exec.Cmd
	fn   func(error)
	done chan error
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

	rootEl Node

	mu               sync.Mutex
	width, height    int
	theme            Theme
	manualTheme      bool
	caps             Capabilities
	probeState       *probeState
	winState         appliedWindowState
	windowFocused    bool
	hoveredNode      *HostNode
	hoverPath        []*HostNode
	mouseShape       MouseShape
	capturedNode     *HostNode
	hoverScratch     []*HostNode
	flushing         bool
	forceFull        bool
	needFrame        bool
	work             frameWork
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
	debugHighlight   *Rect
	terminalReleased bool

	subSeq            atomic.Uint64
	keySubs           []keySub
	sizeSubs          []sizeSub
	winFocusSubs      []winFocusSub
	clipboardSubs     []clipboardSub
	quitGuards        []quitGuardSub
	resumeSubs        []resumeSub
	frameSubs         []frameSub
	frameSubSnap      []frameSub
	frameClockActive  bool
	lastHeadlessFrame time.Time
	hasFrameSubs      atomic.Bool
	focusQ            []focusMove
	lastStats         FrameStats
	lastWriteDur      atomic.Int64
	skippedFrames     atomic.Int64
	probeDone         atomic.Bool
	queryPending      atomic.Bool
	interrupted       atomic.Bool

	events        *eventQueue
	execCh        chan execRequest
	wakeCh        chan struct{}
	flushCh       chan outputFrame
	completed     chan FrameStats
	writeErr      error
	freeBufCh     chan []byte
	flushDoneCh   chan struct{}
	flushInFlight atomic.Int32
	flushWG       sync.WaitGroup
	termWriteMu   sync.Mutex
	quitOnce      sync.Once
	quitCh        chan struct{}
	workerWG      sync.WaitGroup
	workerMu      sync.Mutex
	workersClosed bool
	baseCtx       context.Context
	cancel        context.CancelFunc

	loopActive         atomic.Bool
	loopGID            atomic.Uint64
	pointerPressGID    atomic.Uint64
	runDone            chan struct{}
	runDoneOnce        sync.Once
	abandoned          atomic.Bool
	tornDown           bool
	emergencyOnce      sync.Once
	workerGrace        time.Duration
	flushGrace         time.Duration
	unmountGrace       time.Duration
	emergencyGrace     time.Duration
	inputStallPatience time.Duration
}

const (
	defaultWorkerGrace        = 250 * time.Millisecond
	defaultFlushGrace         = 500 * time.Millisecond
	defaultUnmountGrace       = time.Second
	defaultEmergencyGrace     = 2 * time.Second
	defaultInputStallPatience = 2 * time.Second
)

// Run mounts element, renders it on the terminal, and blocks until the application quits.
// If the user exits via an unhandled Ctrl+C, Run returns [ErrInterrupted].
func Run(element Node, opts ...Option) error {
	return RunContext(context.Background(), element, opts...)
}

// RunContext mounts element like [Run] and also stops cleanly when ctx is canceled.
func RunContext(ctx context.Context, element Node, opts ...Option) error {
	root, err := CreateRoot(opts...)
	if err != nil {
		return err
	}
	root.Render(element)
	return root.Run(ctx)
}

// CreateRoot opens (or wraps) the configured terminal and returns a [Root] ready to render into.
func CreateRoot(opts ...Option) (*Root, error) {
	return newRoot(buildOptions(opts))
}

func openConfiguredTerminal(opts options) (Terminal, error) {
	if opts.Terminal != nil {
		return opts.Terminal, nil
	}
	envCaps := DetectCapabilities()
	if opts.HasEnv {
		envCaps = DetectCapabilitiesEnv(opts.Env)
	}
	if opts.CustomIO {
		inF, inOK := opts.Input.(*os.File)
		outF, outOK := opts.Output.(*os.File)
		if inOK && outOK && isFileTTY(inF) {
			t, err := OpenTTY(inF, outF)
			if err != nil {
				return nil, err
			}
			if opts.HasEnv {
				if ca, ok := t.(CapabilityApplier); ok {
					ca.ApplyCapabilities(envCaps)
				}
			}
			return t, nil
		}
		return newIOTerminal(opts.Input, opts.Output, envCaps), nil
	}
	if opts.Output != nil {
		if outF, ok := opts.Output.(*os.File); ok {
			inF := os.Stdin
			if !isFileTTY(inF) {
				if tty, err := openDefaultTTY(); err == nil {
					if fp, ok := tty.(TTYFilesProvider); ok {
						ttyIn, _ := fp.TTYFiles()
						_ = tty.Close()
						if ttyIn != nil {
							if reopened, rErr := os.OpenFile(ttyIn.Name(), os.O_RDONLY, 0); rErr == nil {
								t, tErr := OpenTTY(reopened, outF)
								if tErr == nil {
									return t, nil
								}
								_ = reopened.Close()
							}
						}
					} else {
						_ = tty.Close()
					}
				}
			} else if isFileTTY(outF) {
				return OpenTTY(inF, outF)
			}
		}
		return newIOTerminal(os.Stdin, opts.Output, envCaps), nil
	}
	t, err := openDefaultTTY()
	if err != nil {
		return nil, err
	}
	if opts.HasEnv {
		if ca, ok := t.(CapabilityApplier); ok {
			ca.ApplyCapabilities(envCaps)
		}
	}
	return t, nil
}

func newRoot(opts options) (*Root, error) {
	if opts.TargetFPS <= 0 {
		opts.TargetFPS = 60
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
	if sc, ok := t.(SignalController); ok && opts.WithoutSignals {
		sc.SetWithoutSignals(true)
	}
	if altSetter, ok := t.(AltScreenController); ok {
		altSetter.SetAltScreen(!opts.Inline)
	}
	if mm, ok := t.(MouseModeController); ok && opts.Mouse != MouseModeInherit {
		mm.SetMouseMode(opts.Mouse)
	}
	if bp, ok := t.(BracketedPasteController); ok && opts.DisableBracketPaste {
		bp.SetBracketedPaste(false)
	}
	if fr, ok := t.(FocusReportingController); ok && opts.DisableFocusReport {
		fr.SetFocusReporting(false)
	}

	var initialCaps Capabilities
	if capProvider, ok := t.(CapabilityProvider); ok {
		initialCaps = capProvider.Capabilities()
	} else if opts.HasEnv {
		initialCaps = DetectCapabilitiesEnv(opts.Env)
		initialCaps.ColorProfile = t.ColorProfile()
	} else {
		initialCaps = Capabilities{ColorProfile: t.ColorProfile()}
	}
	if initialCaps.NoInput {
		opts.DisableProbe = true
	}

	w, h, err := t.Size()
	if err != nil || w <= 0 || h <= 0 {
		w, h = 80, 24
	}
	if capProvider, ok := t.(CapabilityProvider); ok {
		initialCaps = capProvider.Capabilities()
	}

	initialTheme := opts.Theme
	if opts.AutoTheme && initialCaps.HasBackground {
		if initialCaps.BackgroundIsDark {
			initialTheme = opts.DarkTheme
		} else {
			initialTheme = opts.LightTheme
		}
	}

	ctx, cancel := context.WithCancel(context.Background())

	e := &Root{
		opts:          opts,
		term:          t,
		width:         w,
		height:        h,
		theme:         initialTheme,
		manualTheme:   opts.HasTheme && !opts.AutoTheme,
		caps:          initialCaps,
		windowFocused: true,
		winState: appliedWindowState{
			title:        opts.Title,
			hasTitle:     opts.Title != "",
			inline:       opts.Inline,
			mouse:        opts.Mouse,
			bracketPaste: !opts.DisableBracketPaste,
			kittyFlags:   defaultKittyKeyboardFlags,
		},
		events:             newEventQueue(),
		execCh:             make(chan execRequest, 4),
		wakeCh:             make(chan struct{}, 1),
		quitCh:             make(chan struct{}),
		baseCtx:            ctx,
		cancel:             cancel,
		runDone:            make(chan struct{}),
		workerGrace:        defaultWorkerGrace,
		flushGrace:         defaultFlushGrace,
		unmountGrace:       defaultUnmountGrace,
		emergencyGrace:     defaultEmergencyGrace,
		inputStallPatience: defaultInputStallPatience,
	}
	if opts.Clock != nil {
		e.clock = opts.Clock
	} else {
		e.clock = &engineRealClock{engine: e}
	}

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
	return ThemeContext.Provider(th, el)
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
		e.abortStart()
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
	if !e.loopActive.Load() {
		e.mu.Lock()
		already := e.tornDown
		e.tornDown = true
		e.mu.Unlock()
		if !already {
			e.cancel()
			e.workerMu.Lock()
			e.workersClosed = true
			e.workerMu.Unlock()
			waitBounded(e.workerGrace, e.workerWG.Wait)
			waitBounded(e.unmountGrace, e.reconciler.Unmount)
		}
		return
	}
	// The loop goroutine runs the cleanups and restores the terminal; wait for it
	// unless it is the one asking, which tears down as soon as it returns.
	if currentGoroutineID() != e.loopGID.Load() {
		timer := time.NewTimer(e.emergencyGrace + e.unmountGrace)
		defer timer.Stop()
		select {
		case <-e.runDone:
		case <-timer.C:
		}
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
	if e.theme == th && e.manualTheme {
		e.mu.Unlock()
		return
	}
	e.theme = th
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
	if cp, ok := e.term.(CapabilityProvider); ok {
		return cp.Capabilities()
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.caps
}

// SetTitle updates the host terminal window title immediately.
func (e *Root) SetTitle(title string) {
	e.mu.Lock()
	e.winState.title = title
	e.winState.hasTitle = true
	e.mu.Unlock()
	if e.lockTermWrite() {
		_ = e.term.SetTitle(title)
		e.termWriteMu.Unlock()
	}
}

// PrintAbove inserts unmanaged scrollback lines directly above the live inline UI block.
// On the alternate screen, PrintAbove is a safe no-op.
func (e *Root) PrintAbove(lines ...string) {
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

// PrintfAbove formats a line and inserts it above the live inline UI block via [Root.PrintAbove].
func (e *Root) PrintfAbove(format string, args ...any) {
	e.PrintAbove(fmt.Sprintf(format, args...))
}

// Suspend hands control back to the parent shell via POSIX job control (Ctrl+Z / SIGTSTP) and
// automatically restores raw rendering and invokes [UseResume] callbacks on `fg` (SIGCONT).
func (e *Root) Suspend() error {
	sc, ok := e.term.(SuspendController)
	if !ok {
		return nil
	}
	e.waitFlusherIdle()
	if e.lockTermWrite() {
		_ = e.renderer.clearGraphics(e.term)
		e.resetWindowOverridesLocked()
		e.termWriteMu.Unlock()
	}
	return sc.SuspendProcess()
}

// ReleaseTerminal temporarily parks Matrix's input reader and flusher, clears graphics/window
// overrides, and restores normal cooked terminal modes so external interactive commands can run.
func (e *Root) ReleaseTerminal() error {
	e.mu.Lock()
	if e.terminalReleased {
		e.mu.Unlock()
		return nil
	}
	e.terminalReleased = true
	e.mu.Unlock()

	e.waitFlusherIdle()
	if ip, ok := e.term.(InputPauser); ok {
		ip.PauseInput()
	}
	var err error
	if e.lockTermWrite() {
		_ = e.renderer.clearGraphics(e.term)
		e.resetWindowOverridesLocked()
		err = e.term.Restore()
		e.termWriteMu.Unlock()
	}
	return err
}

// RestoreTerminal re-enters raw terminal mode after [Root.ReleaseTerminal], refreshes viewport
// dimensions, reapplies declarative [Window] state, forces a clean full redraw, and notifies [UseResume].
func (e *Root) RestoreTerminal() error {
	e.mu.Lock()
	if !e.terminalReleased {
		e.mu.Unlock()
		return nil
	}
	e.terminalReleased = false
	e.mu.Unlock()

	var err error
	if e.lockTermWrite() {
		err = e.term.EnterRaw()
		e.termWriteMu.Unlock()
	}
	if ip, ok := e.term.(InputPauser); ok {
		ip.ResumeInput()
	}
	if err != nil {
		return err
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
		mouse:        e.opts.Mouse,
		bracketPaste: !e.opts.DisableBracketPaste,
		kittyFlags:   defaultKittyKeyboardFlags,
	}
	e.forceFull = true
	e.needFrame = true
	e.mu.Unlock()

	e.syncWindows()
	if e.loopActive.Load() {
		e.events.push(ResizeEvent{Width: w, Height: h, Resumed: true})
	} else {
		e.handleEvent(ResizeEvent{Width: w, Height: h, Resumed: true})
	}
	e.wake()
	return nil
}

// Exec suspends the TUI via [Root.ReleaseTerminal], attaches the active TTY to cmd's nil standard
// streams, executes cmd.Run(), restores the TUI via [Root.RestoreTerminal], and calls fn(err) if non-nil.
func (e *Root) Exec(cmd *exec.Cmd, fn func(error)) error {
	if cmd == nil {
		return nil
	}
	if e.loopActive.Load() && currentGoroutineID() != e.loopGID.Load() {
		req := execRequest{cmd: cmd, fn: fn, done: make(chan error, 1)}
		select {
		case e.execCh <- req:
			e.wake()
		case <-e.quitCh:
			return nil
		}
		select {
		case err := <-req.done:
			return err
		case <-e.quitCh:
			return nil
		}
	}
	return e.runExecImmediate(cmd, fn)
}

func (e *Root) runExecImmediate(cmd *exec.Cmd, fn func(error)) error {
	if err := e.ReleaseTerminal(); err != nil {
		if fn != nil {
			fn(err)
		}
		return err
	}
	var ttyIn, ttyOut *os.File
	if fp, ok := e.term.(TTYFilesProvider); ok {
		ttyIn, ttyOut = fp.TTYFiles()
	}
	if cmd.Stdin == nil {
		if ttyIn != nil {
			cmd.Stdin = ttyIn
		} else {
			cmd.Stdin = os.Stdin
		}
	}
	if cmd.Stdout == nil {
		if ttyOut != nil {
			cmd.Stdout = ttyOut
		} else {
			cmd.Stdout = os.Stdout
		}
	}
	if cmd.Stderr == nil {
		if ttyOut != nil {
			cmd.Stderr = ttyOut
		} else {
			cmd.Stderr = os.Stderr
		}
	}
	runErr := cmd.Run()
	restoreErr := e.RestoreTerminal()
	finalErr := runErr
	if finalErr == nil {
		finalErr = restoreErr
	}
	if fn != nil {
		e.reconciler.RunWithUrgentLane(func() {
			fn(finalErr)
		})
	}
	return finalErr
}

// LastFrameStats returns a thread-safe snapshot of the most recently completed frame's [FrameStats].
func (e *Root) LastFrameStats() FrameStats {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.lastStats
}

func (e *Root) setWindowFocused(focused bool) {
	e.mu.Lock()
	if e.windowFocused == focused {
		e.mu.Unlock()
		return
	}
	e.windowFocused = focused
	subs := slices.Clone(e.winFocusSubs)
	e.mu.Unlock()
	for _, s := range subs {
		s.fn(focused)
	}
}

func (e *Root) subscribeWindowFocus(fn func(bool)) Cleanup {
	id := e.subSeq.Add(1)
	e.mu.Lock()
	e.winFocusSubs = append(e.winFocusSubs, winFocusSub{id: id, fn: fn})
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		for i, s := range e.winFocusSubs {
			if s.id == id {
				e.winFocusSubs = slices.Delete(e.winFocusSubs, i, i+1)
				return
			}
		}
	}
}

func (e *Root) registerBeforeQuit(guard func() bool) Cleanup {
	id := e.subSeq.Add(1)
	e.mu.Lock()
	e.quitGuards = append(e.quitGuards, quitGuardSub{id: id, fn: guard})
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		for i, g := range e.quitGuards {
			if g.id == id {
				e.quitGuards = slices.Delete(e.quitGuards, i, i+1)
				return
			}
		}
	}
}

func (e *Root) subscribeResume(fn func()) Cleanup {
	id := e.subSeq.Add(1)
	e.mu.Lock()
	e.resumeSubs = append(e.resumeSubs, resumeSub{id: id, fn: fn})
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		for i, s := range e.resumeSubs {
			if s.id == id {
				e.resumeSubs = slices.Delete(e.resumeSubs, i, i+1)
				return
			}
		}
	}
}

func (e *Root) subscribeClipboard(fn func(text string, primary bool)) Cleanup {
	id := e.subSeq.Add(1)
	e.mu.Lock()
	e.clipboardSubs = append(e.clipboardSubs, clipboardSub{id: id, fn: fn})
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		for i, s := range e.clipboardSubs {
			if s.id == id {
				e.clipboardSubs = slices.Delete(e.clipboardSubs, i, i+1)
				return
			}
		}
	}
}

func (e *Root) deliverClipboard(text string, primary bool) {
	e.queryPending.Store(false)
	e.mu.Lock()
	if primary {
		e.lastPrimary = text
		e.hasPrimary = true
	} else {
		e.lastClipboard = text
		e.hasClipboard = true
	}
	subs := slices.Clone(e.clipboardSubs)
	e.mu.Unlock()
	for _, s := range subs {
		s.fn(text, primary)
	}
}

func (e *Root) copyClipboard(text string, primary bool) {
	e.mu.Lock()
	if primary {
		e.lastPrimary = text
		e.hasPrimary = true
	} else {
		e.lastClipboard = text
		e.hasClipboard = true
	}
	subs := slices.Clone(e.clipboardSubs)
	e.mu.Unlock()

	if e.lockTermWrite() {
		if primary {
			if pc, ok := e.term.(PrimaryClipboardCopier); ok {
				_ = pc.CopyPrimaryClipboard(text)
			} else if e.Capabilities().OSC52 {
				_, _ = io.WriteString(e.term, formatOSC52Selection("p", text))
			}
		} else {
			_ = e.term.CopyClipboard(text)
		}
		e.termWriteMu.Unlock()
	}

	for _, s := range subs {
		s.fn(text, primary)
	}
}

func (e *Root) requestClipboardRead(primary bool) {
	caps := e.Capabilities()
	if !caps.OSC52 || caps.NoInput {
		if txt, ok := e.readClipboard(primary); ok {
			e.deliverClipboard(txt, primary)
		}
		return
	}
	e.queryPending.Store(true)
	if e.lockTermWrite() {
		_, _ = io.WriteString(e.term, formatOSC52Query(primary))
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
	id := e.subSeq.Add(1)
	e.mu.Lock()
	wasEmpty := len(e.frameSubs) == 0
	if wasEmpty && e.clock != nil {
		e.lastHeadlessFrame = e.clock.Now()
	}
	e.frameSubs = append(e.frameSubs, frameSub{id: id, fn: fn})
	e.hasFrameSubs.Store(true)
	e.mu.Unlock()
	if wasEmpty {
		e.wake()
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			e.mu.Lock()
			for i, s := range e.frameSubs {
				if s.id == id {
					e.frameSubs = slices.Delete(e.frameSubs, i, i+1)
					break
				}
			}
			active := len(e.frameSubs) > 0
			e.hasFrameSubs.Store(active)
			if !active {
				e.frameClockActive = false
				e.lastHeadlessFrame = time.Time{}
			}
			e.mu.Unlock()
		})
	}
}

func (e *Root) subscribeWindowSize(fn func(Rect)) Cleanup {
	id := e.subSeq.Add(1)
	e.mu.Lock()
	e.sizeSubs = append(e.sizeSubs, sizeSub{id: id, fn: fn})
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		for i, s := range e.sizeSubs {
			if s.id == id {
				e.sizeSubs = slices.Delete(e.sizeSubs, i, i+1)
				return
			}
		}
	}
}

func (e *Root) registerFocus(id string, autoFocus bool) (bool, func(), Cleanup) {
	focused := e.focus.Register(id, autoFocus)
	focusFn := func() { e.SetFocus(id) }
	unreg := func() { e.focus.Unregister(id) }
	return focused, focusFn, unreg
}

func (e *Root) subscribeFocus(fn func(activeID string)) Cleanup {
	return e.focus.Subscribe(fn)
}

func (e *Root) subscribeKey(fn func(*KeyEvent)) Cleanup {
	id := e.subSeq.Add(1)
	e.mu.Lock()
	e.keySubs = append(e.keySubs, keySub{id: id, fn: fn})
	e.mu.Unlock()
	return func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		for i, s := range e.keySubs {
			if s.id == id {
				e.keySubs = slices.Delete(e.keySubs, i, i+1)
				return
			}
		}
	}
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
		merged, cancel := context.WithCancel(e.baseCtx)
		defer cancel()
		if ctx != nil {
			stop := context.AfterFunc(ctx, cancel)
			defer stop()
		}
		fn(merged)
	}()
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
	guards := slices.Clone(e.quitGuards)
	e.mu.Unlock()
	for i := len(guards) - 1; i >= 0; i-- {
		if !guards[i].fn() {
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
		if wp.Keyboard.Set {
			st.kittyFlags = kittyFlagsForEnhancements(wp.Keyboard)
		}
	}
	return st
}

func (e *Root) syncWindows() (screenSwitched bool) {
	next := e.computeWindowState()

	e.mu.Lock()
	prev := e.winState
	if next == prev {
		e.mu.Unlock()
		return false
	}
	e.winState = next
	w, h := e.width, e.height
	released := e.terminalReleased
	e.mu.Unlock()

	if released {
		return false
	}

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
		if mm, ok := e.term.(MouseModeController); ok {
			if e.lockTermWrite() {
				mm.SetMouseMode(next.mouse)
				e.termWriteMu.Unlock()
			}
		}
	}
	if next.bracketPaste != prev.bracketPaste {
		if bp, ok := e.term.(BracketedPasteController); ok {
			if e.lockTermWrite() {
				bp.SetBracketedPaste(next.bracketPaste)
				e.termWriteMu.Unlock()
			}
		}
	}
	if next.kittyFlags != prev.kittyFlags {
		if kk, ok := e.term.(KittyKeyboardController); ok {
			if e.lockTermWrite() {
				kk.SetKittyKeyboardFlags(next.kittyFlags)
				e.termWriteMu.Unlock()
			}
		}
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
	e.mu.Unlock()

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
	if len(oscOut) > 0 {
		_, _ = e.term.Write(oscOut)
	}
}
