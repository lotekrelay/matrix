package utility

import "os"

// PTY wraps an OS pseudo-terminal for testing live TTY backends.
type PTY struct {
	Slave *os.File // Slave TTY descriptor on Unix; nil on platforms without a slave file.
}

// OpenPTY opens a platform PTY, starts reading output, and registers [PTY.Close] on tb.
// It returns (nil, false) when PTY support is unavailable on the current platform.
func OpenPTY(tb TB) (*PTY, bool) {
	panic("not implemented")
}

// Close stops output capture and closes the PTY handles.
func (p *PTY) Close() error {
	panic("not implemented")
}

// SetSize updates the PTY cell and pixel dimensions.
func (p *PTY) SetSize(cols, rows, widthPx, heightPx int) {
	panic("not implemented")
}

// Type writes raw input bytes to the host side of the PTY.
func (p *PTY) Type(input string) {
	panic("not implemented")
}

// Output returns all raw output bytes captured from the PTY so far.
func (p *PTY) Output() string {
	panic("not implemented")
}

// WaitOutput polls Output until substr appears or a timeout fails the test.
func (p *PTY) WaitOutput(substr string) {
	panic("not implemented")
}

// Raw reports whether the PTY is currently in raw mode.
func (p *PTY) Raw() bool {
	panic("not implemented")
}
