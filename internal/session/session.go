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

// Errors of a session. Where the public API has one of its own, [Config] can name it.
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
	flushGrace = 500 * time.Millisecond // How long output may take once the program is about to end.
	drainGrace = 100 * time.Millisecond // How long to wait for answers before nobody reads them any more.
	// drainAge is how old a question can be for its answer to be waited for. The terminal ignores one that is older.
	drainAge = 2 * time.Second
)

// Config is how a session is set up. The zero value has a default for everything.
type Config struct {
	Size         style.Size    // Size until the terminal tells one. Empty is 80 by 24.
	Env          []string      // Environment to learn about the terminal from. Nil is that of the process.
	Caps         *Caps         // What the terminal can do. Nil finds out.
	Profile      Profile       // Colors that it can show, whatever is found out.
	ProbeTimeout time.Duration // Time for it to answer. Zero is DefaultProbeTimeout, and negative does not ask.
	Modes        Modes         // Modes to start with. Of all, only these can have FeatureSignals in Without.

	// HandOver returns what takes the program off the screen for the shell to go on below: it deletes images, resets
	// the cursor and moves it past what is drawn inline. It is called by another goroutine when the program is stuck
	// and cannot do that itself, so it must not wait for the program. It may be nil.
	HandOver func() []byte

	Signaled    error // What the terminal's Read returns after a signal to end, app.ErrInputSignaled.
	NoClipboard error // What to return in place of ErrNoClipboard.
}

// Session is one program on one terminal.
//
// The output lock is taken before mu, and no other lock while mu is held.
type Session struct {
	cfg   Config
	term  Terminal
	dev   *device // The terminal, if it is one of this package.
	token string  // What to sign OSC 7577 with, or "".

	// What the terminal does by itself, or nil.
	ownCaps   func() Caps
	applyCaps func(Caps)
	setModes  func(Modes)
	releaser  releaser
	events    eventReader
	clipboard clipboardAccess

	profile Profile // Colors by the environment, in case that nothing else says.

	output    chan struct{} // Has a token in it while something is written.
	stalled   chan struct{} // Closed when the output is given up.
	quit      chan struct{} // Closed by Quit.
	inputDone chan struct{} // Closed when the input has ended.
	inputStop chan struct{} // Closed to end the goroutines for input.

	stallOnce, quitOnce, closeOnce, restoreOnce sync.Once

	resumed    chan struct{}  // Has a token in it if the terminal is to be reported as regained.
	suspend    chan struct{}  // Has a token in it if the program is asked to stop.
	interrupts chan os.Signal // Takes the signals of keys while another program has the terminal.

	modes tracker // For a terminal without modes of its own. It belongs to the output lock.

	mu       sync.Mutex
	caps     Caps // For a terminal that does not keep them itself.
	want     Modes
	started  bool
	raw      bool // The terminal is in raw mode.
	lent     bool // Another program has it, by Release.
	away     bool // The shell has it, or is about to.
	stale    bool // It is back, but shows none of what was drawn before.
	closed   bool
	size     style.Size // The size that counts.
	reported style.Size // The one that the terminal has told last.
	window   Window
	shown    windowState
	pointer  style.MouseShape
	prober   *prober // Nil until there is something to learn from the terminal.
	probing  bool
	asked    bool // Probe is over, so that the window can be changed.
	learned  bool // It has learned something that Adopt has yet to put into effect.
	queries  []*query
	kept     [2]*string // What was put on the clipboard and the selection last.
}

// New returns a session on t, or on the terminal that the process was started from if t is nil. It neither writes to
// the terminal nor reads from it.
//
// It is called as New[Capabilities, Modes](t, config).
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

// init sets what New can know about the terminal.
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
		// These no environment can tell.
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

// Caps returns what the terminal can do.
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

// ShownCaps returns what the terminal can do, with the colors that the window has in place of its own.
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

// fix returns caps with the colors that the terminal is to have.
func (s *Session) fix(caps Caps) Caps {
	if s.cfg.Profile != ProfileAuto {
		caps.ColorProfile = s.cfg.Profile
	} else if caps.ColorProfile == ProfileAuto {
		caps.ColorProfile = s.profile
	}
	return caps.normal()
}

// commit puts caps into effect. A terminal in raw mode gets the modes that it turns out to have. The caller holds the
// output lock, or is New.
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

// syncModes brings a terminal without modes of its own to those that it is to be in. The caller holds the output lock.
func (s *Session) syncModes() {
	if s.setModes != nil {
		return
	}
	if seq := s.modes.sync(s.Caps()); seq != "" {
		_, _ = io.WriteString(s.term, seq)
	}
}

// Size returns the size of the terminal in cells.
func (s *Session) Size() style.Size {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.size
}

// SetSize sets a size that did not come from the terminal. It holds until the terminal has a new one.
func (s *Session) SetSize(size style.Size) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !size.Empty() {
		s.size = size
	}
}

// fit returns the size that counts when the terminal reports size, which is empty if it cannot tell.
func (s *Session) fit(size style.Size) style.Size {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !size.Empty() && size != s.reported {
		s.size, s.reported = size, size
	}
	return s.size
}

// Modes returns the modes that were set last, with nothing left open.
func (s *Session) Modes() Modes {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.want
}

// SetModes has the terminal be in modes, now if the program runs and else once it does. What is not set in them is as
// [Modes.Resolve] says. A program that is about to change the screen takes its images off the old one first.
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

// ReportsRelease reports whether the terminal says when key comes up.
func (s *Session) ReportsRelease(key event.Key) bool {
	return s.Modes().reportsRelease(s.Caps(), key)
}

// Start takes the terminal and starts to read its input. What comes in is given to deliver one after the other, in the
// order in which it came. See [Message]. A session can be started only once.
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

// enter puts the terminal in raw mode and in its modes.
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

// restore takes the terminal out of its modes and out of raw mode.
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

// Probe asks the terminal what it can do, and puts that into effect. It returns when all is answered, or when the time
// for that is over. It also sets the window, which would otherwise change what the terminal says of its colors.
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

// Adopt puts into effect what the terminal has said about itself since the last call, and returns what it can do now.
// It is to be called for a message [CapsFound].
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
		caps.Cell = s.Caps().Cell // The system may have told another one meanwhile.
	}
	if s.cfg.Caps != nil {
		// These are given. Only the colors can still change.
		given := *s.cfg.Caps
		given.Foreground, given.Background, given.Scheme = caps.Foreground, caps.Background, caps.Scheme
		caps = given
	}
	s.commit(caps)
	return s.Caps()
}

// lock takes the output. It returns false if that is given up. While the program runs it waits for as long as it takes.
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

// usable gives the lock back if the output was given up meanwhile.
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

// finish writes what seq returns, as one of the last things. It calls seq with the output lock held, even if the output
// was given up, but waits no longer than grace for all of it, and reports whether that was enough.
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

// unavailable returns why nothing can be written now, or nil. The caller holds mu.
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

// say writes what seq returns, which it calls with the output lock held. It is for what is not part of a frame.
func (s *Session) say(seq func(caps Caps) (string, error)) error {
	// This first check is for not waiting in vain.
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

// write writes all of p. The caller holds the output lock.
func (s *Session) write(p []byte) error {
	n, err := s.term.Write(p)
	if err == nil && n < len(p) {
		err = io.ErrShortWrite
	}
	return err
}

// WriteFrame writes what changes the screen. While another program has the terminal, and after that until
// [Session.Resumed], it drops p: the screen is no longer what p was made for. An error means that the terminal is gone.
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

// SetWindow has the window be as w says, but not before [Session.Probe] is over. All of w counts: what is not set
// is taken back.
func (s *Session) SetWindow(w Window) {
	s.mu.Lock()
	s.window = w
	s.mu.Unlock()
	s.showWindow()
}

// showWindow brings the window to what was set last. If the terminal is not there now, [Session.Resumed] does that.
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

// SetPointer gives the mouse pointer a shape, if the terminal can do that. MouseShapeAuto is the terminal's own.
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

// Bell rings the bell.
func (s *Session) Bell() {
	_ = s.say(func(Caps) (string, error) { return "\a", nil })
}

// Notify shows a notification on the desktop, in the way that the terminal knows.
func (s *Session) Notify(n Notification) {
	_ = s.say(func(caps Caps) (string, error) { return n.sequence(caps), nil })
}

// takeOff returns what takes everything that was set about the window back, but for the title, which every shell sets
// anew. The caller holds mu.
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

// Quit says that the program is about to end. From then on nothing waits for the terminal for long, and nothing is
// asked of it any more. Frames are still written.
func (s *Session) Quit() { s.quitOnce.Do(func() { close(s.quit) }) }

// Close ends the session: it writes what clear returns, takes back what was set about the window, restores the terminal
// and closes it. clear returns what takes the program off the screen, as HandOver in [Config] does, and may be nil. It
// is called at most once, before Close returns.
//
// Close always returns after a moment, and the terminal is restored even if it takes no output.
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

// Abandon is Close for when the program is stuck, by a goroutine other than its own. It neither waits for the output
// nor for a Close that hangs.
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

// giveBack restores the terminal and closes it.
func (s *Session) giveBack() {
	s.restoreOnce.Do(func() {
		close(s.inputStop)
		// A terminal that is not of this package may write here, and wait for that.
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
