//go:build unix

package matrix

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

const (
	ttyInPath  = "/dev/tty"
	ttyOutPath = "/dev/tty"
)

type unixTerminal struct {
	terminalBase
	orig           []unix.Termios // The modes of ttys before the first raw mode.
	sigActive      bool           // Guarded by transMu.
	sigLoopStarted bool
	sigCh          chan os.Signal
	endCh          chan os.Signal
	ended          atomic.Bool
	root           atomic.Pointer[Root]
	held           atomic.Bool
	stopAsked      atomic.Bool // A SIGTSTP has yet to stop the process.
	inlineParked   atomic.Bool // The cursor is up in the inline block, whose end is the saved position.
}

var endSignals = [...]os.Signal{unix.SIGTERM, unix.SIGHUP, unix.SIGINT}

const (
	defaultEndGrace  = 3 * time.Second
	defaultStopGrace = 500 * time.Millisecond
)

var errTerminalEnded = errors.New("matrix: terminal was handed back to the shell on a process termination signal")

var saveCursorBytes = []byte(seqSaveCursor)

func isFileTTY(f *os.File) bool {
	if f == nil {
		return false
	}
	_, err := unix.IoctlGetTermios(int(f.Fd()), ioctlReadTermios)
	return err == nil
}

func newTTYTerminal(in io.Reader, out io.Writer) (*unixTerminal, error) {
	t := &unixTerminal{
		sigCh: make(chan os.Signal, 8),
		endCh: make(chan os.Signal, 4),
	}
	t.resizeCh = make(chan ResizeEvent, 8)
	return t, t.initBase(t, in, out)
}

// ttys returns the terminals to put in raw mode, which can be one terminal twice.
func (t *unixTerminal) ttys() []*os.File {
	return slices.DeleteFunc([]*os.File{t.ttyIn, t.ttyOut}, func(f *os.File) bool { return f == nil })
}

func (t *unixTerminal) live() bool { return !t.held.Load() && !t.ended.Load() }

func (t *unixTerminal) onWrite(p []byte) {
	t.mu.Lock()
	inline := !t.modes.AltScreen
	t.mu.Unlock()
	if inline && !t.inlineParked.Load() && bytes.Contains(p, saveCursorBytes) {
		t.inlineParked.Store(true)
	}
}

func (t *unixTerminal) startSignals() {
	if t.withoutSignals.Load() || t.sigActive {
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

func (t *unixTerminal) onRestore() {
	if t.sigActive {
		signal.Stop(t.sigCh)
		signal.Stop(t.endCh)
		t.sigActive = false
	}
}

func (t *unixTerminal) EnterRaw() error {
	t.transMu.Lock()
	defer t.transMu.Unlock()
	if t.ended.Load() {
		return errTerminalEnded
	}
	t.startSignals()
	err := t.enterRaw()
	if err != nil {
		t.onRestore()
	}
	return err
}

func (t *unixTerminal) setRaw(plain, _ bool) error {
	ttys := t.ttys()
	if t.orig == nil {
		orig := make([]unix.Termios, len(ttys))
		for i, tty := range ttys {
			cur, err := unix.IoctlGetTermios(int(tty.Fd()), ioctlReadTermios)
			runtime.KeepAlive(tty)
			if err != nil {
				return err
			}
			orig[i] = *cur
		}
		t.orig = orig
	}
	for i, tty := range ttys {
		raw := t.orig[i]
		raw.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP | unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
		if !plain {
			raw.Oflag &^= unix.OPOST
		}
		raw.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.IEXTEN
		if !t.noInput {
			// With nothing reading the keys, Ctrl+C has to stay a signal.
			raw.Lflag &^= unix.ISIG
		}
		raw.Cflag &^= unix.CSIZE | unix.PARENB
		raw.Cflag |= unix.CS8
		raw.Cc[unix.VMIN] = 1
		raw.Cc[unix.VTIME] = 0
		if err := setTermios(tty, &raw); err != nil {
			_ = t.setCooked()
			return err
		}
	}
	return nil
}

func (t *unixTerminal) setCooked() error {
	var errs []error
	for i, tty := range t.ttys() {
		errs = append(errs, setTermios(tty, &t.orig[i]))
	}
	return errors.Join(errs...)
}

func setTermios(tty *os.File, tio *unix.Termios) error {
	defer runtime.KeepAlive(tty)
	return unix.IoctlSetTermios(int(tty.Fd()), ioctlWriteTermios, tio)
}

// giveBack restores the terminal for the shell. With handOver it also takes off what a root that
// cannot do it itself has on the terminal, and leaves the cursor on a line below an inline block. The
// caller holds transMu.
func (t *unixTerminal) giveBack(handOver bool) {
	t.mu.Lock()
	inline := handOver && !t.modes.AltScreen
	plain := t.caps.ColorProfile == ProfilePlain
	t.mu.Unlock()
	var state string
	if root := t.root.Load(); handOver && root != nil && t.raw() {
		state = root.handOver()
	}
	_ = t.restore(func(seq string) string {
		seq = state + seq
		if inline {
			seq = "\r\n" + seq
			if t.inlineParked.Load() && !plain {
				seq = seqRestoreCursor + seq
			}
		}
		return seq
	})
	t.inlineParked.Store(false)
}

func (t *unixTerminal) signalLoop() {
	var (
		endSig os.Signal
		force  <-chan time.Time
		stop   <-chan time.Time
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
				t.stopAsked.Store(true)
				if root := t.root.Load(); root != nil && root.requestSuspend() {
					stop = time.After(defaultStopGrace)
				} else {
					t.suspend(true, false)
				}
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
		case <-stop:
			// The loop is stuck, or has met the request.
			t.suspend(true, false)
		case <-force:
			t.handBack(endSig)
			return
		}
	}
}

func (t *unixTerminal) handBack(sig os.Signal) {
	t.ended.Store(true)

	t.transMu.Lock()
	t.onRestore()
	t.giveBack(true)
	t.transMu.Unlock()

	if s, ok := sig.(unix.Signal); ok {
		_ = unix.Kill(os.Getpid(), s)
	}
}

func (t *unixTerminal) runUnder(e *Root) { t.root.Store(e) }

func (t *unixTerminal) suspendProcess(asked bool) { t.suspend(asked, true) }

func (t *unixTerminal) suspendAsked() bool { return t.stopAsked.Load() }

func (t *unixTerminal) outputHeld() bool { return t.held.Load() }

func (t *unixTerminal) resumeOutput() { t.held.Store(false) }

// requestSuspend has the loop suspend the process for the terminal, which got SIGTSTP, and reports
// whether it can take the request.
func (e *Root) requestSuspend() bool {
	select {
	case e.requests <- loopRequest{run: func() error { return e.suspendImmediate(true) }, done: make(chan error, 1)}:
		return true
	default:
		return false
	}
}

// handOver returns what a terminal writes to give itself to the shell when the loop is stuck and cannot
// do it with clearScreen. It reads nothing only the loop may touch.
func (e *Root) handOver() string {
	caps := e.Capabilities()
	if caps.ColorProfile == ProfilePlain {
		return ""
	}
	out := append(e.takeWindowOverrides(), seqResetCursorColor+seqResetCursorStyle...)
	if caps.KittyGraphics {
		from := len(out)
		for id := range e.renderer.kitty.highID.Load() {
			out = kittyAppendDelete(out, kittyImageIDBase+id+1)
		}
		out = frameGraphics(out, from, caps)
	}
	return string(out)
}

// suspend restores the terminal and stops the process. With asked it does so only if a SIGTSTP still
// wants it. cleared says that the root has taken its state off the terminal and left the cursor on a
// line of its own.
func (t *unixTerminal) suspend(asked, cleared bool) {
	t.transMu.Lock()
	defer t.transMu.Unlock()
	if wanted := t.stopAsked.Swap(false); asked && !wanted {
		return
	}
	if t.closed.Load() || t.ended.Load() || !t.sigActive {
		return
	}
	if t.root.Load() != nil {
		t.held.Store(true)
	}
	t.giveBack(!cleared)
	_ = unix.Kill(os.Getpid(), unix.SIGSTOP)
}

// resume takes the terminal back from the shell. After a SIGSTOP, which cannot be caught, it still counts
// as raw although the shell has used it since, so everything is undone and done again.
func (t *unixTerminal) resume() {
	t.transMu.Lock()
	raw := t.sigActive && !t.ended.Load()
	if raw {
		_ = t.restore(func(seq string) string { return seq })
		raw = t.enterRaw() == nil
	}
	t.transMu.Unlock()
	if raw {
		t.emitCurrentSize(true)
	}
}

func (t *unixTerminal) emitCurrentSize(resumed bool) {
	if w, h, err := t.Size(); err == nil {
		sendLatestResize(t.resizeCh, ResizeEvent{Width: w, Height: h, Resumed: resumed})
	} else if resumed {
		sendLatestResize(t.resizeCh, ResizeEvent{Resumed: true})
	}
}

func (t *unixTerminal) Size() (int, int, error) {
	t.fdMu.RLock()
	defer t.fdMu.RUnlock()
	if t.closed.Load() {
		return 80, 24, os.ErrClosed
	}
	var ws *unix.Winsize
	err := os.ErrInvalid
	for _, tty := range []*os.File{t.ttyOut, t.ttyIn} {
		if tty == nil {
			continue
		}
		ws, err = unix.IoctlGetWinsize(int(tty.Fd()), unix.TIOCGWINSZ)
		runtime.KeepAlive(tty)
		if err == nil {
			break
		}
	}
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

// fileInput reads a file. It waits for input on a pipe beside it, which is how a read is stopped.
type fileInput struct{ f, wakeR, wakeW *os.File }

func newFileInput(f *os.File) (inputSource, error) {
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	return &fileInput{f: f, wakeR: wakeR, wakeW: wakeW}, nil
}

func (in *fileInput) read(p []byte) (int, error) {
	defer runtime.KeepAlive(in)
	ready, woken, invalid, err := waitTTYReadable(int(in.f.Fd()), int(in.wakeR.Fd()))
	switch {
	case err != nil:
		return 0, err
	case woken:
		var drained [64]byte
		_, _ = in.wakeR.Read(drained[:])
		return 0, errInputWoken
	case !ready:
		return 0, errInputWoken
	}
	n, err := in.f.Read(p)
	if n == 0 && err == nil && invalid {
		err = unix.EBADF
	}
	return n, err
}

func (in *fileInput) wake() { _, _ = in.wakeW.Write([]byte{0}) }

func (in *fileInput) close() { closeFiles([]*os.File{in.wakeR, in.wakeW}) }
