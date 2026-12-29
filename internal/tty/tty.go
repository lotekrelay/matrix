// Package tty manages OS-level terminal state: raw mode, window size, cancelable input, and signals.
// Terminal protocol escape sequences are left to callers.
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

// Sentinel errors returned by [Terminal] operations and [Raise].
var (
	ErrNoTerminal  = errors.New("tty: not a terminal")               // Neither stream is attached to a terminal.
	ErrUnsupported = errors.New("tty: not supported on this system") // Operation is unsupported on this OS or process context.
	ErrNoSize      = errors.New("tty: the size is not known")        // Terminal reported zero or invalid dimensions.
)

// errWoken is returned by source.read when interrupted by wake.
var errWoken = errors.New("tty: read was stopped")

// Mode configures terminal behavior in raw mode.
type Mode struct {
	Signals bool // Keep Ctrl+C and Ctrl+Z as OS signals instead of raw input bytes.
	Newline bool // Preserve output translation of \n to \r\n.

	// The fields below apply only to the Windows console, which reports these events natively.
	// Other terminals enable them via escape sequences.
	Mouse bool // Report mouse button and wheel events.
	Moves bool // Report pointer motion even when no button is held.
	Focus bool // Report console window focus changes.
}

// Size holds a terminal's dimensions in cells and optionally in pixels.
type Size struct {
	style.Size             // Dimensions in character cells.
	Pixels     image.Point // Dimensions in pixels, or zero if unavailable.
}

// Cell returns the size of one character cell in pixels, or zero if unknown.
func (s Size) Cell() image.Point {
	if s.W <= 0 || s.H <= 0 || s.Pixels.X < s.W || s.Pixels.Y < s.H {
		return image.Point{}
	}
	return image.Pt(s.Pixels.X/s.W, s.Pixels.Y/s.H)
}

// WindowFocus reports a Windows console focus change returned by [Terminal.ReadEvents].
type WindowFocus struct {
	Focused bool
	event.Propagation
}

// Terminal manages an input/output stream pair where either or both sides may be a TTY.
// Terminal-specific operations apply to any attached TTY side and are no-ops if neither side is a TTY.
//
// [Terminal.Read] and [Terminal.ReadEvents] must be called from a single goroutine;
// all other methods are safe for concurrent use.
type Terminal struct {
	inFile, outFile *os.File   // Underlying files when in/out are *os.File.
	ttyIn, ttyOut   *os.File   // TTY file descriptors for mode changes; nil if non-TTY.
	owned           []*os.File // Files opened by Open that Close must release.
	noInput         bool
	signals         Signals
	input           *reader
	sys             system

	modeMu sync.Mutex // Protects raw mode transitions.
	raw    bool
	mode   atomic.Pointer[Mode] // Most recently applied Mode.

	fileMu sync.RWMutex // Write-locked during Close to synchronize file access.
	closed bool
}

// IsTerminal reports whether f refers to a terminal. It returns false if f is nil.
func IsTerminal(f *os.File) bool {
	return f != nil && isTerminal(f)
}

// New wraps in and out in a [Terminal].
// If in is nil, [Terminal.Read] blocks until [Terminal.EndInput] or [Terminal.Close] is called.
// [Terminal.Close] does not close caller-supplied in or out.
func New(in io.Reader, out io.Writer) (*Terminal, error) {
	return newTerminal(in, out, nil)
}

// Open returns a [Terminal] for stdin and stdout, falling back to the controlling terminal
// for either stream if it is redirected.
// It returns [ErrNoTerminal] if no input terminal can be opened; if no output terminal is available,
// output uses stdout.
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

// newTerminal initializes a Terminal and takes ownership of owned, closing them on error or in Close.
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

// Files returns the underlying input and output files, or nil for any side that is not an [*os.File].
func (t *Terminal) Files() (in, out *os.File) {
	return t.inFile, t.outFile
}

// Terminals reports whether the input and output streams are terminals.
func (t *Terminal) Terminals() (in, out bool) {
	return t.inFile != nil && t.ttyIn == t.inFile, t.outFile != nil && t.ttyOut == t.outFile
}

// NoInput reports whether the terminal was created with a nil input reader.
func (t *Terminal) NoInput() bool {
	return t.noInput
}

// Piped reports whether input is a non-terminal [*os.File], such as a regular file or pipe.
func (t *Terminal) Piped() bool {
	return t.inFile != nil && t.ttyIn != t.inFile
}

// EnterRaw puts the terminal into raw mode with settings m, disabling line buffering and echo.
// If already in raw mode, it updates the active mode to m.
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

// Restore resets the terminal to the modes saved before the first [Terminal.EnterRaw] call.
// It is a no-op if the terminal is not in raw mode.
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

// Size returns the terminal dimensions, or [ErrNoTerminal] if neither stream is a terminal.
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

// Read reads raw input bytes from the terminal into p.
// It blocks while paused via [Terminal.PauseInput] and returns the error passed to [Terminal.EndInput] once ended.
// On Windows, Read may return (0, nil) when non-byte events are available via [Terminal.ReadEvents].
func (t *Terminal) Read(p []byte) (int, error) {
	return t.input.read(p)
}

// ReadEvents returns non-byte events queued immediately after the last [Terminal.Read] without blocking.
// Events have type [*event.MouseEvent], [*event.WheelEvent], or [*WindowFocus].
// Only the Windows console produces these events; callers should invoke ReadEvents after every Read.
func (t *Terminal) ReadEvents() []event.Event {
	if src, ok := t.input.src.(eventSource); ok {
		return src.events()
	}
	return nil
}

// PauseInput suspends input reading until [Terminal.ResumeInput] so another process can read from the terminal.
// A blocked [Terminal.Read] remains blocked without consuming input.
// If an in-flight read cannot be interrupted, PauseInput returns after a short grace period.
func (t *Terminal) PauseInput() {
	t.input.pause()
}

// ResumeInput lifts a pause set by [Terminal.PauseInput].
func (t *Terminal) ResumeInput() {
	t.input.resume()
}

// EndInput interrupts any blocked [Terminal.Read] and causes it and subsequent reads to return err.
// Unread input remains in the OS buffer. Only the first call takes effect.
func (t *Terminal) EndInput(err error) {
	t.input.end(err)
}

// closeGrace is the maximum time Close waits for an in-flight Read to exit.
const closeGrace = 500 * time.Millisecond

// Close ends input with [io.EOF], stops signal notifications, restores terminal modes,
// and closes any files opened by [Open].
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
		// Defer closing files until the stuck read exits.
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
