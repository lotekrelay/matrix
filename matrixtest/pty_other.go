//go:build !linux && !darwin && !windows

package matrixtest

import "os"

// PTY is a pseudo-terminal for tests of the platform TTY backend. Tests open one on Linux,
// macOS, and Windows; elsewhere [OpenPTY] reports false and the test skips.
type PTY struct {
	// Slave is the terminal side, for [matrix.OpenTTY] or for a child process's stdin and stdout.
	Slave *os.File
}

// OpenPTY reports false on platforms without a built-in pseudo-terminal backend.
func OpenPTY(tb TB) (*PTY, bool) {
	tb.Helper()
	return nil, false
}

// Close is a no-op on platforms without a built-in pseudo-terminal backend.
func (p *PTY) Close() error { return nil }

// SetSize sets the window size the terminal reports, in cells and in pixels.
func (p *PTY) SetSize(cols, rows, widthPx, heightPx int) {}

// Type sends input to the application the way typing at the terminal does.
func (p *PTY) Type(input string) {}

// Output returns everything written to the terminal so far.
func (p *PTY) Output() string { return "" }

// WaitOutput waits until substr has been written to the terminal.
func (p *PTY) WaitOutput(substr string) {}

// Raw reports whether the terminal is in raw mode.
func (p *PTY) Raw() bool { return false }
