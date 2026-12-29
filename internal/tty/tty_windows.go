package tty

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	inputPath  = "CONIN$"
	outputPath = "CONOUT$"
)

// utf8Page is Windows CP_UTF8.
const utf8Page = 65001

// sizeInterval is the polling interval for window size changes when console input events are unavailable.
const sizeInterval = 250 * time.Millisecond

// system holds Windows-specific terminal state.
type system struct {
	screen *os.File // Console output handle used for size queries, or nil.
	cooked *consoleModes

	signalMu sync.Mutex
	stop     chan struct{} // Closed by StopSignals; nil when signal watching is inactive.
	last     Size          // Most recently reported terminal size.
}

// consoleModes stores the original console modes and code pages saved before raw mode.
type consoleModes struct {
	in, out         uint32
	inPage, outPage uint32 // Saved code pages, or 0 if unknown.
}

// resized is a synthetic os.Signal sent on Resize because Windows has no SIGWINCH.
type resized struct{}

func (resized) Signal()        {}
func (resized) String() string { return "console resized" }

func isTerminal(f *os.File) bool {
	_, err := consoleMode(f)
	return err == nil
}

func consoleMode(f *os.File) (mode uint32, err error) {
	defer runtime.KeepAlive(f)
	err = windows.GetConsoleMode(windows.Handle(f.Fd()), &mode)
	return mode, err
}

func setConsoleMode(f *os.File, mode uint32) error {
	defer runtime.KeepAlive(f)
	return windows.SetConsoleMode(windows.Handle(f.Fd()), mode)
}

// open creates the console input source and opens CONIN$ or CONOUT$ as needed
// when only one side of the terminal is attached to a console.
func (t *Terminal) open() (source, error) {
	if t.ttyIn == nil && t.ttyOut == nil {
		return nil, nil
	}
	var src source
	if t.ttyIn != nil {
		c, err := newConsole(t)
		if err != nil {
			return nil, err
		}
		src = c
	}
	add := func(path string) *os.File {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			return nil
		}
		t.owned = append(t.owned, f)
		return f
	}
	t.sys.screen = t.ttyOut
	if t.sys.screen == nil {
		t.sys.screen = add(outputPath)
	}
	if t.ttyIn == nil && !t.noInput {
		t.ttyIn = add(inputPath)
	}
	return src, nil
}

// inputMode computes raw console input flags, disabling quick-edit mode so clicks do not pause output.
func inputMode(cooked uint32, m Mode) uint32 {
	mode := cooked &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT |
		windows.ENABLE_QUICK_EDIT_MODE | windows.ENABLE_MOUSE_INPUT)
	mode |= windows.ENABLE_EXTENDED_FLAGS | windows.ENABLE_VIRTUAL_TERMINAL_INPUT | windows.ENABLE_WINDOW_INPUT
	if m.Signals {
		mode |= windows.ENABLE_PROCESSED_INPUT
	}
	if m.Mouse {
		mode |= windows.ENABLE_MOUSE_INPUT
	}
	return mode
}

func outputMode(cooked uint32, m Mode) uint32 {
	mode := cooked | windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if !m.Newline {
		mode |= windows.DISABLE_NEWLINE_AUTO_RETURN
	}
	return mode
}

func (t *Terminal) setRaw(m Mode) error {
	if t.sys.cooked == nil {
		cooked := new(consoleModes)
		var err error
		if t.ttyIn != nil {
			if cooked.in, err = consoleMode(t.ttyIn); err != nil {
				return fmt.Errorf("tty: mode of console input: %w", err)
			}
			cooked.inPage, _ = windows.GetConsoleCP()
		}
		if t.ttyOut != nil {
			if cooked.out, err = consoleMode(t.ttyOut); err != nil {
				return fmt.Errorf("tty: mode of console output: %w", err)
			}
			cooked.outPage, _ = windows.GetConsoleOutputCP()
		}
		t.sys.cooked = cooked
	}
	if t.ttyIn != nil {
		if err := setConsoleMode(t.ttyIn, inputMode(t.sys.cooked.in, m)); err != nil {
			return fmt.Errorf("tty: raw console input: %w", err)
		}
	}
	if t.ttyOut != nil {
		if err := setConsoleMode(t.ttyOut, outputMode(t.sys.cooked.out, m)); err != nil {
			_ = t.setCooked()
			return fmt.Errorf("tty: raw console output: %w", err)
		}
	}
	// Best-effort switch to UTF-8 code pages for code that writes directly to the console;
	// this package uses Unicode APIs directly.
	if t.sys.cooked.inPage != 0 {
		_ = windows.SetConsoleCP(utf8Page)
	}
	if t.sys.cooked.outPage != 0 {
		_ = windows.SetConsoleOutputCP(utf8Page)
	}
	return nil
}

func (t *Terminal) setCooked() error {
	var errs []error
	if t.ttyIn != nil {
		errs = append(errs, setConsoleMode(t.ttyIn, t.sys.cooked.in))
	}
	if t.ttyOut != nil {
		errs = append(errs, setConsoleMode(t.ttyOut, t.sys.cooked.out))
	}
	if page := t.sys.cooked.inPage; page != 0 {
		errs = append(errs, windows.SetConsoleCP(page))
	}
	if page := t.sys.cooked.outPage; page != 0 {
		errs = append(errs, windows.SetConsoleOutputCP(page))
	}
	return errors.Join(errs...)
}

// window returns the visible viewport within the console screen buffer. Caller must hold t.fileMu.
func (t *Terminal) window() (windows.SmallRect, error) {
	if t.sys.screen == nil {
		return windows.SmallRect{}, ErrNoTerminal
	}
	defer runtime.KeepAlive(t.sys.screen)
	var info windows.ConsoleScreenBufferInfo
	err := windows.GetConsoleScreenBufferInfo(windows.Handle(t.sys.screen.Fd()), &info)
	return info.Window, err
}

func (t *Terminal) size() (Size, error) {
	win, err := t.window()
	if err != nil {
		return Size{}, err
	}
	var size Size
	size.W, size.H = int(win.Right-win.Left)+1, int(win.Bottom-win.Top)+1
	return size, nil
}

// checkSize emits a resize signal if the terminal dimensions changed since the last check.
func (t *Terminal) checkSize() {
	size, err := t.Size()
	if err != nil {
		return
	}
	t.sys.signalMu.Lock()
	defer t.sys.signalMu.Unlock()
	if t.sys.stop == nil || size == t.sys.last {
		return
	}
	t.sys.last = size
	select {
	case t.signals.Resize <- resized{}:
	default:
	}
}

// StartSignals delivers termination and resize notifications on [Terminal.Signals].
// End receives interrupt and termination signals (Ctrl+C when signals are enabled, Ctrl+Break, and console close).
// Suspend and Resume are never sent on Windows.
func (t *Terminal) StartSignals() {
	size, _ := t.Size()
	t.sys.signalMu.Lock()
	defer t.sys.signalMu.Unlock()
	if t.sys.stop != nil {
		return
	}
	t.sys.stop, t.sys.last = make(chan struct{}), size
	signal.Notify(t.signals.End, os.Interrupt, syscall.SIGTERM)
	if _, console := t.input.src.(*console); !console && t.sys.screen != nil {
		go t.watchSize(t.sys.stop)
	}
}

// watchSize polls the console size periodically when console resize records are not being read.
func (t *Terminal) watchSize(stop <-chan struct{}) {
	tick := time.NewTicker(sizeInterval)
	defer tick.Stop()
	for {
		select {
		case <-stop:
			return
		case <-tick.C:
			t.checkSize()
		}
	}
}

// StopSignals stops signal delivery and any size-polling goroutine started by [Terminal.StartSignals].
func (t *Terminal) StopSignals() {
	t.sys.signalMu.Lock()
	defer t.sys.signalMu.Unlock()
	if t.sys.stop == nil {
		return
	}
	close(t.sys.stop)
	t.sys.stop = nil
	signal.Stop(t.signals.End)
}

// CanSuspend always returns false on Windows.
func (t *Terminal) CanSuspend() bool { return false }

// Suspend always returns [ErrUnsupported] on Windows.
func (t *Terminal) Suspend() error { return ErrUnsupported }

// Raise always returns [ErrUnsupported] on Windows.
func Raise(os.Signal) error { return ErrUnsupported }
