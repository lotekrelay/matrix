package utility

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/sim/term"
	"github.com/lotekrelay/matrix/style"
)

// Terminal is an in-memory test double implementing [app.Terminal], [app.CapabilityNegotiator], [app.ModeSetter], and
// [app.ClipboardAccess].
type Terminal struct{ t *term.Terminal }

var (
	_ app.Terminal             = (*Terminal)(nil)
	_ app.CapabilityNegotiator = (*Terminal)(nil)
	_ app.ModeSetter           = (*Terminal)(nil)
	_ app.ClipboardAccess      = (*Terminal)(nil)
)

// NewTerminal returns an in-memory [Terminal] sized to size, defaulting to 80x24 if size is empty.
func NewTerminal(size style.Size) *Terminal {
	return &Terminal{term.New(size)}
}

// EnterRaw switches t into raw mode.
func (t *Terminal) EnterRaw() error {
	return t.t.EnterRaw()
}

// Restore exits raw mode.
func (t *Terminal) Restore() error {
	return t.t.Restore()
}

// Raw reports whether t is in raw mode.
func (t *Terminal) Raw() bool {
	return t.t.Raw()
}

// SetModes sets the active terminal modes on t.
func (t *Terminal) SetModes(modes app.Modes) {
	t.t.SetModes(modes)
}

// Modes returns the currently active terminal modes on t.
func (t *Terminal) Modes() app.Modes {
	return t.t.Modes()
}

// Size returns t's current dimensions in cells.
func (t *Terminal) Size() (style.Size, error) {
	return t.t.Size()
}

// SetSize updates t's dimensions and emits a resize event.
func (t *Terminal) SetSize(size style.Size) {
	t.t.SetSize(size)
}

// ResizeCh returns the channel delivering resize events for t.
func (t *Terminal) ResizeCh() <-chan event.ResizeEvent {
	return t.t.ResizeCh()
}

// Capabilities returns t's configured terminal capabilities.
func (t *Terminal) Capabilities() app.Capabilities {
	return t.t.Capabilities()
}

// ApplyCapabilities updates t's reported terminal capabilities to caps.
func (t *Terminal) ApplyCapabilities(caps app.Capabilities) {
	t.t.ApplyCapabilities(caps)
}

// PushInput queues data to be returned by subsequent [Terminal.Read] calls.
func (t *Terminal) PushInput(data []byte) {
	t.t.PushInput(data)
}

// Read reads queued input bytes. It returns [io.EOF] after t is closed and the queue is drained.
func (t *Terminal) Read(p []byte) (int, error) {
	return t.t.Read(p)
}

// Write records p to the output buffer and feeds any reply from [Terminal.Respond] back into the input queue.
func (t *Terminal) Write(p []byte) (int, error) {
	return t.t.Write(p)
}

// Respond installs a callback that generates terminal replies for each [Terminal.Write] call.
func (t *Terminal) Respond(fn func(written []byte) []byte) {
	t.t.Respond(fn)
}

// Output returns all bytes written since the last [Terminal.TakeOutput] call without clearing the buffer.
func (t *Terminal) Output() string {
	return t.t.Output()
}

// TakeOutput returns all buffered output bytes and clears the buffer.
func (t *Terminal) TakeOutput() string {
	return t.t.TakeOutput()
}

// Title returns the last window title set via escape sequences.
func (t *Terminal) Title() string {
	return t.t.Title()
}

// ReadClipboard returns the current simulated clipboard text.
func (t *Terminal) ReadClipboard() (string, error) {
	return t.t.ReadClipboard()
}

// WriteClipboard stores text in the simulated clipboard.
func (t *Terminal) WriteClipboard(text string) error {
	return t.t.WriteClipboard(text)
}

// Close closes t's input stream.
func (t *Terminal) Close() error {
	return t.t.Close()
}
