//go:build unix

package matrix

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

type unixTerminal struct {
	in             *os.File
	out            *os.File
	ownsIn         bool
	ownsOut        bool
	orig           *unix.Termios
	mu             sync.Mutex
	modes          modeTracker
	caps           Capabilities
	withoutSignals bool
	sigActive      bool
	sigLoopStarted bool
	resizeCh       chan ResizeEvent
	sigCh          chan os.Signal
	endCh          chan os.Signal
	endGrace       time.Duration
	ended          atomic.Bool
	stopCh         chan struct{}
	wakeR          *os.File
	wakeW          *os.File
	readWG         sync.WaitGroup
	inputPaused    atomic.Bool
	pauseAckCh     chan struct{}
	resumeCh       chan struct{}
	closed         bool

	outMu sync.Mutex
	gated bool
	held  bool

	inline       atomic.Bool
	inlineParked bool
}

var stopProcess atomic.Pointer[func()]

var endSignals = [...]os.Signal{unix.SIGTERM, unix.SIGHUP, unix.SIGINT}

// wakeSignaled is the wake-pipe byte that ends Read because one of endSignals arrived.
const wakeSignaled = 3

const defaultEndGrace = 3 * time.Second

var raiseSignal atomic.Pointer[func(os.Signal)]

var errTerminalEnded = errors.New("matrix: terminal was handed back to the shell on a process termination signal")

var saveCursorBytes = []byte(seqSaveCursor)

func isFileTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), ioctlReadTermios)
	return err == nil
}

func openDefaultTTY() (Terminal, error) {
	in := os.Stdin
	out := os.Stdout
	ownsIn := false
	if !isFileTTY(in) {
		if tty, err := os.OpenFile("/dev/tty", os.O_RDONLY, 0); err == nil {
			in = tty
			ownsIn = true
		}
	}
	ownsOut := false
	if !isFileTTY(out) {
		if tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
			out = tty
			ownsOut = true
		}
	}
	t, err := newUnixTerminal(in, out)
	if err != nil {
		if ownsIn {
			_ = in.Close()
		}
		if ownsOut {
			_ = out.Close()
		}
		return nil, err
	}
	t.ownsIn = ownsIn
	t.ownsOut = ownsOut
	return t, nil
}

// OpenTTY wraps the given OS input and output file descriptors in a platform-native raw [Terminal].
func OpenTTY(in, out *os.File) (Terminal, error) {
	return newUnixTerminal(in, out)
}

func newUnixTerminal(in, out *os.File) (*unixTerminal, error) {
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		wakeR, wakeW = nil, nil
	}
	return &unixTerminal{
		in:         in,
		out:        out,
		modes:      newModeTracker(true),
		caps:       DetectCapabilities(),
		resizeCh:   make(chan ResizeEvent, 8),
		sigCh:      make(chan os.Signal, 8),
		endCh:      make(chan os.Signal, 4),
		endGrace:   defaultEndGrace,
		stopCh:     make(chan struct{}),
		wakeR:      wakeR,
		wakeW:      wakeW,
		pauseAckCh: make(chan struct{}, 1),
		resumeCh:   make(chan struct{}),
	}, nil
}

func (t *unixTerminal) TTYFiles() (*os.File, *os.File) {
	return t.in, t.out
}

func (t *unixTerminal) SetWithoutSignals(without bool) {
	t.mu.Lock()
	t.withoutSignals = without
	t.mu.Unlock()
}

func (t *unixTerminal) syncModesLocked() {
	if !t.modes.Raw {
		return
	}
	if seq := t.modes.syncCapabilities(t.caps); seq != "" {
		_, _ = t.writeControl(seq)
	}
}

func (t *unixTerminal) SetAltScreen(enabled bool) {
	t.mu.Lock()
	t.modes.AltScreen = enabled
	t.inline.Store(!enabled)
	t.syncModesLocked()
	t.mu.Unlock()
}

func (t *unixTerminal) SetMouseMode(mode MouseMode) {
	t.mu.Lock()
	t.modes.Mouse = mode
	t.syncModesLocked()
	t.mu.Unlock()
}

func (t *unixTerminal) SetBracketedPaste(enabled bool) {
	t.mu.Lock()
	t.modes.BracketedPaste = enabled
	t.syncModesLocked()
	t.mu.Unlock()
}

func (t *unixTerminal) SetFocusReporting(enabled bool) {
	t.mu.Lock()
	t.modes.FocusReporting = enabled
	t.syncModesLocked()
	t.mu.Unlock()
}

func (t *unixTerminal) SetKittyKeyboardFlags(flags int) {
	t.mu.Lock()
	t.modes.KittyFlags = flags
	t.syncModesLocked()
	t.mu.Unlock()
}

func (t *unixTerminal) Capabilities() Capabilities {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps
}

func (t *unixTerminal) ApplyCapabilities(caps Capabilities) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if caps.CellWidthPx == 0 && t.caps.CellWidthPx > 0 {
		caps.CellWidthPx = t.caps.CellWidthPx
	}
	if caps.CellHeightPx == 0 && t.caps.CellHeightPx > 0 {
		caps.CellHeightPx = t.caps.CellHeightPx
	}
	t.caps = caps
	t.syncModesLocked()
}

func (t *unixTerminal) writeControl(seq string) (int, error) {
	t.outMu.Lock()
	defer t.outMu.Unlock()
	return t.out.WriteString(seq)
}

func (t *unixTerminal) writeIfLive(seq string) error {
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if t.held || t.ended.Load() {
		return nil
	}
	_, err := t.out.WriteString(seq)
	return err
}

func (t *unixTerminal) EnterRaw() error {
	t.mu.Lock()
	if err := t.enterRawLocked(); err != nil {
		t.mu.Unlock()
		return err
	}
	if !t.withoutSignals && !t.sigActive {
		signal.Notify(t.sigCh, unix.SIGWINCH, unix.SIGTSTP, unix.SIGCONT)
		for _, sig := range endSignals {
			if !signal.Ignored(sig) {
				signal.Notify(t.endCh, sig)
			}
		}
		t.sigActive = true
		if !t.sigLoopStarted {
			t.sigLoopStarted = true
			go t.signalLoop()
		}
	}
	t.mu.Unlock()
	return nil
}

func (t *unixTerminal) enterRawLocked() error {
	if t.modes.Raw {
		return nil
	}
	if t.ended.Load() {
		return errTerminalEnded
	}
	fd := int(t.in.Fd())
	orig, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
	if err != nil {
		return err
	}
	if t.orig == nil {
		saved := *orig
		t.orig = &saved
	}

	raw := *orig
	raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	raw.Oflag &^= unix.OPOST
	raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Cflag &^= unix.CSIZE | unix.PARENB
	raw.Cflag |= unix.CS8
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0

	if err := unix.IoctlSetTermios(fd, ioctlWriteTermios, &raw); err != nil {
		return err
	}
	seq := t.modes.beginEnter(t.caps)
	_, _ = t.writeControl(seq)
	return nil
}

// restoreWriteGrace bounds how long restoring the terminal waits to send its
// closing control sequences before it puts the tty back in cooked mode anyway.
const restoreWriteGrace = 250 * time.Millisecond

func (t *unixTerminal) restoreLocked() error {
	seq := t.modes.endRestore(t.caps.SyncHold)
	if seq == "" {
		return nil
	}
	// An output that has stopped draining (a stalled PTY, SSH session or pipe)
	// blocks this write, possibly behind a frame write that will never return.
	// The shell must still get its line editing back.
	sent := make(chan struct{})
	go func() {
		defer close(sent)
		_, _ = t.writeControl(seq)
	}()
	grace := time.NewTimer(restoreWriteGrace)
	select {
	case <-sent:
	case <-grace.C:
	}
	grace.Stop()

	if t.orig != nil {
		return unix.IoctlSetTermios(int(t.in.Fd()), ioctlWriteTermios, t.orig)
	}
	return nil
}

func (t *unixTerminal) signalLoop() {
	var (
		endSig os.Signal
		force  <-chan time.Time
	)
	for {
		select {
		case <-t.stopCh:
			return
		case sig := <-t.sigCh:
			switch sig {
			case unix.SIGWINCH:
				t.emitCurrentSize(false)
			case unix.SIGTSTP:
				t.suspend()
			case unix.SIGCONT:
				t.resume()
			}
		case sig := <-t.endCh:
			if endSig != nil || !t.endInput() {
				t.handBack(sig)
				return
			}
			endSig = sig
			timer := time.NewTimer(t.endGrace)
			defer timer.Stop()
			force = timer.C
		case <-force:
			t.handBack(endSig)
			return
		}
	}
}

func (t *unixTerminal) endInput() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.wakeW == nil {
		return false
	}
	_, err := t.wakeW.Write([]byte{wakeSignaled})
	return err == nil
}

func (t *unixTerminal) handBack(sig os.Signal) {
	t.outMu.Lock()
	t.ended.Store(true)
	parked := t.inlineParked
	t.inlineParked = false
	t.outMu.Unlock()

	t.mu.Lock()
	if !t.modes.AltScreen && t.modes.Raw {
		seq := "\r\n"
		if parked {
			seq = seqRestoreCursor + seq
		}
		_, _ = t.writeControl(seq)
	}
	_ = t.restoreLocked()
	if t.sigActive {
		signal.Stop(t.sigCh)
		signal.Stop(t.endCh)
		t.sigActive = false
	}
	t.mu.Unlock()

	if raise := raiseSignal.Load(); raise != nil {
		(*raise)(sig)
		return
	}
	if s, ok := sig.(unix.Signal); ok {
		_ = unix.Kill(os.Getpid(), s)
	}
}

func (t *unixTerminal) SuspendProcess() error {
	t.mu.Lock()
	noSig := t.withoutSignals
	t.mu.Unlock()
	if noSig {
		return nil
	}
	t.suspend()
	return nil
}

func (t *unixTerminal) suspend() {
	t.outMu.Lock()
	if t.gated {
		t.held = true
	}
	parked := t.inlineParked
	t.inlineParked = false
	t.outMu.Unlock()

	t.mu.Lock()
	if parked && !t.modes.AltScreen && t.modes.Raw {
		_, _ = t.writeControl(seqRestoreCursor)
	}
	_ = t.restoreLocked()
	t.mu.Unlock()
	if stop := stopProcess.Load(); stop != nil {
		(*stop)()
		return
	}
	_ = unix.Kill(os.Getpid(), unix.SIGSTOP)
}

func (t *unixTerminal) resume() {
	if t.ended.Load() {
		return
	}
	t.mu.Lock()
	_ = t.enterRawLocked()
	t.mu.Unlock()
	t.emitCurrentSize(true)
}

func (t *unixTerminal) GateOutputOnSuspend() {
	t.outMu.Lock()
	t.gated = true
	t.outMu.Unlock()
}

func (t *unixTerminal) ResumeOutput() {
	t.outMu.Lock()
	t.held = false
	t.outMu.Unlock()
}

func (t *unixTerminal) PauseInput() {
	t.mu.Lock()
	if t.closed || t.inputPaused.Load() {
		t.mu.Unlock()
		return
	}
	t.resumeCh = make(chan struct{})
	t.inputPaused.Store(true)
	wakeW := t.wakeW
	t.mu.Unlock()

	if wakeW != nil {
		_, _ = wakeW.Write([]byte{2})
		select {
		case <-t.pauseAckCh:
		case <-time.After(50 * time.Millisecond):
		}
	}
}

func (t *unixTerminal) ResumeInput() {
	t.mu.Lock()
	if !t.inputPaused.Swap(false) {
		t.mu.Unlock()
		return
	}
	ch := t.resumeCh
	t.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func (t *unixTerminal) emitCurrentSize(resumed bool) {
	if w, h, err := t.Size(); err == nil {
		sendLatestResize(t.resizeCh, ResizeEvent{Width: w, Height: h, Resumed: resumed})
	}
}

func (t *unixTerminal) Restore() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.sigActive {
		signal.Stop(t.sigCh)
		signal.Stop(t.endCh)
		t.sigActive = false
	}
	return t.restoreLocked()
}

func (t *unixTerminal) Size() (int, int, error) {
	ws, err := unix.IoctlGetWinsize(int(t.out.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		ws, err = unix.IoctlGetWinsize(int(t.in.Fd()), unix.TIOCGWINSZ)
		if err != nil {
			return 80, 24, err
		}
	}
	w, h := int(ws.Col), int(ws.Row)
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	if ws.Xpixel > 0 && ws.Ypixel > 0 {
		t.mu.Lock()
		t.caps.CellWidthPx = int(ws.Xpixel) / w
		t.caps.CellHeightPx = int(ws.Ypixel) / h
		t.mu.Unlock()
	}
	return w, h, nil
}

func (t *unixTerminal) Read(p []byte) (int, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return 0, io.EOF
	}
	t.readWG.Add(1)
	wakeFd := int32(-1)
	if t.wakeR != nil {
		wakeFd = int32(t.wakeR.Fd())
	}
	inFile := t.in
	t.mu.Unlock()
	defer t.readWG.Done()

	if wakeFd < 0 {
		return inFile.Read(p)
	}

	fds := []unix.PollFd{
		{Fd: int32(inFile.Fd()), Events: unix.POLLIN},
		{Fd: wakeFd, Events: unix.POLLIN},
	}
	for {
		_, err := unix.Poll(fds, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return 0, err
		}
		if fds[1].Revents != 0 {
			var cmd [8]byte
			n, _ := t.wakeR.Read(cmd[:])
			for i := range n {
				switch cmd[i] {
				case 1:
					return 0, io.EOF
				case wakeSignaled:
					return 0, errInputSignaled
				}
			}
			if t.inputPaused.Load() {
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
					continue
				case <-stopCh:
					return 0, io.EOF
				}
			}
			if t.closed {
				return 0, io.EOF
			}
			continue
		}
		if fds[0].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
			n, err := inFile.Read(p)
			if n == 0 && err == nil && fds[0].Revents&unix.POLLNVAL != 0 {
				err = unix.EBADF
			}
			return n, err
		}
	}
}

func (t *unixTerminal) Write(p []byte) (int, error) {
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if t.held || t.ended.Load() {
		return len(p), nil
	}
	if t.inline.Load() && !t.inlineParked && bytes.Contains(p, saveCursorBytes) {
		t.inlineParked = true
	}
	return t.out.Write(p)
}

func (t *unixTerminal) ResizeCh() <-chan ResizeEvent {
	return t.resizeCh
}

func (t *unixTerminal) ColorProfile() ColorProfile {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.caps.ColorProfile
}

func (t *unixTerminal) SetTitle(title string) error {
	return t.writeIfLive(formatWindowTitle(title))
}

func (t *unixTerminal) CopyClipboard(text string) error {
	t.mu.Lock()
	osc52 := t.caps.OSC52
	t.mu.Unlock()
	if !osc52 {
		return nil
	}
	return t.writeIfLive(formatOSC52Selection("c", text))
}

func (t *unixTerminal) CopyPrimaryClipboard(text string) error {
	t.mu.Lock()
	osc52 := t.caps.OSC52
	t.mu.Unlock()
	if !osc52 {
		return nil
	}
	return t.writeIfLive(formatOSC52Selection("p", text))
}

func (t *unixTerminal) Close() error {
	t.mu.Lock()
	var wakeR, wakeW, ownedIn, ownedOut *os.File
	justClosed := false
	if !t.closed {
		t.closed = true
		justClosed = true
		close(t.stopCh)
		wakeR, wakeW = t.wakeR, t.wakeW
		t.wakeR, t.wakeW = nil, nil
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
		if wakeW != nil {
			_, _ = wakeW.Write([]byte{1})
			_ = wakeW.Close()
		}
		t.readWG.Wait()
		if wakeR != nil {
			_ = wakeR.Close()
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
