//go:build windows

package matrix

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
	"unicode/utf8"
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
	wakeEvt        windows.Handle
	readWG         sync.WaitGroup
	pauseAckCh     chan struct{}
	resumeCh       chan struct{}
	closed         bool
	reading        atomic.Bool
	paused         atomic.Bool
	outMu          sync.Mutex

	// Input reader state (owned solely by Read).
	pending          []byte
	pendingSurrogate uint16
	lastW            int
	lastH            int
	lastMouseButtons uint32
}

// consoleInputRecord matches the 20-byte Win32 INPUT_RECORD structure (4-byte aligned).
type consoleInputRecord struct {
	EventType uint16
	_         uint16
	Event     [4]uint32
}

const (
	consoleKeyEvent              = 0x0001
	consoleMouseEvent            = 0x0002
	consoleWindowBufferSizeEvent = 0x0004
	consoleFocusEvent            = 0x0010

	consoleVKMenu = 0x12

	winMouseLeft   = 0x0001
	winMouseRight  = 0x0002
	winMouseMiddle = 0x0004

	winMouseMoved    = 0x0001
	winMouseWheeled  = 0x0004
	winMouseHWheeled = 0x0008

	winRightAltPressed  = 0x0001
	winLeftAltPressed   = 0x0002
	winRightCtrlPressed = 0x0004
	winLeftCtrlPressed  = 0x0008
	winShiftPressed     = 0x0010
)

func (r *consoleInputRecord) keyFields() (keyDown bool, repeat, vk, uChar uint16) {
	keyDown = r.Event[0] != 0
	repeat = uint16(r.Event[1])
	vk = uint16(r.Event[1] >> 16)
	uChar = uint16(r.Event[2] >> 16)
	return
}

func (r *consoleInputRecord) mouseFields() (x, y int, buttons, ctrlState, flags uint32) {
	x = int(int16(r.Event[0]))
	y = int(int16(r.Event[0] >> 16))
	buttons = r.Event[1]
	ctrlState = r.Event[2]
	flags = r.Event[3]
	return
}

func (r *consoleInputRecord) windowSize() (w, h int) {
	return int(int16(r.Event[0])), int(int16(r.Event[0] >> 16))
}

func (r *consoleInputRecord) focused() bool {
	return r.Event[0] != 0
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
	wakeEvt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		wakeEvt = 0
	}
	t := &windowsTerminal{
		in:         in,
		out:        out,
		stopCh:     make(chan struct{}),
		wakeEvt:    wakeEvt,
		pauseAckCh: make(chan struct{}, 1),
		resumeCh:   make(chan struct{}),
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

	// Enable virtual terminal input alongside ENABLE_WINDOW_INPUT so console resizes
	// arrive immediately via ReadConsoleInputW WINDOW_BUFFER_SIZE_EVENT without polling.
	inMode := (t.origIn &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT)) |
		windows.ENABLE_VIRTUAL_TERMINAL_INPUT | windows.ENABLE_WINDOW_INPUT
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
	if w, h, err := t.Size(); err == nil {
		t.lastW, t.lastH = w, h
	}
	seq := t.modes.beginEnter(t.caps)
	_, _ = t.writeControl(seq)
	t.mu.Unlock()
	return nil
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
	procReadConsoleInputW = kernel32.NewProc("ReadConsoleInputW")
)

func (t *windowsTerminal) PauseInput() {
	t.mu.Lock()
	if t.closed || t.paused.Load() {
		t.mu.Unlock()
		return
	}
	t.resumeCh = make(chan struct{})
	t.paused.Store(true)
	wakeEvt := t.wakeEvt
	t.mu.Unlock()

	if wakeEvt != 0 {
		_ = windows.SetEvent(wakeEvt)
		select {
		case <-t.pauseAckCh:
		case <-time.After(50 * time.Millisecond):
		}
	}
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
	if !t.closed && t.wakeEvt != 0 {
		_ = windows.ResetEvent(t.wakeEvt)
	}
	t.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func (t *windowsTerminal) waitPaused() bool {
	select {
	case t.pauseAckCh <- struct{}{}:
	default:
	}
	t.mu.Lock()
	resCh := t.resumeCh
	stopCh := t.stopCh
	t.mu.Unlock()
	select {
	case <-resCh:
		return true
	case <-stopCh:
		return false
	}
}

func (t *windowsTerminal) emitResizeEvent(recW, recH int) {
	t.mu.Lock()
	noSig := t.withoutSignals
	t.mu.Unlock()
	if noSig {
		return
	}
	w, h, err := t.Size()
	if err != nil {
		w, h = recW, recH
	}
	if w <= 0 || h <= 0 {
		return
	}
	if w == t.lastW && h == t.lastH {
		return
	}
	t.lastW, t.lastH = w, h
	sendLatestResize(t.resizeCh, ResizeEvent{Width: w, Height: h})
}

func (t *windowsTerminal) appendKeyRecord(rec *consoleInputRecord) {
	keyDown, repeat, vk, uChar := rec.keyFields()
	if uChar == 0 {
		return
	}
	if !keyDown && vk != consoleVKMenu {
		return
	}
	count := int(repeat)
	if count < 1 || !keyDown {
		count = 1
	}
	for range count {
		if utf16.IsSurrogate(rune(uChar)) {
			if uChar >= 0xD800 && uChar <= 0xDBFF {
				t.pendingSurrogate = uChar
				continue
			}
			if t.pendingSurrogate != 0 {
				r := utf16.DecodeRune(rune(t.pendingSurrogate), rune(uChar))
				t.pendingSurrogate = 0
				t.pending = utf8.AppendRune(t.pending, r)
				continue
			}
			t.pending = utf8.AppendRune(t.pending, utf8.RuneError)
			continue
		}
		if t.pendingSurrogate != 0 {
			t.pending = utf8.AppendRune(t.pending, utf8.RuneError)
			t.pendingSurrogate = 0
		}
		t.pending = utf8.AppendRune(t.pending, rune(uChar))
	}
}

func appendWinSGRMouse(dst []byte, cb, x, y int, release bool) []byte {
	dst = append(dst, '\x1b', '[', '<')
	dst = strconv.AppendInt(dst, int64(cb), 10)
	dst = append(dst, ';')
	dst = strconv.AppendInt(dst, int64(max(1, x+1)), 10)
	dst = append(dst, ';')
	dst = strconv.AppendInt(dst, int64(max(1, y+1)), 10)
	if release {
		return append(dst, 'm')
	}
	return append(dst, 'M')
}

func winMouseModBits(ctrlState uint32) int {
	mod := 0
	if ctrlState&winShiftPressed != 0 {
		mod |= 4
	}
	if ctrlState&(winLeftAltPressed|winRightAltPressed) != 0 {
		mod |= 8
	}
	if ctrlState&(winLeftCtrlPressed|winRightCtrlPressed) != 0 {
		mod |= 16
	}
	return mod
}

func (t *windowsTerminal) appendMouseRecord(rec *consoleInputRecord, mode MouseMode) {
	x, y, buttons, ctrlState, flags := rec.mouseFields()
	mod := winMouseModBits(ctrlState)

	if flags&winMouseWheeled != 0 {
		delta := int16(buttons >> 16)
		cb := 64 | mod
		if delta < 0 {
			cb = 65 | mod
		}
		t.pending = appendWinSGRMouse(t.pending, cb, x, y, false)
		return
	}
	if flags&winMouseHWheeled != 0 {
		delta := int16(buttons >> 16)
		cb := 67 | mod
		if delta < 0 {
			cb = 66 | mod
		}
		t.pending = appendWinSGRMouse(t.pending, cb, x, y, false)
		return
	}

	if flags&winMouseMoved != 0 {
		btn := 3
		switch {
		case buttons&winMouseLeft != 0:
			btn = 0
		case buttons&winMouseMiddle != 0:
			btn = 1
		case buttons&winMouseRight != 0:
			btn = 2
		}
		if btn == 3 && mode != MouseModeAll {
			return
		}
		t.pending = appendWinSGRMouse(t.pending, 32|btn|mod, x, y, false)
		return
	}

	prev := t.lastMouseButtons
	t.lastMouseButtons = buttons
	changed := prev ^ buttons
	for _, b := range [...]struct {
		mask uint32
		code int
	}{
		{winMouseLeft, 0},
		{winMouseMiddle, 1},
		{winMouseRight, 2},
	} {
		if changed&b.mask == 0 {
			continue
		}
		pressed := buttons&b.mask != 0
		t.pending = appendWinSGRMouse(t.pending, b.code|mod, x, y, !pressed)
	}
}

func (t *windowsTerminal) processInputRecord(rec *consoleInputRecord) {
	switch rec.EventType {
	case consoleWindowBufferSizeEvent:
		t.emitResizeEvent(rec.windowSize())
	case consoleFocusEvent:
		t.mu.Lock()
		focusOn := t.modes.FocusReportingOn
		t.mu.Unlock()
		if focusOn {
			if rec.focused() {
				t.pending = append(t.pending, "\x1b[I"...)
			} else {
				t.pending = append(t.pending, "\x1b[O"...)
			}
		}
	case consoleKeyEvent:
		t.appendKeyRecord(rec)
	case consoleMouseEvent:
		t.mu.Lock()
		mouseMode := t.modes.ActiveMouse
		t.mu.Unlock()
		if mouseMode != MouseModeNone {
			t.appendMouseRecord(rec, mouseMode)
		}
	}
}

func (t *windowsTerminal) drainPending(p []byte) int {
	n := copy(p, t.pending)
	if n == len(t.pending) {
		t.pending = t.pending[:0]
	} else {
		copy(t.pending, t.pending[n:])
		t.pending = t.pending[:len(t.pending)-n]
	}
	return n
}

func (t *windowsTerminal) Read(p []byte) (int, error) {
	if len(t.pending) > 0 {
		return t.drainPending(p), nil
	}

	inH := windows.Handle(t.in.Fd())
	var mode uint32
	isConsole := windows.GetConsoleMode(inH, &mode) == nil

	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return 0, io.EOF
	}
	wakeEvt := t.wakeEvt
	if isConsole && wakeEvt != 0 {
		t.readWG.Add(1)
	}
	t.mu.Unlock()

	if !isConsole || wakeEvt == 0 {
		for {
			if t.paused.Load() && !t.waitPaused() {
				return 0, io.EOF
			}
			select {
			case <-t.stopCh:
				return 0, io.EOF
			default:
			}
			t.reading.Store(true)
			n, err := t.in.Read(p)
			t.reading.Store(false)
			select {
			case <-t.stopCh:
				return 0, io.EOF
			default:
			}
			if err != nil && t.paused.Load() {
				continue
			}
			return n, err
		}
	}
	defer t.readWG.Done()

	handles := []windows.Handle{inH, wakeEvt}
	var recs [64]consoleInputRecord
	for {
		if t.paused.Load() && !t.waitPaused() {
			return 0, io.EOF
		}
		select {
		case <-t.stopCh:
			return 0, io.EOF
		default:
		}

		ev, err := windows.WaitForMultipleObjects(handles, false, windows.INFINITE)
		if err != nil {
			select {
			case <-t.stopCh:
				return 0, io.EOF
			default:
			}
			return 0, err
		}
		if ev == uint32(windows.WAIT_OBJECT_0+1) {
			continue
		}
		if ev != uint32(windows.WAIT_OBJECT_0) {
			continue
		}

		var count uint32
		ok, _, callErr := procReadConsoleInputW.Call(
			uintptr(inH),
			uintptr(unsafe.Pointer(&recs[0])),
			uintptr(len(recs)),
			uintptr(unsafe.Pointer(&count)),
		)
		if ok == 0 {
			select {
			case <-t.stopCh:
				return 0, io.EOF
			default:
			}
			return 0, callErr
		}
		for i := range count {
			t.processInputRecord(&recs[i])
		}
		if len(t.pending) > 0 {
			return t.drainPending(p), nil
		}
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
	var wakeEvt windows.Handle
	justClosed := !t.closed
	if justClosed {
		t.closed = true
		close(t.stopCh)
		wakeEvt = t.wakeEvt
		t.wakeEvt = 0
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

	if justClosed {
		if wakeEvt != 0 {
			_ = windows.SetEvent(wakeEvt)
		}
		if t.reading.Load() {
			_ = windows.CancelIoEx(windows.Handle(t.in.Fd()), nil)
		}
		t.readWG.Wait()
		if wakeEvt != 0 {
			_ = windows.CloseHandle(wakeEvt)
		}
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
