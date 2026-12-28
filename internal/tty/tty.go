// Package tty is the part of a terminal that belongs to the operating system: raw mode, the size, input that can be
// stopped, and signals. What goes through the terminal, such as escape sequences, is up to the caller.
package tty

import (
	"errors"
	"image"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Errors of a terminal.
var (
	ErrNoTerminal  = errors.New("tty: not a terminal")               // There is no terminal to do this with.
	ErrUnsupported = errors.New("tty: not supported on this system") // Nor maybe on others, the way the process runs.
	ErrNoSize      = errors.New("tty: the size is not known")        // The terminal does not know its own size.
)

// errWoken is what a source returns after wake.
var errWoken = errors.New("tty: read was stopped")

// Mode is how a terminal behaves while it is raw.
type Mode struct {
	Signals bool // Keys such as Ctrl+C and Ctrl+Z remain signals. Otherwise they are input.
	Newline bool // Output goes on turning \n into \r\n, for plain text.

	// The rest is for the Windows console, which reports these by itself. Other terminals are asked with escape
	// sequences.
	Mouse bool // The mouse is reported.
	Moves bool // So are moves with no button held.
	Focus bool // The window getting or losing the focus is reported.
}

// Size is the size of a terminal.
type Size struct {
	style.Size             // In cells.
	Pixels     image.Point // In pixels, or zero if the terminal does not tell.
}

// Cell returns the size of a cell in pixels, or zero if that is not known.
func (s Size) Cell() image.Point {
	if s.W <= 0 || s.H <= 0 || s.Pixels.X < s.W || s.Pixels.Y < s.H {
		return image.Point{}
	}
	return image.Pt(s.Pixels.X/s.W, s.Pixels.Y/s.H)
}

// WindowFocus is the window of the console getting or losing the focus. It comes from [Terminal.ReadEvents].
type WindowFocus struct {
	Focused bool
	event.Propagation
}

// Terminal is a pair of input and output, either of which may be a terminal. What takes a terminal applies to those
// that are, and does nothing if neither is.
//
// Read and ReadEvents are for one goroutine. All other methods can be called by any, at any time.
type Terminal struct {
	inFile, outFile *os.File   // The streams, where they are files.
	ttyIn, ttyOut   *os.File   // The terminals that modes apply to, nil on a side that has none.
	owned           []*os.File // Files to close.
	noInput         bool
	signals         Signals
	input           *reader
	sys             system

	modeMu sync.Mutex // Held while the mode changes.
	raw    bool
	mode   atomic.Pointer[Mode] // The one set last.

	fileMu sync.RWMutex // Held for writing while files are closed.
	closed bool
}

// IsTerminal reports whether f is a terminal. A nil file is none.
func IsTerminal(f *os.File) bool {
	return f != nil && isTerminal(f)
}

// New returns the terminal of in and out. With a nil in there is no input, and Read waits until the input is ended.
// Close leaves in and out open.
func New(in io.Reader, out io.Writer) (*Terminal, error) {
	return newTerminal(in, out, nil)
}

// Open returns the terminal that the process was started from: standard input and output, or in place of one that is
// redirected the controlling terminal. It fails with [ErrNoTerminal] if there is no terminal to read from. If there is
// none to write to, it writes to standard output.
func Open() (*Terminal, error) {
	var owned []*os.File
	pick := func(std *os.File, path string) *os.File {
		if IsTerminal(std) {
			return std
		}
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			return std
		}
		owned = append(owned, f)
		return f
	}
	in, out := pick(os.Stdin, inputPath), pick(os.Stdout, outputPath)
	if !IsTerminal(in) {
		closeFiles(owned)
		return nil, ErrNoTerminal
	}
	return newTerminal(in, out, owned)
}

// newTerminal is New with files to close with the terminal, or at once if it fails.
func newTerminal(in io.Reader, out io.Writer, owned []*os.File) (*Terminal, error) {
	t := &Terminal{owned: owned}
	t.inFile, _ = in.(*os.File)
	t.outFile, _ = out.(*os.File)
	t.noInput = in == nil || in == io.Reader((*os.File)(nil))
	if IsTerminal(t.inFile) {
		t.ttyIn = t.inFile
	}
	if IsTerminal(t.outFile) {
		t.ttyOut = t.outFile
	}
	t.mode.Store(&Mode{})
	t.signals.init()

	src, err := t.open()
	switch {
	case err != nil:
	case src != nil:
	case t.noInput:
		src = newStream(nil)
	case t.inFile != nil:
		src, err = newFileSource(t.inFile)
	default:
		src = newStream(in)
	}
	if err != nil {
		closeFiles(t.owned)
		return nil, err
	}
	t.input = newReader(src)
	return t, nil
}

// Files returns the input and output, or nil for one that is no file.
func (t *Terminal) Files() (in, out *os.File) {
	return t.inFile, t.outFile
}

// Terminals reports which of the input and output are terminals.
func (t *Terminal) Terminals() (in, out bool) {
	return t.inFile != nil && t.ttyIn == t.inFile, t.outFile != nil && t.ttyOut == t.outFile
}

// NoInput reports whether there is no input at all.
func (t *Terminal) NoInput() bool {
	return t.noInput
}

// Piped reports whether the input is a file or a pipe rather than a terminal or a connection.
func (t *Terminal) Piped() bool {
	return t.inFile != nil && t.ttyIn != t.inFile
}

// EnterRaw has the terminal let input through as it is typed, without showing it, and output as it is written. A
// terminal that is raw already changes to m.
func (t *Terminal) EnterRaw(m Mode) error {
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	t.fileMu.RLock()
	defer t.fileMu.RUnlock()
	if t.closed {
		return os.ErrClosed
	}
	t.mode.Store(&m)
	err := t.setRaw(m)
	t.raw = err == nil
	return err
}

// Restore gives the terminal the modes back that it had before it was raw for the first time. It does nothing if the
// terminal is not raw.
func (t *Terminal) Restore() error {
	t.modeMu.Lock()
	defer t.modeMu.Unlock()
	if !t.raw {
		return nil
	}
	t.raw = false
	t.fileMu.RLock()
	defer t.fileMu.RUnlock()
	return t.setCooked()
}

// Size returns the size of the terminal, or [ErrNoTerminal] if neither side is one.
func (t *Terminal) Size() (Size, error) {
	t.fileMu.RLock()
	defer t.fileMu.RUnlock()
	if t.closed {
		return Size{}, os.ErrClosed
	}
	size, err := t.size()
	if err == nil && (size.W <= 0 || size.H <= 0) {
		return Size{}, ErrNoSize
	}
	return size, err
}

// Read waits for input. While the input is paused it takes none, and it returns the error of [Terminal.EndInput] once
// that was called. It can return no bytes and no error if there is something for [Terminal.ReadEvents].
func (t *Terminal) Read(p []byte) (int, error) {
	return t.input.read(p)
}

// ReadEvents returns the input that was no bytes and came right after those that Read has returned last: an
// [*event.MouseEvent], an [*event.WheelEvent], or a [*WindowFocus]. It does not wait. Only the Windows console has any,
// and it is to be called after every Read there.
func (t *Terminal) ReadEvents() []event.Event {
	if src, ok := t.input.src.(eventSource); ok {
		return src.events()
	}
	return nil
}

// PauseInput stops a waiting Read from taking input, so that another program can have it, until [Terminal.ResumeInput].
// Read does not return for that. If the read cannot be stopped, PauseInput gives up after a moment.
func (t *Terminal) PauseInput() {
	t.input.pause()
}

// ResumeInput undoes [Terminal.PauseInput].
func (t *Terminal) ResumeInput() {
	t.input.resume()
}

// EndInput has Read return err from now on, also when it is waiting. Input that has not been read stays where it is.
// Only the first call counts.
func (t *Terminal) EndInput(err error) {
	t.input.end(err)
}

// closeGrace is how long Close waits for a Read that does not stop.
const closeGrace = 500 * time.Millisecond

// Close ends the input with [io.EOF], stops the signals, restores the terminal and closes the files that [Open] has
// opened.
func (t *Terminal) Close() error {
	stopped := t.input.end(io.EOF)
	t.StopSignals()
	timeout := time.NewTimer(closeGrace)
	defer timeout.Stop()
	select {
	case <-stopped:
	case <-timeout.C:
	}
	err := t.Restore()

	t.fileMu.Lock()
	defer t.fileMu.Unlock()
	if t.closed {
		return nil
	}
	t.closed = true
	release := func() {
		t.input.close()
		closeFiles(t.owned)
	}
	select {
	case <-stopped:
		release()
	default:
		// The files belong to the stuck read until it returns.
		go func() {
			<-stopped
			release()
		}()
	}
	return err
}

func closeFiles(files []*os.File) {
	for _, f := range files {
		_ = f.Close()
	}
}
