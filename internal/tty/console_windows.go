package tty

import (
	"fmt"
	"runtime"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// surrogateTimeout is how long a high UTF-16 surrogate waits for its trailing low surrogate.
const surrogateTimeout = 250 * time.Millisecond

// record mirrors the Win32 INPUT_RECORD structure.
type record struct {
	kind uint16
	_    uint16
	data [4]uint32
}

// Win32 console INPUT_RECORD event types, virtual keys, mouse flags, and modifier bits.
const (
	recordKey    = 0x0001
	recordMouse  = 0x0002
	recordResize = 0x0004
	recordFocus  = 0x0010

	virtualKeyAlt = 0x12

	mouseMoved    = 0x0001
	mouseWheeled  = 0x0004
	mouseHWheeled = 0x0008

	rightAltPressed  = 0x0001
	leftAltPressed   = 0x0002
	rightCtrlPressed = 0x0004
	leftCtrlPressed  = 0x0008
	shiftPressed     = 0x0010
)

// consoleButtons maps Win32 dwButtonState bits to MouseButton values.
var consoleButtons = [...]struct {
	bit    uint32
	button event.MouseButton
}{
	{0x0001, event.MouseLeft},
	{0x0004, event.MouseMiddle},
	{0x0002, event.MouseRight},
	{0x0008, event.MouseButton4},
	{0x0010, event.MouseButton5},
}

var readConsoleInput = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReadConsoleInputW")

// console reads Win32 console INPUT_RECORDs.
// Key records (including VT escape sequences) are buffered as UTF-8 bytes for read;
// mouse, focus, and resize records are translated into events or size checks.
type console struct {
	t         *Terminal
	file      fileSource
	wakeEvent windows.Handle

	buf     [64]record
	records []record      // Unprocessed records in buf.
	pending []byte        // UTF-8 key bytes queued for the next read.
	queue   []event.Event // Non-key events occurring after pending bytes.
	half    rune          // Pending UTF-16 high surrogate, or 0.
	halves  int           // Repeat count for the pending high surrogate.
	held    uint32        // Bitmask of currently pressed mouse buttons.
}

func newConsole(t *Terminal) (*console, error) {
	wake, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("tty: event to stop console input: %w", err)
	}
	return &console{t: t, file: fileSource{f: t.ttyIn}, wakeEvent: wake}, nil
}

func (c *console) wake() {
	c.file.wake()
	_ = windows.SetEvent(c.wakeEvent)
}

func (c *console) close() { _ = windows.CloseHandle(c.wakeEvent) }

// events returns queued non-key events once all preceding key bytes have been read.
func (c *console) events() []event.Event {
	if len(c.pending) > 0 {
		return nil
	}
	queue := c.queue
	c.queue = nil
	return queue
}

func (c *console) read(p []byte) (int, error) {
	if len(c.pending) == 0 {
		c.queue = nil // Drop unconsumed events from the previous read.
	}
	for len(c.pending) == 0 && len(c.queue) == 0 {
		if len(c.records) == 0 {
			if err := c.wait(); err != nil {
				return 0, err
			}
		}
		// Defer key records that follow queued events to preserve input ordering.
		for len(c.records) > 0 && (len(c.queue) == 0 || c.records[0].kind != recordKey) {
			c.take(&c.records[0])
			c.records = c.records[1:]
		}
	}
	n := copy(p, c.pending)
	c.pending = c.pending[:copy(c.pending, c.pending[n:])]
	return n, nil
}

// wait blocks for console input or a wake signal, using surrogateTimeout when a high surrogate is pending.
func (c *console) wait() error {
	defer runtime.KeepAlive(c.file.f)
	in := windows.Handle(c.file.f.Fd())
	timeout := uint32(windows.INFINITE)
	if c.half != 0 {
		timeout = uint32(surrogateTimeout / time.Millisecond)
	}
	// WaitForMultipleObjects prioritizes lower indices, so wakeEvent preempts console input.
	which, err := windows.WaitForMultipleObjects([]windows.Handle{c.wakeEvent, in}, false, timeout)
	switch {
	case err != nil:
		return err
	case which == uint32(windows.WAIT_TIMEOUT):
		c.dropHalf()
		return nil
	case which == windows.WAIT_OBJECT_0:
		c.file.woken.Store(false)
		return errWoken
	case which != windows.WAIT_OBJECT_0+1:
		return nil
	}
	var n uint32
	err = c.file.cancelable(func() error {
		ok, _, err := readConsoleInput.Call(uintptr(in), uintptr(unsafe.Pointer(&c.buf[0])), uintptr(len(c.buf)),
			uintptr(unsafe.Pointer(&n)))
		if ok == 0 {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	c.records = c.buf[:n]
	return nil
}

func (c *console) take(r *record) {
	mode := c.t.mode.Load()
	switch r.kind {
	case recordKey:
		c.takeKey(r)
	case recordMouse:
		if mode.Mouse {
			c.takeMouse(r, mode.Moves)
		}
	case recordResize:
		c.t.checkSize()
	case recordFocus:
		if mode.Focus {
			e := &WindowFocus{Focused: r.data[0] != 0}
			e.TimeStamp = time.Now()
			c.queue = append(c.queue, e)
		}
	}
}

func (c *console) takeKey(r *record) {
	down, repeat := r.data[0] != 0, int(uint16(r.data[1]))
	virtualKey, unit := uint16(r.data[1]>>16), rune(uint16(r.data[2]>>16))
	// Ignore non-character keys and key-up events, except Alt-up which delivers Alt+Numpad code points.
	if unit == 0 || !down && virtualKey != virtualKeyAlt {
		return
	}
	n := 1
	if down {
		n = max(1, repeat)
	}
	char := unit
	if c.half != 0 {
		if pair := utf16.DecodeRune(c.half, unit); pair != utf8.RuneError {
			char, n = pair, max(n, c.halves)
			c.half, c.halves = 0, 0
		} else {
			c.dropHalf()
		}
	}
	if char >= 0xd800 && char < 0xdc00 {
		c.half, c.halves = char, n
		return
	}
	c.typed(char, n)
}

func (c *console) typed(char rune, n int) {
	for range n {
		c.pending = utf8.AppendRune(c.pending, char)
	}
}

// dropHalf emits replacement runes for an unpaired high surrogate and clears the pending state.
func (c *console) dropHalf() {
	c.typed(utf8.RuneError, c.halves)
	c.half, c.halves = 0, 0
}

func (c *console) takeMouse(r *record, moves bool) {
	at := event.Pointer{Point: c.cell(r.data[0]), Mod: consoleMods(r.data[2])}
	at.TimeStamp = time.Now()
	buttons, flags := r.data[1], r.data[3]

	if flags&(mouseWheeled|mouseHWheeled) != 0 {
		delta := style.Point{Y: -1}
		if flags&mouseWheeled == 0 {
			delta = style.Point{X: 1}
		}
		if int16(buttons>>16) < 0 {
			delta = style.Point{X: -delta.X, Y: -delta.Y}
		}
		c.queue = append(c.queue, &event.WheelEvent{Pointer: at, Delta: delta})
		return
	}

	add := func(button event.MouseButton, action event.MouseAction) {
		e := &event.MouseEvent{Pointer: at, Action: action}
		e.Button = button
		c.queue = append(c.queue, e)
	}
	moved := flags&mouseMoved != 0
	changed := c.held ^ buttons
	c.held = buttons
	held := event.MouseNone
	for _, b := range consoleButtons {
		down := buttons&b.bit != 0
		if down && held == event.MouseNone {
			held = b.button
		}
		switch {
		case changed&b.bit == 0:
		case !down:
			add(b.button, event.MouseRelease)
		case !moved:
			// Skip buttons already held on a move event; they were pressed outside the window.
			add(b.button, event.MousePress)
		}
	}
	if moved && (moves || held != event.MouseNone) {
		add(held, event.MouseMove)
	}
}

// cell converts packed screen-buffer coordinates from a console record into window-relative cell coordinates.
func (c *console) cell(coord uint32) style.Point {
	at := style.Point{X: int(int16(coord)), Y: int(int16(coord >> 16))}
	c.t.fileMu.RLock()
	defer c.t.fileMu.RUnlock()
	if c.t.closed {
		return at
	}
	if win, err := c.t.window(); err == nil {
		at.X = max(0, at.X-int(win.Left))
		at.Y = max(0, at.Y-int(win.Top))
	}
	return at
}

func consoleMods(state uint32) (mod event.ModMask) {
	if state&shiftPressed != 0 {
		mod |= event.ModShift
	}
	if state&(leftAltPressed|rightAltPressed) != 0 {
		mod |= event.ModAlt
	}
	if state&(leftCtrlPressed|rightCtrlPressed) != 0 {
		mod |= event.ModCtrl
	}
	return mod
}

var _ eventSource = (*console)(nil)
