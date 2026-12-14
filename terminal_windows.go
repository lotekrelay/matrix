//go:build windows

package matrix

import (
	"fmt"
	"io"
	"os"
	"runtime"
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
	hadIn          bool
	hadOut         bool
	withoutSignals bool
	stopCh         chan struct{}
	wakeEvt        windows.Handle
	readWG         sync.WaitGroup
	activeReads    int
	paused         bool
	pauseGen       uint64
	pauseAckCh     chan struct{}
	resumeCh       chan struct{}
	reading        bool
	closed         atomic.Bool
	lastW          int
	lastH          int
	outMu          sync.Mutex
	transMu        sync.Mutex
	fdMu           sync.RWMutex
	rawActive      atomic.Bool

	// Input reader state (owned solely by Read).
	pending               []byte
	auxPending            []byte
	vt                    winVTState
	pendingSurrogate      uint16
	pendingSurrogateCount int
	surrogateSince        time.Time
	lastMouseButtons      uint32
}

type winVTMode uint8

const (
	winVTGround winVTMode = iota
	winVTEsc
	winVTEscEsc
	winVTCSI
	winVTCSILinuxFn
	winVTCSIX10Mouse
	winVTSS3
	winVTOSC
	winVTString
	winVTOSCStringEsc
	winVTStringEsc
)

const (
	// winVTEscPrefixTimeout is slightly longer than loop.go's 25ms escape timer so
	// standalone Esc / Alt+[ prefixes flush cleanly before queued aux events are emitted.
	winVTEscPrefixTimeout  = 35 * time.Millisecond
	winVTSequenceTimeout   = 250 * time.Millisecond
	winVTPasteStallTimeout = 1100 * time.Millisecond
	winMaxAuxPendingBytes  = 64 << 10
)

// winVTState tracks whether the KEY_EVENT byte stream (produced under
// ENABLE_VIRTUAL_TERMINAL_INPUT) is currently inside a multi-byte VT escape sequence
// or bracketed paste, so synthesized MOUSE_EVENT / FOCUS_EVENT sequences are only
// spliced into the stream at safe ground-state boundaries.
type winVTState struct {
	mode          winVTMode
	inPaste       bool
	pasteEndMatch uint8
	csiLen        uint8
	csiParams     [8]byte
	ss3Len        uint8
	oscInNum      bool
	strIsAPC      bool
	bodyLen       int
	x10Rem        int
	lastKey       time.Time
}

func (s *winVTState) inGround() bool {
	return !s.inPaste && s.mode == winVTGround
}

func (s *winVTState) reset() {
	s.mode = winVTGround
	s.inPaste = false
	s.pasteEndMatch = 0
	s.csiLen = 0
	s.ss3Len = 0
	s.oscInNum = false
	s.strIsAPC = false
	s.bodyLen = 0
	s.x10Rem = 0
}

func (s *winVTState) timeout() time.Duration {
	if s.inPaste {
		return winVTPasteStallTimeout
	}
	switch s.mode {
	case winVTGround:
		return 0
	case winVTEsc, winVTEscEsc:
		return winVTEscPrefixTimeout
	case winVTCSI:
		if s.csiLen == 0 {
			return winVTEscPrefixTimeout
		}
		return winVTSequenceTimeout
	case winVTSS3:
		if s.ss3Len == 0 {
			return winVTEscPrefixTimeout
		}
		return winVTSequenceTimeout
	case winVTOSC, winVTString:
		if s.bodyLen == 0 {
			return winVTEscPrefixTimeout
		}
		return winVTSequenceTimeout
	default:
		return winVTSequenceTimeout
	}
}

func (s *winVTState) enterAfterEsc(b byte) {
	switch b {
	case '[':
		s.mode = winVTCSI
		s.csiLen = 0
	case 'O':
		s.mode = winVTSS3
		s.ss3Len = 0
	case ']':
		s.mode = winVTOSC
		s.oscInNum = true
		s.bodyLen = 0
	case 'P':
		s.mode = winVTString
		s.strIsAPC = false
		s.bodyLen = 0
	case '_':
		s.mode = winVTString
		s.strIsAPC = true
		s.bodyLen = 0
	case 0x1b:
		s.mode = winVTEscEsc
	default:
		s.mode = winVTGround
	}
}

func (s *winVTState) feedRune(r rune, now time.Time) {
	s.lastKey = now
	if s.inPaste {
		const pasteEnd = "\x1b[201~"
		if r < 0x80 {
			b := byte(r)
			if b == pasteEnd[s.pasteEndMatch] {
				s.pasteEndMatch++
				if int(s.pasteEndMatch) == len(pasteEnd) {
					s.inPaste = false
					s.pasteEndMatch = 0
					s.mode = winVTGround
				}
				return
			}
			if b == 0x1b {
				s.pasteEndMatch = 1
				return
			}
		}
		s.pasteEndMatch = 0
		return
	}

	if r >= 0x80 {
		switch s.mode {
		case winVTGround:
		case winVTCSIX10Mouse:
			n := utf8.RuneLen(r)
			if n < 1 {
				n = 1
			}
			s.x10Rem -= n
			if s.x10Rem <= 0 {
				s.x10Rem = 0
				s.mode = winVTGround
			}
		case winVTOSC:
			if s.oscInNum {
				s.mode = winVTGround
			} else {
				s.bodyLen++
			}
		case winVTString:
			if s.bodyLen == 0 {
				s.mode = winVTGround
			} else {
				s.bodyLen++
			}
		default:
			s.mode = winVTGround
		}
		return
	}

	b := byte(r)
	switch s.mode {
	case winVTGround:
		if b == 0x1b {
			s.mode = winVTEsc
		}
	case winVTEsc:
		s.enterAfterEsc(b)
	case winVTEscEsc:
		switch b {
		case '[':
			s.mode = winVTCSI
			s.csiLen = 0
		case 'O':
			s.mode = winVTSS3
			s.ss3Len = 0
		case 0x1b:
			s.mode = winVTEsc
		default:
			s.mode = winVTGround
		}
	case winVTCSI:
		if s.csiLen == 0 {
			switch b {
			case '[':
				s.mode = winVTCSILinuxFn
				return
			case 'M':
				s.mode = winVTCSIX10Mouse
				s.x10Rem = 3
				return
			}
		}
		switch {
		case b >= 0x40 && b <= 0x7e:
			if b == '~' && s.csiLen == 3 && s.csiParams[0] == '2' && s.csiParams[1] == '0' {
				if s.csiParams[2] == '0' {
					s.inPaste = true
					s.pasteEndMatch = 0
				} else if s.csiParams[2] == '1' {
					s.inPaste = false
					s.pasteEndMatch = 0
				}
			}
			s.mode = winVTGround
		case b >= 0x20 && b <= 0x3f:
			if int(s.csiLen) < len(s.csiParams) {
				s.csiParams[s.csiLen] = b
			}
			if s.csiLen < 255 {
				s.csiLen++
			}
		case b == 0x1b:
			s.mode = winVTEsc
		default:
			s.mode = winVTGround
		}
	case winVTCSILinuxFn:
		if b == 0x1b {
			s.mode = winVTEsc
		} else {
			s.mode = winVTGround
		}
	case winVTCSIX10Mouse:
		s.x10Rem--
		if s.x10Rem <= 0 {
			s.x10Rem = 0
			s.mode = winVTGround
		}
	case winVTSS3:
		switch {
		case b >= '0' && b <= '9' && s.ss3Len < maxSS3ModifierDigits:
			s.ss3Len++
		case b == 0x1b:
			s.mode = winVTEsc
		default:
			s.mode = winVTGround
		}
	case winVTOSC:
		switch {
		case b == 0x07:
			s.mode = winVTGround
		case b == 0x1b:
			s.mode = winVTOSCStringEsc
		case s.oscInNum && b >= '0' && b <= '9':
			s.bodyLen++
		case s.oscInNum && b == ';' && s.bodyLen > 0:
			s.oscInNum = false
			s.bodyLen++
		case s.oscInNum || b < 0x20 || b == 0x7f:
			s.mode = winVTGround
		default:
			s.bodyLen++
		}
	case winVTString:
		switch {
		case b == 0x1b:
			s.mode = winVTStringEsc
		case b < 0x20 || b == 0x7f:
			s.mode = winVTGround
		case s.bodyLen == 0 && s.strIsAPC && b != 'G':
			s.mode = winVTGround
		case s.bodyLen == 0 && !s.strIsAPC && b > 0x3f:
			s.mode = winVTGround
		default:
			s.bodyLen++
		}
	case winVTOSCStringEsc, winVTStringEsc:
		if b == '\\' {
			s.mode = winVTGround
		} else {
			s.enterAfterEsc(b)
		}
	}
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
	err := windows.GetConsoleMode(windows.Handle(f.Fd()), &mode)
	runtime.KeepAlive(f)
	return err == nil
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
		in:      in,
		out:     out,
		stopCh:  make(chan struct{}),
		wakeEvt: wakeEvt,
	}
	t.initBase(DetectCapabilities(), 8, func(seq string) error {
		_, err := t.writeControl(seq)
		return err
	}, t.writeIfLive)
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
	if !t.rawActive.Load() || t.closed.Load() {
		return 0, nil
	}
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if !t.rawActive.Load() || t.closed.Load() || t.out == nil {
		return 0, nil
	}
	return t.out.WriteString(seq)
}

func (t *windowsTerminal) writeIfLive(seq string) error {
	if t.closed.Load() {
		return nil
	}
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if t.closed.Load() || t.out == nil {
		return nil
	}
	_, err := t.out.WriteString(seq)
	return err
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
	if !t.modes.Raw || t.closed.Load() || !t.hadIn || t.in == nil {
		t.mu.Unlock()
		return
	}
	in := t.in
	inMode := computeWinInputMode(t.origIn, t.modes.ActiveMouse != MouseModeNone)
	t.mu.Unlock()

	_ = windows.SetConsoleMode(windows.Handle(in.Fd()), inMode)
	runtime.KeepAlive(in)
}

func (t *windowsTerminal) ApplyCapabilities(caps Capabilities) {
	t.terminalBase.ApplyCapabilities(caps)
	t.syncConsoleInputMode()
}

func (t *windowsTerminal) SetAltScreen(enabled bool) {
	t.terminalBase.SetAltScreen(enabled)
	t.syncConsoleInputMode()
}

func (t *windowsTerminal) SetMouseMode(mode MouseMode) {
	t.terminalBase.SetMouseMode(mode)
	t.syncConsoleInputMode()
}

func (t *windowsTerminal) EnterRaw() error {
	t.transMu.Lock()
	defer t.transMu.Unlock()

	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		return os.ErrClosed
	}
	if t.modes.Raw {
		t.rawActive.Store(true)
		t.mu.Unlock()
		return nil
	}
	if t.in == nil || t.out == nil {
		t.mu.Unlock()
		return os.ErrInvalid
	}
	in := t.in
	out := t.out
	hadIn := t.hadIn
	hadOut := t.hadOut
	origIn := t.origIn
	origOut := t.origOut
	wantMouse := t.modes.resolvedMouse(t.caps) != MouseModeNone
	plain := t.caps.ColorProfile == ProfilePlain
	t.mu.Unlock()

	inH := windows.Handle(in.Fd())
	outH := windows.Handle(out.Fd())
	if !hadIn {
		if err := windows.GetConsoleMode(inH, &origIn); err != nil {
			runtime.KeepAlive(in)
			return fmt.Errorf("matrix: console input mode: %w", err)
		}
	}
	if !hadOut {
		if err := windows.GetConsoleMode(outH, &origOut); err != nil {
			runtime.KeepAlive(out)
			return fmt.Errorf("matrix: console output mode: %w", err)
		}
	}

	// Clear ENABLE_QUICK_EDIT_MODE (with ENABLE_EXTENDED_FLAGS required by Win32) so clicks
	// in conhost.exe never freeze the process, enable virtual terminal + window resize input,
	// and enable ENABLE_MOUSE_INPUT whenever mouse reporting is active.
	inMode := computeWinInputMode(origIn, wantMouse)
	outMode := origOut | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING
	if !plain {
		outMode |= windows.DISABLE_NEWLINE_AUTO_RETURN
	}
	if err := windows.SetConsoleMode(inH, inMode); err != nil {
		runtime.KeepAlive(in)
		return fmt.Errorf("matrix: enabling virtual terminal input: %w", err)
	}
	if err := windows.SetConsoleMode(outH, outMode); err != nil {
		_ = windows.SetConsoleMode(inH, origIn)
		runtime.KeepAlive(in)
		runtime.KeepAlive(out)
		return fmt.Errorf("matrix: enabling virtual terminal output: %w", err)
	}
	runtime.KeepAlive(in)
	runtime.KeepAlive(out)

	w, h, sizeErr := t.Size()

	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		_ = windows.SetConsoleMode(inH, origIn)
		_ = windows.SetConsoleMode(outH, origOut)
		runtime.KeepAlive(in)
		runtime.KeepAlive(out)
		return os.ErrClosed
	}
	if !t.hadIn {
		t.origIn = origIn
		t.hadIn = true
	}
	if !t.hadOut {
		t.origOut = origOut
		t.hadOut = true
	}
	if sizeErr == nil {
		t.lastW, t.lastH = w, h
	}
	seq := t.modes.beginEnter(t.caps)
	t.rawActive.Store(true)
	t.mu.Unlock()

	if seq != "" {
		var abandoned atomic.Bool
		if !waitBounded(restoreWriteGrace, func() {
			t.outMu.Lock()
			defer t.outMu.Unlock()
			if abandoned.Load() || !t.rawActive.Load() || t.closed.Load() || t.out == nil {
				return
			}
			_, _ = out.WriteString(seq)
		}) {
			abandoned.Store(true)
		}
	}
	return nil
}

func (t *windowsTerminal) Restore() error {
	t.transMu.Lock()
	defer t.transMu.Unlock()
	return t.restoreUnderTransMu()
}

func (t *windowsTerminal) restoreUnderTransMu() error {
	t.mu.Lock()
	t.rawActive.Store(false)
	if !t.modes.Raw {
		t.mu.Unlock()
		return nil
	}
	seq := t.modes.endRestore(t.caps.SyncHold)
	in := t.in
	out := t.out
	origIn := t.origIn
	origOut := t.origOut
	hadIn := t.hadIn
	hadOut := t.hadOut
	t.mu.Unlock()

	if seq != "" && out != nil {
		var abandoned atomic.Bool
		if !waitBounded(restoreWriteGrace, func() {
			t.outMu.Lock()
			defer t.outMu.Unlock()
			if abandoned.Load() {
				return
			}
			_, _ = out.WriteString(seq)
		}) {
			abandoned.Store(true)
		}
	}

	var errIn, errOut error
	if hadIn && in != nil {
		errIn = windows.SetConsoleMode(windows.Handle(in.Fd()), origIn)
		runtime.KeepAlive(in)
	}
	if hadOut && out != nil {
		errOut = windows.SetConsoleMode(windows.Handle(out.Fd()), origOut)
		runtime.KeepAlive(out)
	}
	if errIn != nil {
		return errIn
	}
	return errOut
}

func (t *windowsTerminal) Size() (int, int, error) {
	t.fdMu.RLock()
	defer t.fdMu.RUnlock()
	if t.closed.Load() {
		return 80, 24, os.ErrClosed
	}
	if t.out == nil {
		return 80, 24, os.ErrInvalid
	}
	var info windows.ConsoleScreenBufferInfo
	err := windows.GetConsoleScreenBufferInfo(windows.Handle(t.out.Fd()), &info)
	runtime.KeepAlive(t.out)
	if err != nil {
		return 80, 24, err
	}
	w := max(1, int(info.Window.Right-info.Window.Left+1))
	h := max(1, int(info.Window.Bottom-info.Window.Top+1))
	return w, h, nil
}

func (t *windowsTerminal) viewportOrigin() (left, top int) {
	t.fdMu.RLock()
	defer t.fdMu.RUnlock()
	if t.closed.Load() || t.out == nil {
		return 0, 0
	}
	var info windows.ConsoleScreenBufferInfo
	err := windows.GetConsoleScreenBufferInfo(windows.Handle(t.out.Fd()), &info)
	runtime.KeepAlive(t.out)
	if err != nil {
		return 0, 0
	}
	return int(info.Window.Left), int(info.Window.Top)
}

var (
	kernel32              = windows.NewLazySystemDLL("kernel32.dll")
	procReadConsoleInputW = kernel32.NewProc("ReadConsoleInputW")
)

func (t *windowsTerminal) PauseInput() {
	t.mu.Lock()
	if t.closed.Load() || t.paused {
		t.mu.Unlock()
		return
	}
	t.paused = true
	t.pauseGen++
	gen := t.pauseGen
	ackCh := make(chan struct{})
	t.pauseAckCh = ackCh
	t.resumeCh = make(chan struct{})
	hasReader := t.activeReads > 0
	if t.wakeEvt != 0 {
		_ = windows.SetEvent(t.wakeEvt)
	}
	if t.reading && t.in != nil {
		_ = windows.CancelIoEx(windows.Handle(t.in.Fd()), nil)
		runtime.KeepAlive(t.in)
	}
	stopCh := t.stopCh
	t.mu.Unlock()

	if !hasReader {
		return
	}

	timer := time.NewTimer(50 * time.Millisecond)
	defer timer.Stop()
	retry := time.NewTicker(10 * time.Millisecond)
	defer retry.Stop()
	for {
		select {
		case <-ackCh:
			return
		case <-stopCh:
			return
		case <-timer.C:
			return
		case <-retry.C:
			t.mu.Lock()
			stillSame := !t.closed.Load() && t.paused && t.pauseGen == gen
			if stillSame && t.reading && t.in != nil {
				_ = windows.CancelIoEx(windows.Handle(t.in.Fd()), nil)
				runtime.KeepAlive(t.in)
			}
			t.mu.Unlock()
			if !stillSame {
				return
			}
		}
	}
}

func (t *windowsTerminal) ResumeInput() {
	t.mu.Lock()
	if !t.paused {
		t.mu.Unlock()
		return
	}
	t.paused = false
	ackCh := t.pauseAckCh
	t.pauseAckCh = nil
	resCh := t.resumeCh
	t.resumeCh = nil
	if !t.closed.Load() && t.wakeEvt != 0 {
		_ = windows.ResetEvent(t.wakeEvt)
	}
	t.mu.Unlock()
	if ackCh != nil {
		close(ackCh)
	}
	if resCh != nil {
		close(resCh)
	}
}

// waitPausedLocked blocks while paused, acknowledging the current pause generation.
// Caller must hold t.mu; returns with t.mu still held and reports whether the terminal remains open.
func (t *windowsTerminal) waitPausedLocked() bool {
	for t.paused && !t.closed.Load() {
		if t.pauseAckCh != nil {
			close(t.pauseAckCh)
			t.pauseAckCh = nil
		}
		resCh := t.resumeCh
		stopCh := t.stopCh
		t.mu.Unlock()
		select {
		case <-resCh:
		case <-stopCh:
			t.mu.Lock()
			return false
		}
		t.mu.Lock()
	}
	return !t.closed.Load()
}

func (t *windowsTerminal) waitIfPaused() bool {
	t.mu.Lock()
	ok := t.waitPausedLocked()
	t.mu.Unlock()
	return ok
}

func (t *windowsTerminal) isClosed() bool {
	return t.closed.Load()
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
	t.mu.Lock()
	if w == t.lastW && h == t.lastH {
		t.mu.Unlock()
		return
	}
	t.lastW, t.lastH = w, h
	t.mu.Unlock()
	sendLatestResize(t.resizeCh, ResizeEvent{Width: w, Height: h})
}

func (t *windowsTerminal) canFlushAux() bool {
	return t.vt.inGround() && t.pendingSurrogate == 0
}

func (t *windowsTerminal) auxFlushRemaining(now time.Time) time.Duration {
	var rem time.Duration
	if !t.vt.inGround() {
		if r := t.vt.timeout() - now.Sub(t.vt.lastKey); r > rem {
			rem = r
		}
	}
	if t.pendingSurrogate != 0 {
		if r := winVTSequenceTimeout - now.Sub(t.surrogateSince); r > rem {
			rem = r
		}
	}
	return rem
}

func (t *windowsTerminal) flushAux() {
	if len(t.auxPending) == 0 {
		return
	}
	t.pending = append(t.pending, t.auxPending...)
	t.auxPending = t.auxPending[:0]
}

func (t *windowsTerminal) forceFlushAux() {
	if t.pendingSurrogate != 0 {
		orphanCount := max(1, t.pendingSurrogateCount)
		t.pendingSurrogate = 0
		t.pendingSurrogateCount = 0
		for range orphanCount {
			t.pending = utf8.AppendRune(t.pending, utf8.RuneError)
		}
	}
	t.vt.reset()
	t.flushAux()
}

func (t *windowsTerminal) appendAux(seq []byte, now time.Time) {
	if len(seq) == 0 {
		return
	}
	if t.canFlushAux() {
		t.pending = append(t.pending, seq...)
		return
	}
	if t.auxFlushRemaining(now) <= 0 {
		t.forceFlushAux()
		t.pending = append(t.pending, seq...)
		return
	}
	if len(t.auxPending)+len(seq) <= winMaxAuxPendingBytes {
		t.auxPending = append(t.auxPending, seq...)
	}
}

func (t *windowsTerminal) emitKeyRunes(r rune, count int, now time.Time) {
	for range count {
		t.pending = utf8.AppendRune(t.pending, r)
		t.vt.feedRune(r, now)
	}
	if len(t.auxPending) > 0 && t.canFlushAux() {
		t.flushAux()
	}
}

func (t *windowsTerminal) appendKeyRecord(rec *consoleInputRecord, now time.Time) {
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

	if utf16.IsSurrogate(rune(uChar)) {
		if uChar >= 0xD800 && uChar <= 0xDBFF {
			if t.pendingSurrogate != 0 {
				orphanCount := max(1, t.pendingSurrogateCount)
				t.pendingSurrogate = 0
				t.pendingSurrogateCount = 0
				t.emitKeyRunes(utf8.RuneError, orphanCount, now)
			}
			t.pendingSurrogate = uChar
			t.pendingSurrogateCount = count
			t.surrogateSince = now
			return
		}
		if t.pendingSurrogate != 0 {
			r := utf16.DecodeRune(rune(t.pendingSurrogate), rune(uChar))
			emitCount := max(count, t.pendingSurrogateCount)
			t.pendingSurrogate = 0
			t.pendingSurrogateCount = 0
			t.emitKeyRunes(r, emitCount, now)
			return
		}
		t.emitKeyRunes(utf8.RuneError, count, now)
		return
	}

	if t.pendingSurrogate != 0 {
		orphanCount := max(1, t.pendingSurrogateCount)
		t.pendingSurrogate = 0
		t.pendingSurrogateCount = 0
		t.emitKeyRunes(utf8.RuneError, orphanCount, now)
	}
	t.emitKeyRunes(rune(uChar), count, now)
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

func (t *windowsTerminal) appendMouseRecord(rec *consoleInputRecord, mode MouseMode, now time.Time) {
	x, y, buttons, ctrlState, flags := rec.mouseFields()
	left, top := t.viewportOrigin()
	x = max(0, x-left)
	y = max(0, y-top)
	mod := winMouseModBits(ctrlState)

	var seqBuf [96]byte
	seq := seqBuf[:0]

	if flags&winMouseWheeled != 0 {
		delta := int16(buttons >> 16)
		cb := 64 | mod
		if delta < 0 {
			cb = 65 | mod
		}
		seq = appendWinSGRMouse(seq, cb, x, y, false)
		t.appendAux(seq, now)
		return
	}
	if flags&winMouseHWheeled != 0 {
		delta := int16(buttons >> 16)
		cb := 67 | mod
		if delta < 0 {
			cb = 66 | mod
		}
		seq = appendWinSGRMouse(seq, cb, x, y, false)
		t.appendAux(seq, now)
		return
	}

	mouseButtons := [...]struct {
		mask uint32
		code int
	}{
		{winMouseLeft, 0},
		{winMouseMiddle, 1},
		{winMouseRight, 2},
	}

	if flags&winMouseMoved != 0 {
		prev := t.lastMouseButtons
		t.lastMouseButtons = buttons
		if released := prev &^ buttons; released != 0 {
			for _, b := range mouseButtons {
				if released&b.mask != 0 {
					seq = appendWinSGRMouse(seq, b.code|mod, x, y, true)
				}
			}
		}
		btn := 3
		switch {
		case buttons&winMouseLeft != 0:
			btn = 0
		case buttons&winMouseMiddle != 0:
			btn = 1
		case buttons&winMouseRight != 0:
			btn = 2
		}
		if btn != 3 || mode == MouseModeAll {
			seq = appendWinSGRMouse(seq, 32|btn|mod, x, y, false)
		}
		if len(seq) > 0 {
			t.appendAux(seq, now)
		}
		return
	}

	prev := t.lastMouseButtons
	t.lastMouseButtons = buttons
	changed := prev ^ buttons
	for _, b := range mouseButtons {
		if changed&b.mask == 0 {
			continue
		}
		pressed := buttons&b.mask != 0
		seq = appendWinSGRMouse(seq, b.code|mod, x, y, !pressed)
	}
	if len(seq) > 0 {
		t.appendAux(seq, now)
	}
}

func (t *windowsTerminal) processInputRecord(rec *consoleInputRecord, now time.Time) {
	switch rec.EventType {
	case consoleWindowBufferSizeEvent:
		t.emitResizeEvent(rec.windowSize())
	case consoleFocusEvent:
		t.mu.Lock()
		focusOn := t.modes.FocusReportingOn
		t.mu.Unlock()
		if focusOn {
			if rec.focused() {
				t.appendAux([]byte("\x1b[I"), now)
			} else {
				t.appendAux([]byte("\x1b[O"), now)
			}
		}
	case consoleKeyEvent:
		t.appendKeyRecord(rec, now)
	case consoleMouseEvent:
		t.mu.Lock()
		mouseMode := t.modes.ActiveMouse
		t.mu.Unlock()
		if mouseMode != MouseModeNone {
			t.appendMouseRecord(rec, mouseMode, now)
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
	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		return 0, io.EOF
	}
	if t.in == nil {
		stopCh := t.stopCh
		t.mu.Unlock()
		<-stopCh
		return 0, io.EOF
	}
	t.readWG.Add(1)
	t.activeReads++
	inFile := t.in
	wakeEvt := t.wakeEvt
	t.mu.Unlock()
	defer func() {
		t.mu.Lock()
		t.activeReads--
		t.mu.Unlock()
		t.readWG.Done()
	}()
	defer runtime.KeepAlive(inFile)

	if !t.waitIfPaused() {
		return 0, io.EOF
	}
	if len(t.pending) > 0 {
		return t.drainPending(p), nil
	}

	inH := windows.Handle(inFile.Fd())
	var mode uint32
	isConsole := windows.GetConsoleMode(inH, &mode) == nil

	if !isConsole || wakeEvt == 0 {
		for {
			t.mu.Lock()
			if !t.waitPausedLocked() {
				t.mu.Unlock()
				return 0, io.EOF
			}
			gen := t.pauseGen
			t.reading = true
			t.mu.Unlock()

			n, err := inFile.Read(p)

			t.mu.Lock()
			t.reading = false
			closed := t.closed.Load()
			paused := t.paused
			genChanged := t.pauseGen != gen
			t.mu.Unlock()

			if n > 0 {
				return n, nil
			}
			if closed {
				return 0, io.EOF
			}
			if err != nil && (paused || genChanged) {
				continue
			}
			return n, err
		}
	}

	// Put wakeEvt at index 0 so WaitForMultipleObjects always prioritizes wakeEvt
	// (pause / close) over a concurrently ready console input handle.
	handles := []windows.Handle{wakeEvt, inH}
	var recs [64]consoleInputRecord
	for {
		if !t.waitIfPaused() {
			return 0, io.EOF
		}

		waitMS := uint32(windows.INFINITE)
		if len(t.auxPending) > 0 || t.pendingSurrogate != 0 {
			now := time.Now()
			if len(t.auxPending) > 0 && t.canFlushAux() {
				t.flushAux()
				if len(t.pending) > 0 {
					return t.drainPending(p), nil
				}
			} else if rem := t.auxFlushRemaining(now); rem <= 0 {
				t.forceFlushAux()
				if len(t.pending) > 0 {
					return t.drainPending(p), nil
				}
			} else {
				ms := int64((rem + time.Millisecond - 1) / time.Millisecond)
				waitMS = uint32(max(int64(1), ms))
			}
		}

		ev, err := windows.WaitForMultipleObjects(handles, false, waitMS)
		if err != nil {
			if t.isClosed() {
				return 0, io.EOF
			}
			return 0, err
		}
		if ev == uint32(windows.WAIT_TIMEOUT) {
			if (len(t.auxPending) > 0 || t.pendingSurrogate != 0) && t.auxFlushRemaining(time.Now()) <= 0 {
				t.forceFlushAux()
				if len(t.pending) > 0 {
					return t.drainPending(p), nil
				}
			}
			continue
		}
		if ev == uint32(windows.WAIT_OBJECT_0) {
			t.mu.Lock()
			if t.closed.Load() {
				t.mu.Unlock()
				return 0, io.EOF
			}
			if !t.paused && t.wakeEvt != 0 {
				_ = windows.ResetEvent(t.wakeEvt)
			}
			t.mu.Unlock()
			continue
		}
		if ev != uint32(windows.WAIT_OBJECT_0+1) {
			continue
		}

		// Re-check pause/close before reading from inH so a concurrent PauseInput
		// never loses console input bytes to this reader.
		t.mu.Lock()
		if t.closed.Load() {
			t.mu.Unlock()
			return 0, io.EOF
		}
		if t.paused {
			t.mu.Unlock()
			continue
		}
		gen := t.pauseGen
		t.reading = true
		t.mu.Unlock()

		var count uint32
		ok, _, callErr := procReadConsoleInputW.Call(
			uintptr(inH),
			uintptr(unsafe.Pointer(&recs[0])),
			uintptr(len(recs)),
			uintptr(unsafe.Pointer(&count)),
		)

		t.mu.Lock()
		t.reading = false
		closed := t.closed.Load()
		paused := t.paused
		genChanged := t.pauseGen != gen
		t.mu.Unlock()

		if ok == 0 {
			if closed {
				return 0, io.EOF
			}
			if paused || genChanged {
				continue
			}
			return 0, callErr
		}
		now := time.Now()
		for i := range count {
			t.processInputRecord(&recs[i], now)
		}
		if len(t.auxPending) > 0 && t.canFlushAux() {
			t.flushAux()
		}
		if len(t.pending) > 0 {
			return t.drainPending(p), nil
		}
	}
}

func (t *windowsTerminal) Write(p []byte) (int, error) {
	if t.closed.Load() {
		return 0, os.ErrClosed
	}
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if t.closed.Load() {
		return 0, os.ErrClosed
	}
	if t.out == nil {
		return 0, os.ErrInvalid
	}
	return t.out.Write(p)
}

func (t *windowsTerminal) waitReadersOnClose(inFile *os.File) bool {
	done := make(chan struct{})
	go func() {
		t.readWG.Wait()
		close(done)
	}()

	select {
	case <-done:
		return true
	default:
	}

	deadline := time.NewTimer(defaultFlushGrace)
	defer deadline.Stop()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return true
		case <-deadline.C:
			return false
		case <-ticker.C:
			if inFile != nil {
				t.mu.Lock()
				reading := t.reading
				t.mu.Unlock()
				if reading {
					_ = windows.CancelIoEx(windows.Handle(inFile.Fd()), nil)
					runtime.KeepAlive(inFile)
				}
			}
		}
	}
}

func (t *windowsTerminal) Close() error {
	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		return nil
	}
	t.closed.Store(true)
	close(t.stopCh)
	ackCh := t.pauseAckCh
	t.pauseAckCh = nil
	wakeEvt := t.wakeEvt
	t.wakeEvt = 0
	inFile := t.in
	reading := t.reading
	var ownedIn, ownedOut *os.File
	if t.ownsIn {
		ownedIn = t.in
		t.ownsIn = false
	}
	if t.ownsOut {
		ownedOut = t.out
		t.ownsOut = false
	}
	t.mu.Unlock()

	if ackCh != nil {
		close(ackCh)
	}
	if wakeEvt != 0 {
		_ = windows.SetEvent(wakeEvt)
	}
	if reading && inFile != nil {
		_ = windows.CancelIoEx(windows.Handle(inFile.Fd()), nil)
		runtime.KeepAlive(inFile)
	}

	readersDone := t.waitReadersOnClose(inFile)

	t.transMu.Lock()
	err := t.restoreUnderTransMu()
	t.transMu.Unlock()

	closeHandles := func() {
		if ownedIn != nil || ownedOut != nil {
			t.fdMu.Lock()
			if ownedIn != nil {
				_ = ownedIn.Close()
			}
			if ownedOut != nil {
				_ = ownedOut.Close()
			}
			t.fdMu.Unlock()
		}
		if wakeEvt != 0 {
			_ = windows.CloseHandle(wakeEvt)
		}
	}
	if readersDone {
		closeHandles()
	} else if ownedIn != nil || ownedOut != nil || wakeEvt != 0 {
		go func() {
			t.readWG.Wait()
			closeHandles()
		}()
	}
	return err
}
