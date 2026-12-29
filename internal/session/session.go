package session

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Session error values. Callers can override public equivalents via [Config].
var (
	ErrNoClipboard = errors.New("matrix: terminal has no clipboard access")
	ErrEnded       = errors.New("matrix: the program has ended")
	ErrLent        = errors.New("matrix: another program has the terminal")
	ErrNotRunning  = errors.New("matrix: the program is not running")
	ErrStalled     = errors.New("matrix: the terminal takes no output")
	ErrPlain       = errors.New("matrix: the terminal takes no escape sequences")
	ErrNoAnswer    = errors.New("matrix: the terminal does not answer")

	errStarted = errors.New("matrix: the program has run already")
)

const (
	flushGrace = 500 * time.Millisecond // Timeout for output writes during shutdown.
	drainGrace = 100 * time.Millisecond // Timeout for draining in-flight query replies before handoff or close.
	drainAge   = 2 * time.Second        // Maximum query age considered worth draining.
)

// Config configures a [Session]. The zero value provides defaults for all fields.
type Config struct {
	Size         style.Size    // Initial size before the terminal reports one; empty defaults to 80x24.
	Env          []string      // Environment variables for detection; nil uses the process environment.
	Caps         *Caps         // Explicit capabilities; nil enables automatic detection and probing.
	Profile      Profile       // Explicit color profile override; ProfileAuto uses detected profile.
	ProbeTimeout time.Duration // Capability probe timeout; zero uses DefaultProbeTimeout, negative disables probing.
	Modes        Modes         // Initial terminal modes. Only Config.Modes may set FeatureSignals in Without.

	// HandOver returns escape sequences to clear the screen for shell handoff
	// (deleting images, resetting cursor state, and advancing past inline output).
	// It may be called from another goroutine during forced teardown and must not
	// block waiting on the program. It may be nil.
	HandOver func() []byte

	Signaled    error // Error returned by terminal Read after a termination signal (e.g., app.ErrInputSignaled).
	NoClipboard error // Error returned instead of [ErrNoClipboard].
}

// Session manages a single program's lifecycle and I/O on a [Terminal].
//
// Lock acquisition order: output lock (s.lock), then s.mu. Never acquire
// another lock while holding s.mu.
type Session struct {
	cfg   Config
	term  Terminal
	dev   *device // Non-nil when term is backed by this package's device.
	token string  // OSC 7577 signing token, or "".

	// Optional capabilities implemented directly by term.
	ownCaps   func() Caps
	applyCaps func(Caps)
	setModes  func(Modes)
	releaser  releaser
	events    eventReader
	clipboard clipboardAccess

	profile Profile // Color profile detected from the environment.

	output    chan struct{} // Buffered (1); semaphore serializing terminal writes.
	stalled   chan struct{} // Closed once stalled output is abandoned.
	quit      chan struct{} // Closed by Quit.
	inputDone chan struct{} // Closed when the delivery goroutine exits.
	inputStop chan struct{} // Closed to stop the input goroutines.

	stallOnce, quitOnce, closeOnce, restoreOnce sync.Once

	resumed    chan struct{}  // Buffered (1); triggers a resumed resize event.
	suspend    chan struct{}  // Buffered (1); triggers a SuspendAsked message.
	interrupts chan os.Signal // Absorbs terminal interrupt signals while released.

	modes tracker // Mode tracker for terminals without SetModes; guarded by the output lock.

	mu       sync.Mutex
	caps     Caps // Capabilities when term does not manage them itself.
	want     Modes
	started  bool
	raw      bool // True while the terminal is in raw mode.
	lent     bool // True while released to another process via Release.
	away     bool // True while handed over to the shell (suspend or teardown).
	stale    bool // True after regaining the terminal until Resumed is called.
	closed   bool
	size     style.Size // Effective terminal size.
	reported style.Size // Last size reported by the terminal.
	window   Window
	shown    windowState
	pointer  style.MouseShape
	prober   *prober // Lazily created on Probe or incoming capability replies.
	probing  bool
	asked    bool // True once Probe finishes and window updates may be sent.
	learned  bool // True when prober has unapplied capability updates.
	queries  []*query
	kept     [2]*string // Cached clipboard [0] and primary selection [1] values.
}

// New creates a [Session] on t, or opens the controlling terminal when t is nil.
// It performs no terminal I/O.
//
// Callers instantiate it with public capability and mode types:
//
//	New[Capabilities, Modes](t, config)
func New[C CapsShape[P], M ModesShape[S, Ms, K, F], P, S, Ms, K, F ~uint8](t Terminal, cfg Config) (*Session, error) {
	s := newSession(cfg)
	if t == nil {
		dev, err := openDevice(s.cfg.Signaled)
		if err != nil {
			return nil, err
		}
		s.useDevice(dev)
		s.init()
		return s, nil
	}
	if own, ok := t.(interface{ base() *device }); ok {
		s.useDevice(own.base())
		s.init()
		return s, nil
	}
	s.useTerminal(t)
	if n, ok := t.(interface {
		Capabilities() C
		ApplyCapabilities(C)
	}); ok {
		s.ownCaps = func() Caps { return CapsOf(n.Capabilities()) }
		s.applyCaps = func(caps Caps) { n.ApplyCapabilities(CapsAs[C](caps)) }
	}
	if m, ok := t.(interface{ SetModes(M) }); ok {
		s.setModes = func(modes Modes) { m.SetModes(ModesAs[M](modes)) }
	}
	s.init()
	return s, nil
}

func newSession(cfg Config) *Session {
	if cfg.ProbeTimeout == 0 {
		cfg.ProbeTimeout = DefaultProbeTimeout
	}
	if cfg.Signaled == nil {
		cfg.Signaled = errors.New("matrix: input ended by a termination signal")
	}
	if cfg.NoClipboard == nil {
		cfg.NoClipboard = ErrNoClipboard
	}
	return &Session{
		cfg:        cfg,
		token:      lookup(cfg.Env)(tokenEnv),
		profile:    Detect(cfg.Env).ColorProfile,
		output:     make(chan struct{}, 1),
		stalled:    make(chan struct{}),
		quit:       make(chan struct{}),
		inputDone:  make(chan struct{}),
		inputStop:  make(chan struct{}),
		resumed:    make(chan struct{}, 1),
		suspend:    make(chan struct{}, 1),
		interrupts: make(chan os.Signal, 1),
	}
}

func (s *Session) useDevice(d *device) {
	s.useTerminal(d)
	s.dev = d
	s.ownCaps, s.applyCaps, s.setModes = d.capabilities, d.apply, d.setModes
}

func (s *Session) useTerminal(t Terminal) {
	s.term = t
	s.releaser, _ = t.(releaser)
	s.events, _ = t.(eventReader)
	s.clipboard, _ = t.(clipboardAccess)
}

// init initializes size, capabilities, and modes from cfg and term.
func (s *Session) init() {
	s.size = s.cfg.Size
	if s.size.Empty() {
		s.size = style.Size{W: 80, H: 24}
	}
	if size, err := s.term.Size(); err == nil {
		s.fit(size)
	}

	switch {
	case s.cfg.Caps != nil:
		s.commit(*s.cfg.Caps)
	case s.ownCaps == nil:
		s.commit(Detect(s.cfg.Env))
	case s.cfg.Env != nil:
		caps, own := Detect(s.cfg.Env), s.ownCaps()
		// Preserve device-level properties that environment variables cannot determine.
		caps.NoInput, caps.Name, caps.Cell = own.NoInput, own.Name, own.Cell
		s.commit(caps)
	case s.cfg.Profile != ProfileAuto:
		s.commit(s.ownCaps())
	}
	s.setWanted(s.cfg.Modes)
	if s.dev != nil {
		s.dev.session.Store(s)
	}
}

// Caps returns the terminal's effective capabilities.
func (s *Session) Caps() Caps {
	var caps Caps
	if s.ownCaps != nil {
		caps = s.ownCaps()
	} else {
		s.mu.Lock()
		caps = s.caps
		s.mu.Unlock()
	}
	return s.fix(caps)
}

// ShownCaps returns the terminal's capabilities with configured window foreground and background colors applied.
func (s *Session) ShownCaps() Caps {
	caps := s.Caps()
	s.mu.Lock()
	window := s.window
	s.mu.Unlock()
	if hexOf(window.FG) != "" {
		caps.Foreground = window.FG
	}
	if hexOf(window.BG) != "" {
		caps.Background, caps.Scheme = window.BG, schemeOf(window.BG)
	}
	return caps
}

// fix applies configured or fallback color profile overrides and normalizes caps.
func (s *Session) fix(caps Caps) Caps {
	if s.cfg.Profile != ProfileAuto {
		caps.ColorProfile = s.cfg.Profile
	} else if caps.ColorProfile == ProfileAuto {
		caps.ColorProfile = s.profile
	}
	return caps.normal()
}

// commit stores caps and updates active terminal modes to match.
// The caller must hold the output lock (or be in New).
func (s *Session) commit(caps Caps) {
	caps = s.fix(caps)
	if s.applyCaps != nil {
		s.applyCaps(caps)
	} else {
		s.mu.Lock()
		s.caps = caps
		s.mu.Unlock()
	}
	s.syncModes()
}

// syncModes writes pending mode escape sequences for terminals without SetModes. The caller must hold the output lock.
func (s *Session) syncModes() {
	if s.setModes != nil {
		return
	}
	if seq := s.modes.sync(s.Caps()); seq != "" {
		_, _ = io.WriteString(s.term, seq)
	}
}

// Size returns the current terminal dimensions in cells.
func (s *Session) Size() style.Size {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.size
}

// SetSize overrides the session size until the terminal reports a different size.
func (s *Session) SetSize(size style.Size) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !size.Empty() {
		s.size = size
	}
}

// fit records a non-empty terminal-reported size if it changed and returns the effective size.
func (s *Session) fit(size style.Size) style.Size {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !size.Empty() && size != s.reported {
		s.size, s.reported = size, size
	}
	return s.size
}

// Modes returns the currently resolved terminal modes.
func (s *Session) Modes() Modes {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.want
}

// SetModes updates the desired terminal modes, applying them immediately if
// running or when [Session.Start] enters raw mode. Unset fields follow
// [Modes.Resolve]. Clear any active graphics before switching screen buffers.
func (s *Session) SetModes(m Modes) {
	if !s.lock() {
		return
	}
	defer s.unlock()
	s.setWanted(m)
	s.syncModes()
}

func (s *Session) setWanted(m Modes) {
	m = m.Resolve()
	m.Without = m.Without&^FeatureSignals | s.cfg.Modes.Without&FeatureSignals
	s.mu.Lock()
	s.want = m
	s.mu.Unlock()
	if s.setModes != nil {
		s.setModes(m)
	} else {
		s.modes.want = m
	}
}

// ReportsRelease reports whether the terminal emits release events for key.
func (s *Session) ReportsRelease(key event.Key) bool {
	return s.Modes().reportsRelease(s.Caps(), key)
}

// Start enters raw mode and begins reading terminal input, passing each [Message]
// sequentially to deliver in arrival order. A session can be started only once.
func (s *Session) Start(deliver func(Message)) error {
	s.mu.Lock()
	if s.started || s.closed {
		s.mu.Unlock()
		return errStarted
	}
	s.started = true
	lent := s.lent
	s.mu.Unlock()
	if !lent {
		if err := s.enter(); err != nil {
			return err
		}
	}
	s.read(deliver)
	return nil
}

// enter switches the terminal into raw mode and emits initial mode sequences.
func (s *Session) enter() error {
	if !s.lock() {
		return ErrStalled
	}
	defer s.unlock()
	if err := s.term.EnterRaw(); err != nil {
		return err
	}
	s.modes.raw = true
	s.syncModes()
	s.mu.Lock()
	s.raw = true
	s.mu.Unlock()
	return nil
}

// restore resets terminal modes and leaves raw mode.
func (s *Session) restore() error {
	s.mu.Lock()
	raw := s.raw
	s.raw = false
	s.mu.Unlock()
	if !raw {
		return nil
	}
	if s.setModes == nil {
		s.finish(leaveGrace, func() string {
			s.modes.raw = false
			return s.modes.sync(s.Caps())
		})
	}
	return s.term.Restore()
}

// Probe queries the terminal for capabilities and applies the results once all
// replies arrive or the timeout expires. Afterward, it applies pending window
// properties (deferred so window color changes do not skew color queries).
func (s *Session) Probe() {
	defer func() {
		s.mu.Lock()
		s.asked = true
		s.mu.Unlock()
		s.showWindow()
	}()
	if s.cfg.Caps != nil || s.cfg.ProbeTimeout < 0 {
		return
	}
	caps := s.Caps()
	seq := probeSequence(caps)
	if seq == "" {
		return
	}
	s.mu.Lock()
	s.prober, s.probing = newProber(caps), true
	s.mu.Unlock()
	q, err := s.ask(askProbe, seq)
	if err == nil {
		timeout := time.NewTimer(s.cfg.ProbeTimeout)
		defer timeout.Stop()
		select {
		case <-q.over:
		case <-timeout.C:
		case <-s.inputDone:
		case <-s.quit:
		}
	}
	s.mu.Lock()
	s.probing = false
	s.mu.Unlock()
	s.Adopt()
}

// Adopt applies any capabilities discovered since the last call and returns the
// updated [Caps]. Call it upon receiving a [CapsFound] message.
func (s *Session) Adopt() Caps {
	if !s.lock() {
		return s.Caps()
	}
	defer s.unlock()
	s.mu.Lock()
	learned := s.learned
	s.learned = false
	var caps Caps
	var measured bool
	if learned {
		caps, measured = s.prober.result(), s.prober.hasCell
		s.prober.hasCell = false
	}
	s.mu.Unlock()
	if !learned {
		return s.Caps()
	}
	if !measured {
		caps.Cell = s.Caps().Cell // Keep cell size updated by ioctl/resize if not re-probed.
	}
	if s.cfg.Caps != nil {
		// Caller supplied explicit capabilities; only update dynamically reported colors and scheme.
		given := *s.cfg.Caps
		given.Foreground, given.Background, given.Scheme = caps.Foreground, caps.Background, caps.Scheme
		caps = given
	}
	s.commit(caps)
	return s.Caps()
}

// lock acquires the output semaphore, returning false if output was abandoned or timed out during shutdown.
func (s *Session) lock() bool {
	select {
	case s.output <- struct{}{}:
		return s.usable()
	default:
	}
	select {
	case s.output <- struct{}{}:
		return s.usable()
	case <-s.stalled:
		return false
	case <-s.quit:
	case <-s.inputDone:
	}
	timeout := time.NewTimer(flushGrace)
	defer timeout.Stop()
	select {
	case s.output <- struct{}{}:
		return s.usable()
	case <-s.stalled:
	case <-timeout.C:
	}
	return false
}

// usable verifies output has not been abandoned, releasing the lock and returning false if it has.
func (s *Session) usable() bool {
	select {
	case <-s.stalled:
		s.unlock()
		return false
	default:
		return true
	}
}

func (s *Session) unlock() { <-s.output }

// finish acquires the output lock (ignoring stalled), calls seq, and writes the
// result within grace. It reports whether the write completed before grace elapsed.
func (s *Session) finish(grace time.Duration, seq func() string) bool {
	var late atomic.Bool
	written := within(grace, func() {
		s.output <- struct{}{}
		defer s.unlock()
		if late.Load() {
			return
		}
		if text := seq(); text != "" {
			_, _ = io.WriteString(s.term, text)
		}
	})
	late.Store(!written)
	return written
}

func (s *Session) giveUp() { s.stallOnce.Do(func() { close(s.stalled) }) }

// unavailable returns an error if the session cannot currently write, or nil. The caller must hold mu.
func (s *Session) unavailable() error {
	select {
	case <-s.quit:
		return ErrEnded
	default:
	}
	switch {
	case s.closed:
		return ErrEnded
	case s.lent || s.away:
		return ErrLent
	}
	return nil
}

func (s *Session) checkAvailable() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.unavailable()
}

// say writes an out-of-band escape sequence returned by seq under the output lock.
func (s *Session) say(seq func(caps Caps) (string, error)) error {
	// Fast path: avoid waiting on a blocked output lock if already unavailable.
	if err := s.checkAvailable(); err != nil {
		return err
	}
	if !s.lock() {
		return ErrStalled
	}
	defer s.unlock()
	if err := s.checkAvailable(); err != nil {
		return err
	}
	caps := s.Caps()
	if caps.plain() {
		return ErrPlain
	}
	text, err := seq(caps)
	if err != nil || text == "" {
		return err
	}
	return s.write([]byte(text))
}

// write writes all of p to the terminal. The caller must hold the output lock.
func (s *Session) write(p []byte) error {
	n, err := s.term.Write(p)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	return err
}

// WriteFrame writes rendered frame bytes p to the terminal. While the terminal
// is released, suspended, or awaiting [Session.Resumed], p is silently dropped
// because its diff targets a stale screen. A non-nil error indicates the terminal
// is closed or stalled.
func (s *Session) WriteFrame(p []byte) error {
	if len(p) == 0 {
		return nil
	}
	if !s.lock() {
		return ErrStalled
	}
	defer s.unlock()
	s.mu.Lock()
	drop := !s.raw || s.lent || s.away || s.stale || s.closed
	s.mu.Unlock()
	if drop {
		return nil
	}
	return s.write(p)
}

// SetWindow updates the desired terminal window properties. Changes are deferred
// until [Session.Probe] completes. Zero fields reset their corresponding properties.
func (s *Session) SetWindow(w Window) {
	s.mu.Lock()
	s.window = w
	s.mu.Unlock()
	s.showWindow()
}

// showWindow emits sequences to sync the terminal window with s.window if active.
func (s *Session) showWindow() {
	_ = s.say(func(Caps) (string, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if !s.asked || !s.raw || s.stale {
			return "", nil
		}
		next := s.window.state()
		seq := s.shown.change(next, s.token)
		s.shown = next
		return seq, nil
	})
}

// SetPointer changes the mouse cursor shape if supported. [style.MouseShapeAuto] restores the terminal's default cursor.
func (s *Session) SetPointer(shape style.MouseShape) {
	s.mu.Lock()
	same := shape == s.pointer
	s.mu.Unlock()
	if same || !s.Caps().MouseShapes {
		return
	}
	_ = s.say(func(caps Caps) (string, error) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.pointer = shape
		return pointerSequence(shape, caps), nil
	})
}

// Bell emits an ASCII bell character.
func (s *Session) Bell() {
	_ = s.say(func(Caps) (string, error) { return "\a", nil })
}

// Notify sends a desktop notification using the terminal's supported protocol.
func (s *Session) Notify(n Notification) {
	_ = s.say(func(caps Caps) (string, error) { return n.sequence(caps), nil })
}

// takeOff returns sequences resetting all modified window properties and pointer
// shape except the title, which shells reset on prompt. The caller must hold mu.
func (s *Session) takeOff(caps Caps) string {
	was, pointer := s.shown, s.pointer
	s.shown, s.pointer = windowState{}, style.MouseShapeAuto
	if caps.plain() {
		return ""
	}
	seq := was.change(windowState{title: was.title}, s.token)
	if pointer != style.MouseShapeAuto {
		seq += pointerSequence(style.MouseShapeAuto, caps)
	}
	return seq
}

// Quit signals that the program is shutting down. New queries and out-of-band
// writes fail with [ErrEnded], and output lock waits become bounded, while
// [Session.WriteFrame] can still flush final frames.
func (s *Session) Quit() { s.quitOnce.Do(func() { close(s.quit) }) }

// Close shuts down the session: it drains pending queries, writes any bytes
// returned by clear, resets window properties, restores terminal modes, and
// closes the terminal. clear behaves like [Config.HandOver], may be nil, and is
// called at most once before Close returns.
//
// Close always returns within a bounded timeout and restores the terminal even
// if output is stalled.
func (s *Session) Close(clear func() []byte) {
	s.Quit()
	s.closeOnce.Do(func() {
		s.drain()
		s.mu.Lock()
		s.closed = true
		here := s.raw && !s.lent && !s.away
		s.mu.Unlock()
		if here {
			caps := s.Caps()
			seq := bytesOf(clear)
			if !s.finish(flushGrace, func() string {
				s.mu.Lock()
				defer s.mu.Unlock()
				return seq + s.takeOff(caps)
			}) {
				s.giveUp()
			}
		}
	})
	s.giveBack()
}

// Abandon forces immediate teardown from another goroutine when the program is
// unresponsive. It skips waiting on normal output or a blocked [Session.Close],
// writes [Config.HandOver] if possible, and restores the terminal.
func (s *Session) Abandon() {
	s.Quit()
	s.giveUp()
	caps := s.Caps()
	s.mu.Lock()
	here := s.raw && !s.lent && !s.away
	s.closed = true
	s.mu.Unlock()
	if here {
		seq := bytesOf(s.cfg.HandOver)
		s.finish(leaveGrace, func() string {
			s.mu.Lock()
			defer s.mu.Unlock()
			return seq + s.takeOff(caps)
		})
	}
	s.giveBack()
}

// giveBack stops input goroutines, restores the terminal, and closes it once.
func (s *Session) giveBack() {
	s.restoreOnce.Do(func() {
		close(s.inputStop)
		// Bound Restore in case a custom Terminal blocks on writes.
		within(flushGrace, func() { _ = s.restore() })
		signal.Stop(s.interrupts)
		within(2*flushGrace, func() { _ = s.term.Close() })
	})
}

func bytesOf(clear func() []byte) string {
	if clear == nil {
		return ""
	}
	return string(clear())
}
