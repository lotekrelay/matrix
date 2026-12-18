//go:build unix

package matrix

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/signal"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// OpenTTY wraps the given OS input and output file descriptors in a platform-native raw [Terminal].
func OpenTTY(in, out *os.File) (Terminal, error) {
	return newUnixTerminal(in, out)
}

type unixTerminal struct {
	terminalBase
	in             *os.File
	out            *os.File
	ownsIn         bool
	ownsOut        bool
	orig           *unix.Termios
	withoutSignals bool
	sigActive      bool
	sigLoopStarted bool
	sigCh          chan os.Signal
	endCh          chan os.Signal
	ended          atomic.Bool
	stopCh         chan struct{}
	wakeR          *os.File
	wakeW          *os.File
	readWG         sync.WaitGroup
	inputPaused    atomic.Bool
	pauseAckCh     chan struct{}
	resumeCh       chan struct{}
	closed         atomic.Bool

	outMu     sync.Mutex
	transMu   sync.Mutex
	fdMu      sync.RWMutex
	rawActive atomic.Bool
	gated     atomic.Bool
	held      atomic.Bool

	inline       atomic.Bool
	inlineParked atomic.Bool
}

var endSignals = [...]os.Signal{unix.SIGTERM, unix.SIGHUP, unix.SIGINT}

// wakeSignaled is the wake-pipe byte that ends Read because one of endSignals arrived.
const wakeSignaled = 3

const defaultEndGrace = 3 * time.Second

var errTerminalEnded = errors.New("matrix: terminal was handed back to the shell on a process termination signal")

var saveCursorBytes = []byte(seqSaveCursor)

func isFileTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), ioctlReadTermios)
	return err == nil
}

func openTTYInput() (*os.File, bool) {
	return openTTYStreamFallback(os.Stdin, "/dev/tty", os.O_RDONLY)
}

func openOwnedTTY(in, out *os.File, ownsIn, ownsOut bool) (Terminal, error) {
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

func openDefaultTTY() (Terminal, error) {
	in, ownsIn := openTTYInput()
	out, ownsOut := openTTYStreamFallback(os.Stdout, "/dev/tty", os.O_WRONLY)
	return openOwnedTTY(in, out, ownsIn, ownsOut)
}

func newUnixTerminal(in, out *os.File) (*unixTerminal, error) {
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		wakeR, wakeW = nil, nil
	}
	t := &unixTerminal{
		in:       in,
		out:      out,
		sigCh:    make(chan os.Signal, 8),
		endCh:    make(chan os.Signal, 4),
		stopCh:   make(chan struct{}),
		wakeR:    wakeR,
		wakeW:    wakeW,
		resumeCh: make(chan struct{}),
	}
	t.initBase(DetectCapabilities(), 8, func(seq string) error {
		_, err := t.writeControl(seq)
		return err
	}, t.writeIfLive)
	t.onAlt = func(enabled bool) { t.inline.Store(!enabled) }
	return t, nil
}

func (t *unixTerminal) TTYFiles() (*os.File, *os.File) {
	return t.in, t.out
}

func (t *unixTerminal) SetWithoutSignals(without bool) {
	t.mu.Lock()
	t.withoutSignals = without
	t.mu.Unlock()
}

func (t *unixTerminal) writeControl(seq string) (int, error) {
	if !t.rawActive.Load() || t.ended.Load() || t.closed.Load() {
		return 0, nil
	}
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if !t.rawActive.Load() || t.ended.Load() || t.closed.Load() || t.out == nil {
		return 0, nil
	}
	return t.out.WriteString(seq)
}

func (t *unixTerminal) writeIfLive(seq string) error {
	if t.held.Load() || t.ended.Load() || t.closed.Load() {
		return nil
	}
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if t.held.Load() || t.ended.Load() || t.closed.Load() || t.out == nil {
		return nil
	}
	_, err := t.out.WriteString(seq)
	return err
}

func (t *unixTerminal) writeEnterSeqUnderTransMu(seq string) {
	if seq == "" || t.out == nil {
		return
	}
	var abandoned atomic.Bool
	if !waitBounded(restoreWriteGrace, func() {
		t.outMu.Lock()
		defer t.outMu.Unlock()
		if abandoned.Load() || !t.rawActive.Load() || t.ended.Load() || t.closed.Load() || t.out == nil {
			return
		}
		_, _ = t.out.WriteString(seq)
	}) {
		abandoned.Store(true)
	}
}

func (t *unixTerminal) activateSignalsLocked() {
	if t.withoutSignals || t.sigActive {
		return
	}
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

func (t *unixTerminal) EnterRaw() error {
	t.transMu.Lock()
	defer t.transMu.Unlock()
	seq, _, err := t.enterRaw(false)
	if err != nil {
		return err
	}
	if seq != "" {
		t.writeEnterSeqUnderTransMu(seq)
	}
	return nil
}

// enterRaw performs the termios and modeTracker transition to raw mode.
// Caller must hold t.transMu.
func (t *unixTerminal) enterRaw(requireSigActive bool) (seq string, ok bool, err error) {
	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		return "", false, os.ErrClosed
	}
	if t.ended.Load() {
		t.mu.Unlock()
		return "", false, errTerminalEnded
	}
	if requireSigActive && !t.sigActive {
		t.mu.Unlock()
		return "", false, nil
	}
	if t.modes.Raw {
		if !requireSigActive {
			t.activateSignalsLocked()
		}
		t.rawActive.Store(true)
		t.mu.Unlock()
		return "", true, nil
	}
	if t.in == nil {
		t.mu.Unlock()
		return "", false, os.ErrInvalid
	}
	in := t.in
	plain := t.caps.ColorProfile == ProfilePlain
	hasOrig := t.orig != nil
	var savedOrig unix.Termios
	if hasOrig {
		savedOrig = *t.orig
	}
	t.mu.Unlock()

	fd := int(in.Fd())
	orig := savedOrig
	if !hasOrig {
		cur, err := unix.IoctlGetTermios(fd, ioctlReadTermios)
		if err != nil {
			runtime.KeepAlive(in)
			return "", false, err
		}
		orig = *cur
	}

	raw := orig
	raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	if !plain {
		raw.Oflag &^= unix.OPOST
	}
	raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.ISIG | unix.IEXTEN
	raw.Cflag &^= unix.CSIZE | unix.PARENB
	raw.Cflag |= unix.CS8
	raw.Cc[unix.VMIN] = 1
	raw.Cc[unix.VTIME] = 0

	if err := unix.IoctlSetTermios(fd, ioctlWriteTermios, &raw); err != nil {
		runtime.KeepAlive(in)
		return "", false, err
	}
	runtime.KeepAlive(in)

	t.mu.Lock()
	if t.closed.Load() || t.ended.Load() || (requireSigActive && !t.sigActive) {
		closed := t.closed.Load()
		ended := t.ended.Load()
		t.mu.Unlock()
		_ = unix.IoctlSetTermios(int(in.Fd()), ioctlWriteTermios, &orig)
		runtime.KeepAlive(in)
		if closed {
			return "", false, os.ErrClosed
		}
		if ended {
			return "", false, errTerminalEnded
		}
		return "", false, nil
	}
	if t.orig == nil {
		saved := orig
		t.orig = &saved
	}
	seq = t.modes.beginEnter(t.caps)
	if !requireSigActive {
		t.activateSignalsLocked()
	}
	t.rawActive.Store(true)
	t.mu.Unlock()
	return seq, true, nil
}

type unixRestorePlan struct {
	active        bool
	seq           string
	inlineNewline bool
	inlineUnpark  bool
	in            *os.File
	out           *os.File
	orig          unix.Termios
	hadOrig       bool
}

func (t *unixTerminal) planRestoreLocked(inlineNewline, inlineUnpark bool) unixRestorePlan {
	t.rawActive.Store(false)
	if !t.modes.Raw {
		if inlineNewline || inlineUnpark {
			t.inlineParked.Store(false)
		}
		return unixRestorePlan{}
	}
	plain := t.caps.ColorProfile == ProfilePlain
	plan := unixRestorePlan{
		active: true,
		seq:    t.modes.endRestore(t.caps.SyncHold),
		in:     t.in,
		out:    t.out,
	}
	if !t.modes.AltScreen {
		plan.inlineNewline = inlineNewline
		plan.inlineUnpark = inlineUnpark && !plain
	} else if inlineNewline || inlineUnpark {
		t.inlineParked.Store(false)
	}
	if t.orig != nil {
		plan.orig = *t.orig
		plan.hadOrig = true
	}
	return plan
}

func (t *unixTerminal) executeRestore(plan unixRestorePlan) error {
	if !plan.active {
		return nil
	}
	if (plan.seq != "" || plan.inlineNewline || plan.inlineUnpark) && plan.out != nil {
		// An output that has stopped draining (a stalled PTY, SSH session or pipe)
		// blocks this write, possibly behind a frame write that will never return.
		// The shell must still get its line editing back.
		var abandoned atomic.Bool
		if !waitBounded(restoreWriteGrace, func() {
			t.outMu.Lock()
			defer t.outMu.Unlock()
			if abandoned.Load() {
				return
			}
			prefix := ""
			if plan.inlineUnpark || plan.inlineNewline {
				parked := t.inlineParked.Swap(false)
				if parked && plan.inlineUnpark {
					prefix = seqRestoreCursor
				}
				if plan.inlineNewline {
					prefix += "\r\n"
				}
			}
			if full := prefix + plan.seq; full != "" {
				_, _ = plan.out.WriteString(full)
			}
		}) {
			abandoned.Store(true)
			if plan.inlineUnpark || plan.inlineNewline {
				t.inlineParked.Store(false)
			}
		}
	} else if plan.inlineUnpark || plan.inlineNewline {
		t.inlineParked.Store(false)
	}

	if plan.hadOrig && plan.in != nil {
		err := unix.IoctlSetTermios(int(plan.in.Fd()), ioctlWriteTermios, &plan.orig)
		runtime.KeepAlive(plan.in)
		return err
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
			timer := time.NewTimer(defaultEndGrace)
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
	if t.closed.Load() || t.wakeW == nil {
		t.mu.Unlock()
		return false
	}
	wakeW := t.wakeW
	t.mu.Unlock()
	_, err := wakeW.Write([]byte{wakeSignaled})
	return err == nil
}

func (t *unixTerminal) handBack(sig os.Signal) {
	t.ended.Store(true)

	t.transMu.Lock()
	t.mu.Lock()
	plan := t.planRestoreLocked(true, true)
	if t.sigActive {
		signal.Stop(t.sigCh)
		signal.Stop(t.endCh)
		t.sigActive = false
	}
	t.mu.Unlock()

	_ = t.executeRestore(plan)
	t.transMu.Unlock()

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
	t.transMu.Lock()
	defer t.transMu.Unlock()
	t.mu.Lock()
	if t.closed.Load() || t.ended.Load() || !t.sigActive {
		t.mu.Unlock()
		return
	}
	if t.gated.Load() {
		t.held.Store(true)
	}
	plan := t.planRestoreLocked(false, true)
	t.mu.Unlock()

	_ = t.executeRestore(plan)
	_ = unix.Kill(os.Getpid(), unix.SIGSTOP)
}

func (t *unixTerminal) resume() {
	t.transMu.Lock()
	seq, ok, err := t.enterRaw(true)
	if err == nil && ok && seq != "" {
		t.writeEnterSeqUnderTransMu(seq)
	}
	t.transMu.Unlock()
	if err != nil || !ok || !t.rawActive.Load() || t.closed.Load() || t.ended.Load() {
		return
	}
	t.emitCurrentSize(true)
}

func (t *unixTerminal) GateOutputOnSuspend() {
	t.gated.Store(true)
}

func (t *unixTerminal) ResumeOutput() {
	t.held.Store(false)
}

func (t *unixTerminal) PauseInput() {
	t.mu.Lock()
	if t.closed.Load() || t.inputPaused.Load() {
		t.mu.Unlock()
		return
	}
	ackCh := make(chan struct{})
	t.pauseAckCh = ackCh
	t.resumeCh = make(chan struct{})
	t.inputPaused.Store(true)
	wakeW := t.wakeW
	stopCh := t.stopCh
	t.mu.Unlock()

	if wakeW != nil {
		_, _ = wakeW.Write([]byte{2})
		timer := time.NewTimer(50 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ackCh:
		case <-stopCh:
		case <-timer.C:
		}
	}
}

func (t *unixTerminal) ResumeInput() {
	t.mu.Lock()
	if !t.inputPaused.Swap(false) {
		t.mu.Unlock()
		return
	}
	ackCh := t.pauseAckCh
	t.pauseAckCh = nil
	ch := t.resumeCh
	t.resumeCh = nil
	t.mu.Unlock()
	if ackCh != nil {
		close(ackCh)
	}
	if ch != nil {
		close(ch)
	}
}

func (t *unixTerminal) emitCurrentSize(resumed bool) {
	if w, h, err := t.Size(); err == nil {
		sendLatestResize(t.resizeCh, ResizeEvent{Width: w, Height: h, Resumed: resumed})
	} else if resumed {
		sendLatestResize(t.resizeCh, ResizeEvent{Resumed: true})
	}
}

func (t *unixTerminal) restoreUnderTransMu() error {
	t.mu.Lock()
	if t.sigActive {
		signal.Stop(t.sigCh)
		signal.Stop(t.endCh)
		t.sigActive = false
	}
	plan := t.planRestoreLocked(false, false)
	t.mu.Unlock()
	return t.executeRestore(plan)
}

func (t *unixTerminal) Restore() error {
	t.transMu.Lock()
	defer t.transMu.Unlock()
	return t.restoreUnderTransMu()
}

func (t *unixTerminal) Size() (int, int, error) {
	t.fdMu.RLock()
	if t.closed.Load() {
		t.fdMu.RUnlock()
		return 80, 24, os.ErrClosed
	}
	var ws *unix.Winsize
	err := os.ErrInvalid
	if t.out != nil {
		ws, err = unix.IoctlGetWinsize(int(t.out.Fd()), unix.TIOCGWINSZ)
		runtime.KeepAlive(t.out)
	}
	if err != nil && t.in != nil {
		ws, err = unix.IoctlGetWinsize(int(t.in.Fd()), unix.TIOCGWINSZ)
		runtime.KeepAlive(t.in)
	}
	t.fdMu.RUnlock()
	if err != nil {
		return 80, 24, err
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

func waitTTYReadablePoll(inFd, wakeFd int) (inReady, wakeReady, inInvalid bool, err error) {
	fds := []unix.PollFd{
		{Fd: int32(inFd), Events: unix.POLLIN},
		{Fd: int32(wakeFd), Events: unix.POLLIN},
	}
	for {
		_, err = unix.Poll(fds, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return false, false, false, err
		}
		wakeReady = fds[1].Revents != 0
		inInvalid = fds[0].Revents&unix.POLLNVAL != 0
		inReady = fds[0].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0
		return inReady, wakeReady, inInvalid, nil
	}
}

func (t *unixTerminal) Read(p []byte) (int, error) {
	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		return 0, io.EOF
	}
	t.readWG.Add(1)
	wakeR := t.wakeR
	wakeFd := -1
	if wakeR != nil {
		wakeFd = int(wakeR.Fd())
	}
	inFile := t.in
	t.mu.Unlock()
	defer t.readWG.Done()
	defer runtime.KeepAlive(wakeR)
	defer runtime.KeepAlive(inFile)

	if wakeFd < 0 {
		return inFile.Read(p)
	}

	inFd := -1
	if inFile != nil {
		inFd = int(inFile.Fd())
	}
	for {
		inReady, wakeReady, inInvalid, err := waitTTYReadable(inFd, wakeFd)
		if err != nil {
			return 0, err
		}
		if wakeReady {
			var cmd [8]byte
			n, _ := wakeR.Read(cmd[:])
			for i := range n {
				switch cmd[i] {
				case 1:
					return 0, io.EOF
				case wakeSignaled:
					return 0, errInputSignaled
				}
			}
			if t.inputPaused.Load() {
				t.mu.Lock()
				if !t.inputPaused.Load() {
					t.mu.Unlock()
					continue
				}
				if t.pauseAckCh != nil {
					close(t.pauseAckCh)
					t.pauseAckCh = nil
				}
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
			if t.closed.Load() {
				return 0, io.EOF
			}
			continue
		}
		if inReady {
			n, err := inFile.Read(p)
			if n == 0 && err == nil && inInvalid {
				err = unix.EBADF
			}
			return n, err
		}
	}
}

func (t *unixTerminal) Write(p []byte) (int, error) {
	if t.closed.Load() {
		return 0, os.ErrClosed
	}
	if t.held.Load() || t.ended.Load() {
		return len(p), nil
	}
	t.outMu.Lock()
	defer t.outMu.Unlock()
	if t.closed.Load() {
		return 0, os.ErrClosed
	}
	if t.held.Load() || t.ended.Load() {
		return len(p), nil
	}
	if t.out == nil {
		return 0, os.ErrInvalid
	}
	if t.inline.Load() && !t.inlineParked.Load() && bytes.Contains(p, saveCursorBytes) {
		t.inlineParked.Store(true)
	}
	return t.out.Write(p)
}

func (t *unixTerminal) Close() error {
	t.mu.Lock()
	if t.closed.Load() {
		t.mu.Unlock()
		return nil
	}
	t.closed.Store(true)
	close(t.stopCh)
	ackCh := t.pauseAckCh
	t.pauseAckCh = nil
	wakeR, wakeW := t.wakeR, t.wakeW
	t.wakeR, t.wakeW = nil, nil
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
	if wakeW != nil {
		_, _ = wakeW.Write([]byte{1})
		_ = wakeW.Close()
	}
	t.readWG.Wait()
	if wakeR != nil {
		_ = wakeR.Close()
	}

	t.transMu.Lock()
	err := t.restoreUnderTransMu()
	t.transMu.Unlock()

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
	return err
}
