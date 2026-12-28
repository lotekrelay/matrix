package utility

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/sim/term"
	"github.com/lotekrelay/matrix/style"
)

// Terminal is a terminal in memory. It records what it is told, and has everything that an [app.Terminal] can have.
type Terminal struct{ t *term.Terminal }

var (
	_ app.Terminal             = (*Terminal)(nil)
	_ app.CapabilityNegotiator = (*Terminal)(nil)
	_ app.ModeSetter           = (*Terminal)(nil)
	_ app.ClipboardAccess      = (*Terminal)(nil)
)

// NewTerminal returns a terminal of the given size, or of 80 by 24 cells if it is empty.
func NewTerminal(size style.Size) *Terminal {
	return &Terminal{term.New(size)}
}

// EnterRaw puts t in raw mode.
func (t *Terminal) EnterRaw() error {
	return t.t.EnterRaw()
}

// Restore takes t out of raw mode.
func (t *Terminal) Restore() error {
	return t.t.Restore()
}

// Raw reports whether t is in raw mode.
func (t *Terminal) Raw() bool {
	return t.t.Raw()
}

// SetModes puts t in modes.
func (t *Terminal) SetModes(modes app.Modes) {
	t.t.SetModes(modes)
}

// Modes returns the modes that t is in.
func (t *Terminal) Modes() app.Modes {
	return t.t.Modes()
}

// Size returns the number of cells.
func (t *Terminal) Size() (style.Size, error) {
	return t.t.Size()
}

// SetSize gives t another size and reports it.
func (t *Terminal) SetSize(size style.Size) {
	t.t.SetSize(size)
}

// ResizeCh delivers every new size.
func (t *Terminal) ResizeCh() <-chan event.ResizeEvent {
	return t.t.ResizeCh()
}

// Capabilities returns what t can do.
func (t *Terminal) Capabilities() app.Capabilities {
	return t.t.Capabilities()
}

// ApplyCapabilities has t be able to do what caps says.
func (t *Terminal) ApplyCapabilities(caps app.Capabilities) {
	t.t.ApplyCapabilities(caps)
}

// PushInput has data be read next.
func (t *Terminal) PushInput(data []byte) {
	t.t.PushInput(data)
}

// Read reads what was pushed. It returns [io.EOF] when t is closed and nothing is left.
func (t *Terminal) Read(p []byte) (int, error) {
	return t.t.Read(p)
}

// Write records p, and pushes what the function given to [Terminal.Respond] answers.
func (t *Terminal) Write(p []byte) (int, error) {
	return t.t.Write(p)
}

// Respond has fn answer everything that is written.
func (t *Terminal) Respond(fn func(written []byte) []byte) {
	t.t.Respond(fn)
}

// Output returns everything that was written since the last [Terminal.TakeOutput].
func (t *Terminal) Output() string {
	return t.t.Output()
}

// TakeOutput returns what [Terminal.Output] does and forgets it.
func (t *Terminal) TakeOutput() string {
	return t.t.TakeOutput()
}

// Title returns the title of the window.
func (t *Terminal) Title() string {
	return t.t.Title()
}

// ReadClipboard returns the text on the clipboard.
func (t *Terminal) ReadClipboard() (string, error) {
	return t.t.ReadClipboard()
}

// WriteClipboard puts text on the clipboard.
func (t *Terminal) WriteClipboard(text string) error {
	return t.t.WriteClipboard(text)
}

// Close ends the input of t.
func (t *Terminal) Close() error {
	return t.t.Close()
}
