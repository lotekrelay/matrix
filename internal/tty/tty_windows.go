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

// utf8Page is the code page for UTF-8.
const utf8Page = 65001

// sizeInterval is how often to look at the size if no console input tells of its changes.
const sizeInterval = 250 * time.Millisecond

// system is what a terminal needs on Windows.
type system struct {
	screen *os.File // The console output, which has the size. It is nil if there is none.
	cooked *consoleModes

	signalMu sync.Mutex
	stop     chan struct{} // Closed to end what StartSignals has started, nil if nothing is.
	last     Size          // The size that was reported last.
}

// consoleModes is how a console was before it was raw for the first time.
type consoleModes struct {
	in, out         uint32
	inPage, outPage uint32 // Code pages, or 0 for one that is not known.
}

// resized is the signal for another size, for which Windows has none.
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

// open returns the source for input from a console. The console has the modes for input at one end, and the size at the
// other, so if only one of them is among the streams, open adds the other one.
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

// inputMode returns the mode for raw input. Without quick edit, a click does not stop the program to select text.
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

// outputMode returns the mode for raw output.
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
	// Input and output of this package are Unicode anyway. The code pages are for libraries that write to the console
	// by themselves, so it does no harm if they cannot be set.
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

// window returns the part of the screen buffer that the console shows. The caller keeps the files open.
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

// checkSize sends a signal if the size is not the one reported last.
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

// StartSignals has [Terminal.Signals] report signals from now on, in place of what the system does with them. Those to
// end are Ctrl+C, if it is a signal, Ctrl+Break, and the window being closed. None are sent for Suspend and Resume.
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

// watchSize reports changes of the size where no console input is read that tells of them.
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

// StopSignals undoes [Terminal.StartSignals].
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

// CanSuspend reports whether [Terminal.Suspend] works, which it does not on Windows.
func (t *Terminal) CanSuspend() bool { return false }

// Suspend returns [ErrUnsupported].
func (t *Terminal) Suspend() error { return ErrUnsupported }

// Raise returns [ErrUnsupported], and the caller has to exit.
func Raise(os.Signal) error { return ErrUnsupported }
