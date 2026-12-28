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

// surrogateTimeout is how long half of a surrogate pair waits for the other half.
const surrogateTimeout = 250 * time.Millisecond

// record is an INPUT_RECORD of the console.
type record struct {
	kind uint16
	_    uint16
	data [4]uint32
}

// Kinds of records, and what is in them.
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

// consoleButtons are the buttons of the mouse by their bits in a record.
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

// console is the source for input from a console. That comes as records. Those of keys have the characters of escape
// sequences, which become the bytes that any other terminal would send, and the others become events.
type console struct {
	t         *Terminal
	file      fileSource
	wakeEvent windows.Handle

	buf     [64]record
	records []record      // Those in buf that are still to be looked at.
	pending []byte        // What read returns next.
	queue   []event.Event // What came after pending.
	half    rune          // The first half of a surrogate pair, or 0.
	halves  int           // How often it was pressed.
	held    uint32        // The mouse buttons that are held, as bits.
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

// events returns nothing as long as there are bytes that came first.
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
		c.queue = nil // Nobody has asked for them.
	}
	for len(c.pending) == 0 && len(c.queue) == 0 {
		if len(c.records) == 0 {
			if err := c.wait(); err != nil {
				return 0, err
			}
		}
		// A key after an event is for the next read, so that they stay in order.
		for len(c.records) > 0 && (len(c.queue) == 0 || c.records[0].kind != recordKey) {
			c.take(&c.records[0])
			c.records = c.records[1:]
		}
	}
	n := copy(p, c.pending)
	c.pending = c.pending[:copy(c.pending, c.pending[n:])]
	return n, nil
}

// wait waits for records, but not for long if half of a character is there.
func (c *console) wait() error {
	defer runtime.KeepAlive(c.file.f)
	in := windows.Handle(c.file.f.Fd())
	timeout := uint32(windows.INFINITE)
	if c.half != 0 {
		timeout = uint32(surrogateTimeout / time.Millisecond)
	}
	// Of several that are ready, the first one is returned, so a wake comes ahead of input.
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
	// A key without a character is no input here. Only one that is typed by its number comes when Alt is released.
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

// typed adds a character that was typed n times.
func (c *console) typed(char rune, n int) {
	for range n {
		c.pending = utf8.AppendRune(c.pending, char)
	}
}

// dropHalf gives up on the other half of a surrogate pair.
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
			// One that is down when a move comes in was pressed outside of the window.
			add(b.button, event.MousePress)
		}
	}
	if moved && (moves || held != event.MouseNone) {
		add(held, event.MouseMove)
	}
}

// cell returns the cell that the coordinates in a record are for. They count from the corner of the screen buffer, of
// which the window shows a part.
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
