//go:build unix

package tty

import (
	"errors"
	"image"
	"os"
	"os/signal"
	"runtime"
	"sync"

	"golang.org/x/sys/unix"
)

const (
	inputPath  = "/dev/tty"
	outputPath = "/dev/tty"
)

// system is what a terminal needs on Unix.
type system struct {
	cooked []unix.Termios // The modes of terminals from before they were raw for the first time.

	signalMu sync.Mutex
	notified bool
}

func isTerminal(f *os.File) bool {
	_, err := termios(f)
	return err == nil
}

func termios(f *os.File) (*unix.Termios, error) {
	defer runtime.KeepAlive(f)
	return unix.IoctlGetTermios(int(f.Fd()), getTermios)
}

func applyTermios(f *os.File, modes *unix.Termios) error {
	defer runtime.KeepAlive(f)
	return unix.IoctlSetTermios(int(f.Fd()), setTermios, modes)
}

// open has nothing to add to the files.
func (t *Terminal) open() (source, error) {
	return nil, nil
}

// terminals returns the terminals that modes apply to. It can be one terminal twice.
func (t *Terminal) terminals() []*os.File {
	files := make([]*os.File, 0, 2)
	for _, f := range [...]*os.File{t.ttyIn, t.ttyOut} {
		if f != nil {
			files = append(files, f)
		}
	}
	return files
}

func (t *Terminal) setRaw(m Mode) error {
	files := t.terminals()
	if t.sys.cooked == nil {
		cooked := make([]unix.Termios, len(files))
		for i, f := range files {
			modes, err := termios(f)
			if err != nil {
				return err
			}
			cooked[i] = *modes
		}
		t.sys.cooked = cooked
	}
	for i, f := range files {
		modes := t.sys.cooked[i]
		makeRaw(&modes, m)
		if err := applyTermios(f, &modes); err != nil {
			_ = t.setCooked()
			return err
		}
	}
	return nil
}

func makeRaw(modes *unix.Termios, m Mode) {
	modes.Iflag &^= unix.IGNBRK | unix.BRKINT | unix.PARMRK | unix.ISTRIP |
		unix.INLCR | unix.IGNCR | unix.ICRNL | unix.IXON
	if !m.Newline {
		modes.Oflag &^= unix.OPOST
	}
	modes.Lflag &^= unix.ECHO | unix.ECHONL | unix.ICANON | unix.IEXTEN
	if !m.Signals {
		modes.Lflag &^= unix.ISIG
	}
	modes.Cflag &^= unix.CSIZE | unix.PARENB
	modes.Cflag |= unix.CS8
	modes.Cc[unix.VMIN] = 1
	modes.Cc[unix.VTIME] = 0
}

func (t *Terminal) setCooked() error {
	var errs []error
	for i, f := range t.terminals() {
		errs = append(errs, applyTermios(f, &t.sys.cooked[i]))
	}
	return errors.Join(errs...)
}

func (t *Terminal) size() (Size, error) {
	err := ErrNoTerminal
	for _, f := range [...]*os.File{t.ttyOut, t.ttyIn} {
		if f == nil {
			continue
		}
		var ws *unix.Winsize
		ws, err = unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
		runtime.KeepAlive(f)
		if err == nil {
			size := Size{Pixels: image.Pt(int(ws.Xpixel), int(ws.Ypixel))}
			size.W, size.H = int(ws.Col), int(ws.Row)
			return size, nil
		}
	}
	return Size{}, err
}

// StartSignals has [Terminal.Signals] report signals from now on, in place of what the system does with them.
func (t *Terminal) StartSignals() {
	t.sys.signalMu.Lock()
	defer t.sys.signalMu.Unlock()
	if t.sys.notified {
		return
	}
	t.sys.notified = true
	signal.Notify(t.signals.Resize, unix.SIGWINCH)
	signal.Notify(t.signals.Suspend, unix.SIGTSTP)
	signal.Notify(t.signals.Resume, unix.SIGCONT)
	for _, sig := range [...]os.Signal{unix.SIGTERM, unix.SIGHUP, unix.SIGINT} {
		// One that is ignored, as under nohup, is to stay so.
		if !signal.Ignored(sig) {
			signal.Notify(t.signals.End, sig)
		}
	}
}

// StopSignals undoes [Terminal.StartSignals].
func (t *Terminal) StopSignals() {
	t.sys.signalMu.Lock()
	defer t.sys.signalMu.Unlock()
	if !t.sys.notified {
		return
	}
	t.sys.notified = false
	for _, ch := range [...]chan os.Signal{t.signals.Resize, t.signals.Suspend, t.signals.Resume, t.signals.End} {
		signal.Stop(ch)
	}
}

// CanSuspend reports whether [Terminal.Suspend] works. It does not where no shell could continue the process, because
// the terminal was opened for this program alone.
func (t *Terminal) CanSuspend() bool {
	session, err := unix.Getsid(0)
	if err != nil {
		return false
	}
	group, err := unix.Getpgid(0)
	return err == nil && session != group
}

// Suspend stops the process until the shell continues it, which Signals.Resume tells. The caller has restored the
// terminal. If it cannot be continued, or signals are not started, Suspend returns [ErrUnsupported].
func (t *Terminal) Suspend() error {
	t.sys.signalMu.Lock()
	defer t.sys.signalMu.Unlock()
	if !t.sys.notified || !t.CanSuspend() {
		return ErrUnsupported
	}
	return unix.Kill(os.Getpid(), unix.SIGSTOP)
}

// Raise sends sig to the process itself. After [Terminal.StopSignals] that ends it in the way that whoever has sent the
// signal expects. It returns [ErrUnsupported] if the system has no such thing, and the caller has to exit.
func Raise(sig os.Signal) error {
	s, ok := sig.(unix.Signal)
	if !ok {
		return ErrUnsupported
	}
	return unix.Kill(os.Getpid(), s)
}
