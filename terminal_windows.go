//go:build windows

package matrix

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"sync/atomic"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	ttyInPath  = "CONIN$"
	ttyOutPath = "CONOUT$"
)

// winSizeInterval is how often the size is looked up when no console input tells of its changes.
const winSizeInterval = 250 * time.Millisecond

type windowsTerminal struct {
	terminalBase
	screen   *os.File // The console output that has the size, nil if there is none.
	origIn   uint32   // The modes of ttyIn and ttyOut before the first raw mode.
	origOut  uint32
	hadModes bool
	watching bool
	lastW    int
	lastH    int
	console  fileInput // The console input, if that is what Read reads.
	wakeEvt  windows.Handle

	// Input reader state (owned solely by Read).
	recordBuf             [64]consoleInputRecord
	records               []consoleInputRecord // Those of recordBuf still to be processed.
	pending               []byte               // What Read returns next.
	events                []Event              // The mouse and focus events that follow pending.
	pendingSurrogate      uint16
	pendingSurrogateCount int
	lastMouseButtons      uint32
}

// surrogateTimeout is how long half a surrogate pair waits for the other.
const surrogateTimeout = 250 * time.Millisecond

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
	err := windows.GetConsoleMode(windows.Handle(f.Fd()), &mode)
	runtime.KeepAlive(f)
	return err == nil
}

func newTTYTerminal(in io.Reader, out io.Writer) (*windowsTerminal, error) {
	t := &windowsTerminal{}
	if err := t.initBase(t, in, out); err != nil {
		return nil, err
	}
	t.resizeCh = make(chan ResizeEvent, 8)
	if t.ttyIn != nil {
		evt, err := windows.CreateEvent(nil, 0, 0, nil)
		if err != nil {
			return nil, fmt.Errorf("matrix: console wake event: %w", err)
		}
		t.console.f, t.wakeEvt = t.ttyIn, evt
		t.input = t
	}
	// The input mode belongs to one end of the console and the size to the other, so an end that is
	// not among the streams is opened for that.
	open := func(path string) *os.File {
		f, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			return nil
		}
		t.owned = append(t.owned, f)
		return f
	}
	t.screen = t.ttyOut
	if t.screen == nil {
		t.screen = open(ttyOutPath)
	}
	if t.ttyIn == nil && !t.noInput {
		t.ttyIn = open(ttyInPath)
	}
	return t, nil
}

func computeWinInputMode(base uint32, wantMouse bool) uint32 {
	mode := (base &^ (windows.ENABLE_ECHO_INPUT |
		windows.ENABLE_LINE_INPUT |
		windows.ENABLE_PROCESSED_INPUT |
		windows.ENABLE_QUICK_EDIT_MODE |
		windows.ENABLE_MOUSE_INPUT)) |
		windows.ENABLE_EXTENDED_FLAGS |
		windows.ENABLE_VIRTUAL_TERMINAL_INPUT |
		windows.ENABLE_WINDOW_INPUT
	if wantMouse {
		mode |= windows.ENABLE_MOUSE_INPUT
	}
	return mode
}

func (t *windowsTerminal) syncConsoleInputMode() {
	t.transMu.Lock()
	defer t.transMu.Unlock()

	t.mu.Lock()
	raw, mouse := t.modes.Raw, t.modes.ActiveMouse != MouseModeNone
	t.mu.Unlock()
	if raw && t.ttyIn != nil {
		_ = setConsoleMode(t.ttyIn, computeWinInputMode(t.origIn, mouse))
	}
}

func setConsoleMode(f *os.File, mode uint32) error {
	defer runtime.KeepAlive(f)
	return windows.SetConsoleMode(windows.Handle(f.Fd()), mode)
}

func consoleMode(f *os.File) (mode uint32, err error) {
	defer runtime.KeepAlive(f)
	err = windows.GetConsoleMode(windows.Handle(f.Fd()), &mode)
	return mode, err
}

func (t *windowsTerminal) ApplyCapabilities(caps Capabilities) {
	t.terminalBase.ApplyCapabilities(caps)
	t.syncConsoleInputMode()
}

func (t *windowsTerminal) SetModes(m TerminalModes) {
	t.terminalBase.SetModes(m)
	t.syncConsoleInputMode()
}

func (t *windowsTerminal) setRaw(plain, mouse bool) error {
	if !t.hadModes {
		var err error
		if t.ttyIn != nil {
			if t.origIn, err = consoleMode(t.ttyIn); err != nil {
				return fmt.Errorf("matrix: console input mode: %w", err)
			}
		}
		if t.ttyOut != nil {
			if t.origOut, err = consoleMode(t.ttyOut); err != nil {
				return fmt.Errorf("matrix: console output mode: %w", err)
			}
		}
		t.hadModes = true
	}
	if t.ttyIn != nil {
		// Clear ENABLE_QUICK_EDIT_MODE (with ENABLE_EXTENDED_FLAGS required by Win32) so clicks
		// in conhost.exe never freeze the process, enable virtual terminal + window resize input,
		// and enable ENABLE_MOUSE_INPUT whenever mouse reporting is active.
		if err := setConsoleMode(t.ttyIn, computeWinInputMode(t.origIn, mouse)); err != nil {
			return fmt.Errorf("matrix: enabling virtual terminal input: %w", err)
		}
	}
	if t.ttyOut != nil {
		mode := t.origOut | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
		if !plain {
			mode |= windows.DISABLE_NEWLINE_AUTO_RETURN
		}
		if err := setConsoleMode(t.ttyOut, mode); err != nil {
			_ = t.setCooked()
			return fmt.Errorf("matrix: enabling virtual terminal output: %w", err)
		}
	}
	if w, h, err := t.Size(); err == nil {
		t.mu.Lock()
		t.lastW, t.lastH = w, h
		t.mu.Unlock()
	}
	if t.console.f == nil && !t.watching {
		t.watching = true
		go t.watchConsole()
	}
	return nil
}

func (t *windowsTerminal) setCooked() error {
	var errIn, errOut error
	if t.ttyIn != nil {
		errIn = setConsoleMode(t.ttyIn, t.origIn)
	}
	if t.ttyOut != nil {
		errOut = setConsoleMode(t.ttyOut, t.origOut)
	}
	return errors.Join(errIn, errOut)
}

// watchConsole does what console input records do for a terminal that reads them: it reports changes
// of the size and, where nothing reads the keys, ends the input on Ctrl+C.
func (t *windowsTerminal) watchConsole() {
	size := time.NewTicker(winSizeInterval)
	defer size.Stop()
	interrupt := make(chan os.Signal, 1)
	if t.noInput && !t.withoutSignals.Load() {
		signal.Notify(interrupt, os.Interrupt)
		defer signal.Stop(interrupt)
	}
	for {
		select {
		case <-t.stopCh:
			return
		case <-size.C:
			if t.raw() {
				t.emitResizeEvent(0, 0)
			}
		case <-interrupt:
			if t.raw() {
				t.endInput()
			}
		}
	}
}

// window returns the part of the screen buffer that the console shows.
func (t *windowsTerminal) window() (r windows.SmallRect, err error) {
	t.fdMu.RLock()
	defer t.fdMu.RUnlock()
	if t.closed.Load() {
		return r, os.ErrClosed
	}
	if t.screen == nil {
		return r, os.ErrInvalid
	}
	var info windows.ConsoleScreenBufferInfo
	err = windows.GetConsoleScreenBufferInfo(windows.Handle(t.screen.Fd()), &info)
	runtime.KeepAlive(t.screen)
	return info.Window, err
}

func (t *windowsTerminal) Size() (int, int, error) {
	r, err := t.window()
	if err != nil {
		return 80, 24, err
	}
	return max(1, int(r.Right-r.Left+1)), max(1, int(r.Bottom-r.Top+1)), nil
}

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procReadConsoleInputW = kernel32.NewProc("ReadConsoleInputW")
)

func (t *windowsTerminal) emitResizeEvent(recW, recH int) {
	if t.withoutSignals.Load() {
		return
	}
	w, h, err := t.Size()
	if err != nil {
		w, h = recW, recH
	}
	if w <= 0 || h <= 0 {
		return
	}
	t.mu.Lock()
	if w == t.lastW && h == t.lastH {
		t.mu.Unlock()
		return
	}
	t.lastW, t.lastH = w, h
	t.mu.Unlock()
	sendLatestResize(t.resizeCh, ResizeEvent{Width: w, Height: h})
}

func (t *windowsTerminal) emitKeyRunes(r rune, count int) {
	for range count {
		t.pending = utf8.AppendRune(t.pending, r)
	}
}

// dropSurrogate gives up on the other half of a surrogate pair.
func (t *windowsTerminal) dropSurrogate() {
	t.emitKeyRunes(utf8.RuneError, t.pendingSurrogateCount)
	t.pendingSurrogate, t.pendingSurrogateCount = 0, 0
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

	r := rune(uChar)
	if t.pendingSurrogate != 0 {
		if pair := utf16.DecodeRune(rune(t.pendingSurrogate), r); pair != utf8.RuneError {
			r, count = pair, max(count, t.pendingSurrogateCount)
			t.pendingSurrogateCount = 0
		}
		t.dropSurrogate()
	}
	if uChar >= 0xD800 && uChar <= 0xDBFF {
		t.pendingSurrogate, t.pendingSurrogateCount = uChar, count
		return
	}
	t.emitKeyRunes(r, count)
}

func winMouseMods(ctrlState uint32) (mod ModMask) {
	if ctrlState&winShiftPressed != 0 {
		mod |= ModShift
	}
	if ctrlState&(winLeftAltPressed|winRightAltPressed) != 0 {
		mod |= ModAlt
	}
	if ctrlState&(winLeftCtrlPressed|winRightCtrlPressed) != 0 {
		mod |= ModCtrl
	}
	return mod
}

var winMouseButtons = [...]struct {
	mask   uint32
	button MouseButton
}{
	{winMouseLeft, MouseLeft},
	{winMouseMiddle, MouseMiddle},
	{winMouseRight, MouseRight},
}

func (t *windowsTerminal) appendMouseRecord(rec *consoleInputRecord, mode MouseMode) {
	x, y, buttons, ctrlState, flags := rec.mouseFields()
	if r, err := t.window(); err == nil {
		x -= int(r.Left)
		y -= int(r.Top)
	}
	emit := func(button MouseButton, action MouseAction) {
		t.events = append(t.events, MouseEvent{X: max(0, x), Y: max(0, y), Button: button, Action: action, Mod: winMouseMods(ctrlState)})
	}

	if flags&(winMouseWheeled|winMouseHWheeled) != 0 {
		action, back := MouseWheelUp, MouseWheelDown
		if flags&winMouseWheeled == 0 {
			action, back = MouseWheelRight, MouseWheelLeft
		}
		if int16(buttons>>16) < 0 {
			action = back
		}
		emit(MouseNone, action)
		return
	}

	moved := flags&winMouseMoved != 0
	changed := t.lastMouseButtons ^ buttons
	t.lastMouseButtons = buttons
	held := MouseNone
	for _, b := range winMouseButtons {
		pressed := buttons&b.mask != 0
		if pressed && held == MouseNone {
			held = b.button
		}
		switch {
		case changed&b.mask == 0:
		case !pressed:
			emit(b.button, MouseRelease)
		case !moved:
			emit(b.button, MousePress)
		}
	}
	switch {
	case !moved:
	case held != MouseNone:
		emit(held, MouseDrag)
	case mode == MouseModeAll:
		emit(MouseNone, MouseMove)
	}
}

func (t *windowsTerminal) processInputRecord(rec *consoleInputRecord) {
	t.mu.Lock()
	focusOn, mouseMode := t.modes.FocusReportingOn, t.modes.ActiveMouse
	t.mu.Unlock()
	switch rec.EventType {
	case consoleWindowBufferSizeEvent:
		t.emitResizeEvent(rec.windowSize())
	case consoleFocusEvent:
		if focusOn {
			t.events = append(t.events, windowFocusEvent{Focused: rec.focused()})
		}
	case consoleKeyEvent:
		t.appendKeyRecord(rec)
	case consoleMouseEvent:
		if mouseMode != MouseModeNone {
			t.appendMouseRecord(rec, mouseMode)
		}
	}
}

// ReadEvents implements [EventReader] with the mouse and focus events that follow what Read has returned.
func (t *windowsTerminal) ReadEvents() []Event {
	if len(t.pending) > 0 {
		return nil
	}
	events := t.events
	t.events = nil
	return events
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

// fileInput reads a file with calls that block, which CancelIoEx stops.
type fileInput struct {
	f       *os.File
	reading atomic.Bool
	woken   atomic.Bool
}

func newFileInput(f *os.File) (inputSource, error) { return &fileInput{f: f}, nil }

func (in *fileInput) read(p []byte) (n int, err error) {
	err = in.cancelable(func() (err error) {
		n, err = in.f.Read(p)
		return err
	})
	if n > 0 {
		return n, nil
	}
	return 0, err
}

// cancelable runs read, or returns errInputWoken when wake keeps it from starting or cuts it short.
func (in *fileInput) cancelable(read func() error) error {
	in.reading.Store(true)
	defer in.reading.Store(false)
	if in.woken.Swap(false) {
		return errInputWoken
	}
	err := read()
	if err != nil && in.woken.Swap(false) {
		return errInputWoken
	}
	return err
}

func (in *fileInput) wake() {
	in.woken.Store(true)
	if in.reading.Load() {
		_ = windows.CancelIoEx(windows.Handle(in.f.Fd()), nil)
		runtime.KeepAlive(in.f)
	}
}

func (in *fileInput) close() {}

func (t *windowsTerminal) wake() {
	t.console.wake()
	if t.wakeEvt != 0 {
		_ = windows.SetEvent(t.wakeEvt)
	}
}

func (t *windowsTerminal) close() {
	_ = windows.CloseHandle(t.wakeEvt)
	t.wakeEvt = 0
}

// read turns console input records of keys into the bytes a terminal would send. It returns early, and
// maybe without a byte, for a record that ReadEvents has an event for.
func (t *windowsTerminal) read(p []byte) (int, error) {
	if len(t.pending) == 0 {
		t.events = nil // Nobody took them.
	}
	for len(t.pending) == 0 && len(t.events) == 0 {
		if len(t.records) == 0 {
			if err := t.readRecords(); err != nil {
				return 0, err
			}
		}
		// A key after an event is for the next read, which keeps the two in order.
		for len(t.records) > 0 && (len(t.events) == 0 || t.records[0].EventType != consoleKeyEvent) {
			t.processInputRecord(&t.records[0])
			t.records = t.records[1:]
		}
	}
	return t.drainPending(p), nil
}

// readRecords waits for console input, but no longer than surrogateTimeout if half a character is pending.
func (t *windowsTerminal) readRecords() error {
	inFile := t.console.f
	defer runtime.KeepAlive(inFile)
	inH := windows.Handle(inFile.Fd())
	waitMS := uint32(windows.INFINITE)
	if t.pendingSurrogate != 0 {
		waitMS = uint32(surrogateTimeout / time.Millisecond)
	}

	// Put wakeEvt at index 0 so WaitForMultipleObjects always prioritizes wakeEvt
	// (pause / close) over a concurrently ready console input handle.
	ev, err := windows.WaitForMultipleObjects([]windows.Handle{t.wakeEvt, inH}, false, waitMS)
	switch {
	case err != nil:
		return err
	case ev == uint32(windows.WAIT_TIMEOUT):
		t.dropSurrogate()
		return nil
	case ev == uint32(windows.WAIT_OBJECT_0):
		t.console.woken.Store(false)
		return errInputWoken
	case ev != uint32(windows.WAIT_OBJECT_0+1):
		return nil
	}

	var count uint32
	err = t.console.cancelable(func() error {
		ok, _, callErr := procReadConsoleInputW.Call(
			uintptr(inH),
			uintptr(unsafe.Pointer(&t.recordBuf[0])),
			uintptr(len(t.recordBuf)),
			uintptr(unsafe.Pointer(&count)),
		)
		if ok == 0 {
			return callErr
		}
		return nil
	})
	if err != nil {
		return err
	}
	t.records = t.recordBuf[:count]
	return nil
}
