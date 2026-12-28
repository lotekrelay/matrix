package utility

import (
	"github.com/lotekrelay/matrix/app"
	"github.com/lotekrelay/matrix/event"
)

// Terminal is an in-memory mock implementing [app.Terminal], [app.CapabilityNegotiator],
// [app.ModeSetter], and [app.ClipboardReader].
type Terminal struct{}

// NewTerminal returns a mock [Terminal] with initial size w by h (defaulting to 80x24).
func NewTerminal(w, h int) *Terminal {
	panic("not implemented")
}

// EnterRaw records that the terminal entered raw mode.
func (t *Terminal) EnterRaw() error {
	panic("not implemented")
}

// Restore records that the terminal exited raw mode.
func (t *Terminal) Restore() error {
	panic("not implemented")
}

// RawMode reports whether raw mode is currently active.
func (t *Terminal) RawMode() bool {
	panic("not implemented")
}

// SetModes records the active terminal modes from [app.ModeSetter].
func (t *Terminal) SetModes(modes app.TerminalModes) {
	panic("not implemented")
}

// AltScreen reports whether alternate screen mode is recorded as active.
func (t *Terminal) AltScreen() bool {
	panic("not implemented")
}

// Size returns the simulated viewport width and height in cells.
func (t *Terminal) Size() (int, int, error) {
	panic("not implemented")
}

// SetSize updates the simulated dimensions and queues an [event.ResizeEvent].
func (t *Terminal) SetSize(w, h int) {
	panic("not implemented")
}

// PushInput queues raw input bytes to be returned by [Terminal.Read].
func (t *Terminal) PushInput(data []byte) {
	panic("not implemented")
}

// Read copies queued input bytes into p, returning [io.EOF] once closed and drained.
func (t *Terminal) Read(p []byte) (int, error) {
	panic("not implemented")
}

// Write appends p to the captured output buffer and pushes any [Terminal.Respond] reply into input.
func (t *Terminal) Write(p []byte) (int, error) {
	panic("not implemented")
}

// Respond registers a write observer that returns simulated terminal replies for written bytes.
func (t *Terminal) Respond(fn func(written []byte) []byte) {
	panic("not implemented")
}

// Output returns all output bytes written since creation or the last reset.
func (t *Terminal) Output() string {
	panic("not implemented")
}

// OutputLen returns the byte length of the captured output buffer.
func (t *Terminal) OutputLen() int {
	panic("not implemented")
}

// TakeOutput returns all captured output bytes and clears the output buffer.
func (t *Terminal) TakeOutput() string {
	panic("not implemented")
}

// ResetOutput clears the captured output buffer.
func (t *Terminal) ResetOutput() {
	panic("not implemented")
}

// ResizeCh returns the channel delivering simulated resize events.
func (t *Terminal) ResizeCh() <-chan event.ResizeEvent {
	panic("not implemented")
}

// ColorProfile returns the simulated [app.ColorProfile].
func (t *Terminal) ColorProfile() app.ColorProfile {
	panic("not implemented")
}

// Capabilities returns the simulated [app.Capabilities].
func (t *Terminal) Capabilities() app.Capabilities {
	panic("not implemented")
}

// SetCapabilities replaces the simulated capabilities and color profile.
func (t *Terminal) SetCapabilities(caps app.Capabilities) {
	panic("not implemented")
}

// ApplyCapabilities implements [app.CapabilityNegotiator] by applying caps.
func (t *Terminal) ApplyCapabilities(caps app.Capabilities) {
	panic("not implemented")
}

// SetTitle records the terminal window title.
func (t *Terminal) SetTitle(title string) error {
	panic("not implemented")
}

// Title returns the most recent title passed to [Terminal.SetTitle].
func (t *Terminal) Title() string {
	panic("not implemented")
}

// CopyClipboard stores text in the simulated clipboard.
func (t *Terminal) CopyClipboard(text string) error {
	panic("not implemented")
}

// Clipboard returns the simulated clipboard contents.
func (t *Terminal) Clipboard() string {
	panic("not implemented")
}

// ReadClipboard implements [app.ClipboardReader], returning the stored clipboard text.
func (t *Terminal) ReadClipboard() (string, error) {
	panic("not implemented")
}

// Close closes the input stream so pending and future reads return [io.EOF].
func (t *Terminal) Close() error {
	panic("not implemented")
}
