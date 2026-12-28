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
	leaveGrace = 250 * time.Millisecond // How long leaving raw mode waits for the output to take its last sequences.
	stopGrace  = 500 * time.Millisecond // How long the program has to stop itself once it is asked to.
	endGrace   = 3 * time.Second        // How long the program has to end once a signal has told it to.
)

// device is a terminal on top of package tty: it adds the sequences for modes, and what signals do.
//
// Locks are taken in the order transMu, outMu, mu.
type device struct {
	tty       *tty.Terminal
	out       io.Writer
	signaled  error // What Read returns after a signal to end.
	noSignals atomic.Bool
	session   atomic.Pointer[Session] // What it runs under, if anything that this package knows.

	resize    chan event.ResizeEvent // Holds the last size that was not received yet.
	continued chan struct{}          // Gets a token whenever the process was stopped and has the terminal again.
	done      chan struct{}          // Closed by Close.
	closeOnce sync.Once
	ended     atomic.Bool // A signal has ended the process, and the shell has the terminal.
	stopAsked atomic.Bool // A signal to stop has still to be followed.

	transMu  sync.Mutex // Held while entering or leaving raw mode.
	signals  bool       // Signals are handled.
	watching bool       // The goroutine for that runs.
	mode     tty.Mode   // The one set last.

	outMu sync.Mutex // Held while writing.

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

// Read waits for input. After a signal to end it returns the error for that, and [io.EOF] after Close.
func (d *device) Read(p []byte) (int, error) { return d.tty.Read(p) }

// ReadEvents returns the input that was no bytes and came after what Read has returned last.
func (d *device) ReadEvents() []event.Event { return d.tty.ReadEvents() }

// Write sends p to the terminal.
func (d *device) Write(p []byte) (int, error) {
	d.outMu.Lock()
	defer d.outMu.Unlock()
	if d.closed() || d.ended.Load() {
		return 0, os.ErrClosed
	}
	return d.out.Write(p)
}

// EnterRaw puts the terminal in raw mode and in the modes that were set, and starts to handle signals.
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

// Restore undoes EnterRaw.
func (d *device) Restore() error {
	d.transMu.Lock()
	defer d.transMu.Unlock()
	d.stopSignals()
	return d.leave(nil)
}

// Close restores the terminal and ends its use.
func (d *device) Close() (err error) {
	d.closeOnce.Do(func() {
		d.tty.EndInput(io.EOF)
		err = d.Restore()
		close(d.done)
		err = errors.Join(err, d.tty.Close())
	})
	return err
}

// Size returns the size in cells.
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

// ResizeCh returns the channel for every new size. One that is not received in time gives way to the next.
func (d *device) ResizeCh() <-chan event.ResizeEvent { return d.resize }

// PauseInput has Read take no input until ResumeInput.
func (d *device) PauseInput() { d.tty.PauseInput() }

// ResumeInput undoes PauseInput.
func (d *device) ResumeInput() { d.tty.ResumeInput() }

// TTYFiles returns the input and the output, or nil for one that is no file.
func (d *device) TTYFiles() (in, out *os.File) { return d.tty.Files() }

func (d *device) capabilities() Caps {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.caps
}

// apply sets the capabilities. The name and the size of a cell stay if caps has none.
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

// setRaw notes whether the terminal is raw, and returns whether it was.
func (d *device) setRaw(raw bool) (was bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	was, d.modes.raw = d.modes.raw, raw
	return was
}

// sync returns the sequence for modes that have changed. It is written while outMu is still held, so that sequences go
// out in the order that they are made in.
func (d *device) sync() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.modes.sync(d.caps)
}

// ttyMode returns what the operating system has to do for the modes.
func (d *device) ttyMode() tty.Mode {
	d.mu.Lock()
	defer d.mu.Unlock()
	mouse := d.modes.want.wantsMouse(d.caps)
	return tty.Mode{
		Signals: d.caps.NoInput, // With nothing reading the keys, Ctrl+C has to stay a signal.
		Newline: d.caps.plain(),
		Mouse:   mouse != MouseAuto,
		Moves:   mouse == MouseAll,
		Focus:   d.modes.want.Without&FeatureFocusReporting == 0,
	}
}

// enter puts the terminal in raw mode. The caller holds transMu.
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

// leave takes the terminal out of raw mode. If it is in it, tidy returns what to write first. It may be nil. The caller
// holds transMu.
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

// update brings a terminal that is raw to its modes after they, or what it can do, have changed.
func (d *device) update() {
	if !d.raw() {
		return
	}
	d.outMu.Lock()
	// The terminal may just be on its way out of raw mode, which does the rest.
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

// startSignals starts to handle signals. The caller holds transMu.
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

// stopSignals leaves signals to the system again. The caller holds transMu.
func (d *device) stopSignals() {
	if d.signals {
		d.signals = false
		d.tty.StopSignals()
	}
}

// watch does what signals ask for until the terminal is closed.
//
// The program is asked first to stop or to end, since only it can put the screen in order. If it does not get to that,
// the terminal is given back without it.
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

// reportSize sends the size to whoever receives from ResizeCh. Only watch calls it.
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
	d.resize <- next // There is room, as nothing else sends.
}

// canSuspend reports whether suspend would stop the process now.
func (d *device) canSuspend() bool {
	d.transMu.Lock()
	defer d.transMu.Unlock()
	return d.stoppable()
}

func (d *device) stoppable() bool {
	return d.signals && !d.closed() && !d.ended.Load() && d.tty.CanSuspend()
}

// suspend restores the terminal and stops the process, and reports whether it has. With asked it does so only if a
// signal to stop has not been followed yet. It returns without waiting for the process to have the terminal again, of
// which continued tells.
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

// resume takes the terminal back from the shell. After a SIGSTOP, which no program can handle, it still counts as raw
// although the shell has used it since. So everything is undone and done again.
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

// handOver returns what is to be written before the shell gets the terminal.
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

// handBack gives the terminal to the shell for good and has sig end the process.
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

// writeWithin writes what seq returns to out, calling it with mu held. An output that has stopped taking anything, such
// as that of a stalled connection, blocks the write, maybe behind one of a frame. The shell must have its terminal back
// anyway, so this gives up after grace.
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

// within runs fn and reports whether it has returned after grace. If not, it goes on by itself.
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
