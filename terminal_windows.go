//go:build windows

package matrix

import (
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsTerminal struct {
	terminalBase
	in             *os.File
	out            *os.File
	ownsIn         bool
	ownsOut        bool
	origIn         uint32
	origOut        uint32
	withoutSignals bool
	stopCh         chan struct{}
	watchOnce      sync.Once
	closed         bool
	reading        atomic.Bool
	paused         atomic.Bool
	resumeCh       chan struct{}
	outMu          sync.Mutex
}

type consoleInputRecord struct {
	EventType       uint16
	_               uint16
	KeyDown         int32
	RepeatCount     uint16
	VirtualKeyCode  uint16
	VirtualScanCode uint16
	UnicodeChar     uint16
	ControlKeyState uint32
}

const (
	consoleKeyEvent = 0x0001
	consoleVKMenu   = 0x12
)

func consoleRecordYieldsBytes(rec *consoleInputRecord) bool {
	if rec.EventType != consoleKeyEvent || rec.UnicodeChar == 0 {
		return false
	}
	return rec.KeyDown != 0 || rec.VirtualKeyCode == consoleVKMenu
}

func isFileTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

func openTTYInput() (*os.File, bool) {
	return openTTYStreamFallback(os.Stdin, "CONIN$", os.O_RDWR)
}

func openOwnedTTY(in, out *os.File, ownsIn, ownsOut bool) (Terminal, error) {
	t := newWindowsTerminal(in, out)
	t.ownsIn = ownsIn
	t.ownsOut = ownsOut
	return t, nil
}

func openDefaultTTY() (Terminal, error) {
	in, ownsIn := openTTYInput()
	out, ownsOut := openTTYStreamFallback(os.Stdout, "CONOUT$", os.O_RDWR)
	return openOwnedTTY(in, out, ownsIn, ownsOut)
}

// OpenTTY wraps the given OS input and output file descriptors in a platform-native raw [Terminal].
func OpenTTY(in, out *os.File) (Terminal, error) {
	return newWindowsTerminal(in, out), nil
}

func newWindowsTerminal(in, out *os.File) *windowsTerminal {
	t := &windowsTerminal{
		in:       in,
		out:      out,
		stopCh:   make(chan struct{}),
		resumeCh: make(chan struct{}),
	}
	t.initBase(DetectCapabilities(), 8, func(seq string) error {
		_, err := t.writeControl(seq)
		return err
	}, nil)
	return t
}

func (t *windowsTerminal) TTYFiles() (*os.File, *os.File) {
	return t.in, t.out
}

func (t *windowsTerminal) SetWithoutSignals(without bool) {
	t.mu.Lock()
	t.withoutSignals = without
	t.mu.Unlock()
}

func (t *windowsTerminal) writeControl(seq string) (int, error) {
	t.outMu.Lock()
	defer t.outMu.Unlock()
	return t.out.WriteString(seq)
}

func (t *windowsTerminal) EnterRaw() error {
	t.mu.Lock()
	if t.modes.Raw {
		t.mu.Unlock()
		return nil
	}
	inH := windows.Handle(t.in.Fd())
	outH := windows.Handle(t.out.Fd())
	var origIn, origOut uint32
	if err := windows.GetConsoleMode(inH, &origIn); err != nil {
		t.mu.Unlock()
		return fmt.Errorf("matrix: console input mode: %w", err)
	}
	if err := windows.GetConsoleMode(outH, &origOut); err != nil {
		t.mu.Unlock()
		return fmt.Errorf("matrix: console output mode: %w", err)
	}
	t.origIn, t.origOut = origIn, origOut

	inMode := (t.origIn &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT | windows.ENABLE_WINDOW_INPUT)) | windows.ENABLE_VIRTUAL_TERMINAL_INPUT
	outMode := t.origOut | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING | windows.DISABLE_NEWLINE_AUTO_RETURN
	if err := windows.SetConsoleMode(inH, inMode); err != nil {
		t.mu.Unlock()
		return fmt.Errorf("matrix: enabling virtual terminal input: %w", err)
	}
	if err := windows.SetConsoleMode(outH, outMode); err != nil {
		_ = windows.SetConsoleMode(inH, t.origIn)
		t.mu.Unlock()
		return fmt.Errorf("matrix: enabling virtual terminal output: %w", err)
	}
	seq := t.modes.beginEnter(t.caps)
	_, _ = t.writeControl(seq)
	noSig := t.withoutSignals
	t.mu.Unlock()

	if !noSig {
		t.watchOnce.Do(func() {
			go t.watchResize()
		})
	}
	return nil
}

func (t *windowsTerminal) watchResize() {
	lastW, lastH, _ := t.Size()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-t.stopCh:
			return
		case <-ticker.C:
			w, h, err := t.Size()
			if err == nil && (w != lastW || h != lastH) {
				lastW, lastH = w, h
				sendLatestResize(t.resizeCh, ResizeEvent{Width: w, Height: h})
			}
		}
	}
}

func (t *windowsTerminal) Restore() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	seq := t.modes.endRestore(t.caps.SyncHold)
	if seq == "" {
		return nil
	}
	_, _ = t.writeControl(seq)
	errIn := windows.SetConsoleMode(windows.Handle(t.in.Fd()), t.origIn)
	errOut := windows.SetConsoleMode(windows.Handle(t.out.Fd()), t.origOut)
	if errIn != nil {
		return errIn
	}
	return errOut
}

func (t *windowsTerminal) Size() (int, int, error) {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(windows.Handle(t.out.Fd()), &info); err != nil {
		return 80, 24, err
	}
	w := max(1, int(info.Window.Right-info.Window.Left+1))
	h := max(1, int(info.Window.Bottom-info.Window.Top+1))
	return w, h, nil
}

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procPeekConsoleInputW = kernel32.NewProc("PeekConsoleInputW")
	procReadConsoleInputW = kernel32.NewProc("ReadConsoleInputW")
)

func discardByteless(inH windows.Handle) (ready bool) {
	for {
		var rec consoleInputRecord
		var n uint32
		ok, _, _ := procPeekConsoleInputW.Call(uintptr(inH), uintptr(unsafe.Pointer(&rec)), 1, uintptr(unsafe.Pointer(&n)))
		if ok == 0 {
			return true
		}
		if n == 0 {
			return false
		}
		if consoleRecordYieldsBytes(&rec) {
			return true
		}
		ok, _, _ = procReadConsoleInputW.Call(uintptr(inH), uintptr(unsafe.Pointer(&rec)), 1, uintptr(unsafe.Pointer(&n)))
		if ok == 0 || n == 0 {
			return false
		}
	}
}

func (t *windowsTerminal) PauseInput() {
	t.mu.Lock()
	if t.closed || t.paused.Load() {
		t.mu.Unlock()
		return
	}
	t.resumeCh = make(chan struct{})
	t.paused.Store(true)
	t.mu.Unlock()
	if t.reading.Load() {
		_ = windows.CancelIoEx(windows.Handle(t.in.Fd()), nil)
	}
}

func (t *windowsTerminal) ResumeInput() {
	t.mu.Lock()
	if !t.paused.Swap(false) {
		t.mu.Unlock()
		return
	}
	ch := t.resumeCh
	t.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func (t *windowsTerminal) Read(p []byte) (int, error) {
	inH := windows.Handle(t.in.Fd())
	for {
		if t.paused.Load() {
			t.mu.Lock()
			resCh := t.resumeCh
			t.mu.Unlock()
			select {
			case <-resCh:
			case <-t.stopCh:
				return 0, io.EOF
			}
		}
		select {
		case <-t.stopCh:
			return 0, io.EOF
		default:
		}
		ev, err := windows.WaitForSingleObject(inH, 50)
		if err != nil {
			return 0, err
		}
		if ev == uint32(windows.WAIT_TIMEOUT) {
			continue
		}
		select {
		case <-t.stopCh:
			return 0, io.EOF
		default:
		}
		if !discardByteless(inH) {
			continue
		}
		t.reading.Store(true)
		n, err := t.in.Read(p)
		t.reading.Store(false)
		select {
		case <-t.stopCh:
			return 0, io.EOF
		default:
		}
		return n, err
	}
}

func (t *windowsTerminal) Write(p []byte) (int, error) {
	t.outMu.Lock()
	defer t.outMu.Unlock()
	return t.out.Write(p)
}

func (t *windowsTerminal) Close() error {
	t.mu.Lock()
	var ownedIn, ownedOut *os.File
	justClosed := !t.closed
	if justClosed {
		t.closed = true
		close(t.stopCh)
		if t.ownsIn {
			ownedIn = t.in
			t.ownsIn = false
		}
		if t.ownsOut {
			ownedOut = t.out
			t.ownsOut = false
		}
	}
	t.mu.Unlock()
	if justClosed && t.reading.Load() {
		inH := windows.Handle(t.in.Fd())
		_ = windows.CancelIoEx(inH, nil)
		go func() {
			for i := 0; i < 100 && t.reading.Load(); i++ {
				time.Sleep(10 * time.Millisecond)
				_ = windows.CancelIoEx(inH, nil)
			}
		}()
	}
	err := t.Restore()
	if ownedIn != nil {
		_ = ownedIn.Close()
	}
	if ownedOut != nil {
		_ = ownedOut.Close()
	}
	return err
}
