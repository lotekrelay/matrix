package session

import (
	"io"
	"os"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/tty"
	"github.com/lotekrelay/matrix/style"
)

// Terminal is what a session runs on. It has the methods of app.Terminal.
type Terminal interface {
	io.ReadWriteCloser
	EnterRaw() error
	Restore() error
	Size() (style.Size, error)
	ResizeCh() <-chan event.ResizeEvent
}

// The interfaces that a terminal can have as well: app.TerminalReleaser, app.EventReader and app.ClipboardAccess.
type (
	releaser interface {
		PauseInput()
		ResumeInput()
		TTYFiles() (in, out *os.File)
	}
	eventReader interface {
		ReadEvents() []event.Event
	}
	clipboardAccess interface {
		ReadClipboard() (string, error)
		WriteClipboard(text string) error
	}
)

// TTY is the terminal of the operating system, or a pair of streams. Its methods speak the public types C and M, so
// that it is an app.CapabilityNegotiator and an app.ModeSetter as well.
type TTY[C CapsShape[P], M ModesShape[S, Ms, K, F], P, S, Ms, K, F ~uint8] struct{ *device }

// NewTTY returns a [TTY] that reads from in and writes to out. Its Read returns signaled once a signal has told the
// process to end. With a nil in there is no input.
//
// It is called as NewTTY[Capabilities, Modes](in, out, ErrInputSignaled).
func NewTTY[C CapsShape[P], M ModesShape[S, Ms, K, F], P, S, Ms, K, F ~uint8](
	in io.Reader, out io.Writer, signaled error,
) (Terminal, error) {
	t, err := tty.New(in, out)
	if err != nil {
		return nil, err
	}
	return &TTY[C, M, P, S, Ms, K, F]{newDevice(t, out, signaled)}, nil
}

// Capabilities returns what the terminal can do, as far as that is known.
func (t *TTY[C, M, P, S, Ms, K, F]) Capabilities() C {
	return CapsAs[C](t.capabilities())
}

// ApplyCapabilities sets what the terminal can do.
func (t *TTY[C, M, P, S, Ms, K, F]) ApplyCapabilities(caps C) {
	t.apply(CapsOf(caps))
}

// SetModes sets the modes that the terminal is in while it is raw.
func (t *TTY[C, M, P, S, Ms, K, F]) SetModes(modes M) {
	t.setModes(ModesOf(modes))
}

func (t *TTY[C, M, P, S, Ms, K, F]) base() *device { return t.device }

// openDevice returns the terminal that the process was started from.
func openDevice(signaled error) (*device, error) {
	t, err := tty.Open()
	if err != nil {
		return nil, err
	}
	_, out := t.Files()
	return newDevice(t, out, signaled), nil
}

// IsTerminal reports whether stream is a file that is open on a terminal.
func IsTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && tty.IsTerminal(f)
}
