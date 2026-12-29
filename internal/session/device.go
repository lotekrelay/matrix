package session

import (
	"errors"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/tty"
	"github.com/lotekrelay/matrix/style"
)

const (
	leaveGrace = 250 * time.Millisecond // Timeout for writing cleanup sequences when leaving raw mode.
	stopGrace  = 500 * time.Millisecond // Grace period for the program to handle a suspend signal before forcing suspend.
	endGrace   = 3 * time.Second        // Grace period for the program to exit after a termination signal.
)

// device wraps [tty.Terminal] with terminal mode escape sequences and OS signal handling.
//
// Lock acquisition order: transMu, outMu, mu.
type device struct {
	tty       *tty.Terminal
	out       io.Writer
	signaled  error // Error returned by Read after a termination signal.
	noSignals atomic.Bool
	session   atomic.Pointer[Session] // Owning session, if managed by this package.

	resize    chan event.ResizeEvent // Buffered (1); coalesces unread resize events.
	continued chan struct{}          // Buffered (1); signaled after SIGCONT restores the terminal.
	done      chan struct{}          // Closed by Close.
	closeOnce sync.Once
	ended     atomic.Bool // True once a termination signal hands the terminal back to the shell.
	stopAsked atomic.Bool // True while a suspend signal is awaiting program action.

	transMu  sync.Mutex // Serializes raw-mode transitions and signal setup.
	signals  bool       // Protected by transMu.
	watching bool       // Protected by transMu; true once watch goroutine has started.
	mode     tty.Mode   // Protected by transMu; last OS mode applied.

	outMu sync.Mutex // Serializes writes to out.

	mu    sync.Mutex
	caps  Caps
	modes tracker
}

func newDevice(t *tty.Terminal, out io.Writer, signaled error) *device {
	if out == nil {
		out = io.Discard
	}
	d := &device{
		tty:       t,
		out:       out,
		signaled:  signaled,
		resize:    make(chan event.ResizeEvent, 1),
		continued: make(chan struct{}, 1),
		done:      make(chan struct{}),
		caps:      Detect(nil),
	}
	d.caps.NoInput = t.NoInput()
	d.modes.want = Modes{}.Resolve()
	return d
}

func (d *device) closed() bool {
	select {
	case <-d.done:
		return true
	default:
		return false
	}
}

// Read reads terminal input. It returns the configured signaled error after a termination signal and [io.EOF] after Close.
func (d *device) Read(p []byte) (int, error) { return d.tty.Read(p) }

// ReadEvents returns non-byte input events queued after the last Read.
func (d *device) ReadEvents() []event.Event { return d.tty.ReadEvents() }

// Write writes p to the terminal, or returns [os.ErrClosed] once closed or terminated.
func (d *device) Write(p []byte) (int, error) {
	d.outMu.Lock()
	defer d.outMu.Unlock()
	if d.closed() || d.ended.Load() {
		return 0, os.ErrClosed
	}
	return d.out.Write(p)
}

// EnterRaw switches the terminal into raw mode, applies configured terminal modes, and enables signal handling.
func (d *device) EnterRaw() error {
	d.transMu.Lock()
	defer d.transMu.Unlock()
	if d.closed() || d.ended.Load() {
		return os.ErrClosed
	}
	d.startSignals()
	err := d.enter()
	if err != nil {
		d.stopSignals()
	}
	return err
}

// Restore stops signal handling and exits raw mode.
func (d *device) Restore() error {
	d.transMu.Lock()
	defer d.transMu.Unlock()
	d.stopSignals()
	return d.leave(nil)
}

// Close ends input reading, restores the terminal, and closes the underlying tty.
func (d *device) Close() (err error) {
	d.closeOnce.Do(func() {
		d.tty.EndInput(io.EOF)
		err = d.Restore()
		close(d.done)
		err = errors.Join(err, d.tty.Close())
	})
	return err
}

// Size returns the terminal dimensions in cells and updates the cached cell pixel size.
func (d *device) Size() (style.Size, error) {
	size, err := d.tty.Size()
	if err != nil {
		return style.Size{}, err
	}
	if cell := size.Cell(); cell.X > 0 && cell.Y > 0 {
		d.mu.Lock()
		d.caps.Cell = cell
		d.mu.Unlock()
	}
	return size.Size, nil
}

// ResizeCh returns a channel of resize events. Unread events are replaced by newer ones.
func (d *device) ResizeCh() <-chan event.ResizeEvent { return d.resize }

// PauseInput suspends reading from the terminal until ResumeInput is called.
func (d *device) PauseInput() { d.tty.PauseInput() }

// ResumeInput resumes terminal input reading after PauseInput.
func (d *device) ResumeInput() { d.tty.ResumeInput() }

// TTYFiles returns the underlying input and output files, or nil for non-file streams.
func (d *device) TTYFiles() (in, out *os.File) { return d.tty.Files() }

func (d *device) capabilities() Caps {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.caps
}

// apply updates capabilities, preserving the existing terminal name and cell size when unset in caps.
func (d *device) apply(caps Caps) {
	d.mu.Lock()
	if caps.Cell.X <= 0 || caps.Cell.Y <= 0 {
		caps.Cell = d.caps.Cell
	}
	if caps.Name == "" {
		caps.Name = d.caps.Name
	}
	caps.NoInput = caps.NoInput || d.tty.NoInput()
	d.caps = caps.normal()
	d.mu.Unlock()
	d.update()
}

func (d *device) setModes(m Modes) {
	d.noSignals.Store(m.Without&FeatureSignals != 0)
	d.mu.Lock()
	d.modes.want = m.Resolve()
	d.mu.Unlock()
	d.update()
}

func (d *device) raw() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.modes.raw
}

// setRaw updates the raw-mode flag and returns its previous value.
func (d *device) setRaw(raw bool) (was bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	was, d.modes.raw = d.modes.raw, raw
	return was
}

// sync returns the escape sequence for any pending mode changes.
// Callers must hold outMu so sequences are emitted in the order they are generated.
func (d *device) sync() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.modes.sync(d.caps)
}

// ttyMode computes the OS-level tty mode settings for the current capabilities and modes.
func (d *device) ttyMode() tty.Mode {
	d.mu.Lock()
	defer d.mu.Unlock()
	mouse := d.modes.want.wantsMouse(d.caps)
	return tty.Mode{
		Signals: d.caps.NoInput, // Keep OS signal generation (e.g., Ctrl+C) enabled when input is not read.
		Newline: d.caps.plain(),
		Mouse:   mouse != MouseAuto,
		Moves:   mouse == MouseAll,
		Focus:   d.modes.want.Without&FeatureFocusReporting == 0,
	}
}

// enter enters raw mode and writes initial mode sequences. The caller must hold transMu.
func (d *device) enter() error {
	if d.raw() {
		return nil
	}
	mode := d.ttyMode()
	if err := d.tty.EnterRaw(mode); err != nil {
		return err
	}
	d.mode = mode
	d.setRaw(true)
	writeWithin(leaveGrace, &d.outMu, d.out, d.sync)
	return nil
}

// leave exits raw mode and restores terminal modes. If non-nil, tidy returns
// cleanup sequences written before mode resets. The caller must hold transMu.
func (d *device) leave(tidy func() string) error {
	if !d.setRaw(false) {
		return nil
	}
	var first string
	if tidy != nil {
		first = tidy()
	}
	writeWithin(leaveGrace, &d.outMu, d.out, func() string { return first + d.sync() })
	return d.tty.Restore()
}

// update applies updated terminal modes and OS tty settings while in raw mode.
func (d *device) update() {
	if !d.raw() {
		return
	}
	d.outMu.Lock()
	// Re-check under outMu in case leave exited raw mode concurrently.
	if d.raw() {
		if seq := d.sync(); seq != "" {
			_, _ = io.WriteString(d.out, seq)
		}
	}
	d.outMu.Unlock()

	d.transMu.Lock()
	defer d.transMu.Unlock()
	if mode := d.ttyMode(); mode != d.mode && d.raw() && d.tty.EnterRaw(mode) == nil {
		d.mode = mode
	}
}

// startSignals enables OS signal handling and starts the watch goroutine. The caller must hold transMu.
func (d *device) startSignals() {
	if d.noSignals.Load() || d.signals {
		return
	}
	d.signals = true
	d.tty.StartSignals()
	if !d.watching {
		d.watching = true
		go d.watch()
	}
}

// stopSignals disables OS signal handling. The caller must hold transMu.
func (d *device) stopSignals() {
	if d.signals {
		d.signals = false
		d.tty.StopSignals()
	}
}

// watch handles resize, suspend, resume, and termination signals until d is closed.
//
// For suspend and termination, watch notifies the program first so it can clear
// the screen cleanly; if the grace period expires, watch restores the terminal directly.
func (d *device) watch() {
	signals := d.tty.Signals()
	var ending os.Signal
	var stop, end <-chan time.Time
	for {
		select {
		case <-d.done:
			return
		case <-signals.Resize:
			d.reportSize(false)
		case <-signals.Suspend:
			d.stopAsked.Store(true)
			if s := d.session.Load(); s != nil && s.askSuspend() {
				stop = time.After(stopGrace)
			} else {
				_, _ = d.suspend(true)
			}
		case <-stop:
			_, _ = d.suspend(true)
		case <-signals.Resume:
			d.resume()
		case sig := <-signals.End:
			if ending != nil {
				d.handBack(sig)
				return
			}
			ending = sig
			d.tty.EndInput(d.signaled)
			end = time.After(endGrace)
		case <-end:
			d.handBack(ending)
			return
		}
	}
}

// reportSize queries the current size and enqueues a ResizeEvent on d.resize. Only called by watch.
func (d *device) reportSize(resumed bool) {
	size, err := d.Size()
	if err != nil && !resumed {
		return
	}
	next := event.ResizeEvent{Size: size, Resumed: resumed}
	next.TimeStamp = time.Now()
	select {
	case missed := <-d.resize:
		next.Resumed = next.Resumed || missed.Resumed
		if next.Empty() {
			next.Size = missed.Size
		}
	default:
	}
	d.resize <- next // Safe: watch is the sole sender and drained any buffered event above.
}

// canSuspend reports whether the process can currently be suspended.
func (d *device) canSuspend() bool {
	d.transMu.Lock()
	defer d.transMu.Unlock()
	return d.stoppable()
}

func (d *device) stoppable() bool {
	return d.signals && !d.closed() && !d.ended.Load() && d.tty.CanSuspend()
}

// suspend restores the terminal, suspends the process, and reports whether suspension occurred.
// When asked is true, it only suspends if a pending suspend signal has not yet been handled.
// It returns without waiting for SIGCONT, which signals d.continued.
func (d *device) suspend(asked bool) (stopped bool, err error) {
	d.transMu.Lock()
	defer d.transMu.Unlock()
	if wanted := d.stopAsked.Swap(false); asked && !wanted {
		return false, nil
	}
	if !d.stoppable() {
		return false, errors.ErrUnsupported
	}
	select {
	case <-d.continued:
	default:
	}
	_ = d.leave(d.handOver)
	if err := d.tty.Suspend(); err != nil {
		if d.enter() == nil {
			d.regained()
		}
		return false, err
	}
	return true, nil
}

// resume reclaims the terminal after SIGCONT. Because SIGSTOP cannot be caught,
// d may still consider itself in raw mode even after the shell reset the terminal,
// so resume tears down and re-enters raw mode cleanly.
func (d *device) resume() {
	d.transMu.Lock()
	raw := d.signals && !d.closed() && !d.ended.Load()
	if raw {
		_ = d.leave(nil)
		raw = d.enter() == nil
	}
	d.transMu.Unlock()
	if raw {
		d.regained()
		d.reportSize(true)
	}
	select {
	case d.continued <- struct{}{}:
	default:
	}
}

// handOver returns cleanup sequences to write before handing the terminal to the shell.
func (d *device) handOver() string {
	if s := d.session.Load(); s != nil {
		return s.handOver()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.modes.want.Screen == ScreenInline {
		return "\r\n"
	}
	return ""
}

func (d *device) regained() {
	if s := d.session.Load(); s != nil {
		s.regained()
	}
}

// handBack permanently restores the terminal to the shell and re-raises sig.
func (d *device) handBack(sig os.Signal) {
	d.ended.Store(true)
	d.transMu.Lock()
	d.stopSignals()
	_ = d.leave(d.handOver)
	d.transMu.Unlock()
	if tty.Raise(sig) != nil {
		os.Exit(1)
	}
}

// writeWithin acquires mu, calls seq, and writes the result to out, giving up after grace.
// A stalled connection can block writes indefinitely; bounding the wait ensures the terminal
// is still restored to the shell.
func writeWithin(grace time.Duration, mu *sync.Mutex, out io.Writer, seq func() string) {
	var late atomic.Bool
	if !within(grace, func() {
		mu.Lock()
		defer mu.Unlock()
		if late.Load() {
			return
		}
		if s := seq(); s != "" {
			_, _ = io.WriteString(out, s)
		}
	}) {
		late.Store(true)
	}
}

// within runs fn in a goroutine and reports whether it finishes within grace.
func within(grace time.Duration, fn func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	timeout := time.NewTimer(grace)
	defer timeout.Stop()
	select {
	case <-done:
		return true
	case <-timeout.C:
		return false
	}
}
