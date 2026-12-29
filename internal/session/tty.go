package session

import (
	"io"
	"os"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/tty"
	"github.com/lotekrelay/matrix/style"
)

// Terminal is the terminal abstraction used by [Session]. Its method set matches app.Terminal.
type Terminal interface {
	io.ReadWriteCloser
	EnterRaw() error
	Restore() error
	Size() (style.Size, error)
	ResizeCh() <-chan event.ResizeEvent
}

// Optional terminal interfaces mirroring app.TerminalReleaser, app.EventReader, and app.ClipboardAccess.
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

// TTY wraps an OS terminal or stream pair as a [Terminal]. Parameterized by the
// public capability type C and modes type M, it also satisfies
// app.CapabilityNegotiator and app.ModeSetter.
type TTY[C CapsShape[P], M ModesShape[S, Ms, K, F], P, S, Ms, K, F ~uint8] struct{ *device }

// NewTTY creates a [TTY] reading from in and writing to out. Read returns
// signaled after a termination signal. Passing a nil in disables input reading.
//
// Callers instantiate it with public capability and mode types:
//
//	NewTTY[Capabilities, Modes](in, out, ErrInputSignaled)
func NewTTY[C CapsShape[P], M ModesShape[S, Ms, K, F], P, S, Ms, K, F ~uint8](
	in io.Reader, out io.Writer, signaled error,
) (Terminal, error) {
	t, err := tty.New(in, out)
	if err != nil {
		return nil, err
	}
	return &TTY[C, M, P, S, Ms, K, F]{newDevice(t, out, signaled)}, nil
}

// Capabilities returns the terminal's current capabilities.
func (t *TTY[C, M, P, S, Ms, K, F]) Capabilities() C {
	return CapsAs[C](t.capabilities())
}

// ApplyCapabilities updates the terminal's capabilities.
func (t *TTY[C, M, P, S, Ms, K, F]) ApplyCapabilities(caps C) {
	t.apply(CapsOf(caps))
}

// SetModes configures the modes applied while the terminal is in raw mode.
func (t *TTY[C, M, P, S, Ms, K, F]) SetModes(modes M) {
	t.setModes(ModesOf(modes))
}

func (t *TTY[C, M, P, S, Ms, K, F]) base() *device { return t.device }

// openDevice opens the process's controlling terminal.
func openDevice(signaled error) (*device, error) {
	t, err := tty.Open()
	if err != nil {
		return nil, err
	}
	_, out := t.Files()
	return newDevice(t, out, signaled), nil
}

// IsTerminal reports whether stream is an [*os.File] connected to a terminal.
func IsTerminal(stream any) bool {
	f, ok := stream.(*os.File)
	return ok && tty.IsTerminal(f)
}
