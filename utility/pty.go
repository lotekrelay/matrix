package utility

import (
	"image"
	"os"

	"github.com/lotekrelay/matrix/internal/sim/pty"
	"github.com/lotekrelay/matrix/style"
)

// PTY wraps an OS pseudo-terminal for integration testing.
type PTY struct {
	Slave *os.File // Slave end attached to the child program, or nil on platforms without a file handle.

	p *pty.PTY
}

// OpenPTY allocates a pseudo-terminal closed automatically when tb completes. It returns ok=false when the host OS
// does not support PTYs.
func OpenPTY(tb TB) (*PTY, bool) {
	tb.Helper()
	p, ok := pty.Open(tb)
	if !ok {
		return nil, false
	}
	return &PTY{Slave: p.Slave, p: p}, true
}

// Close closes p before test cleanup runs.
func (p *PTY) Close() error {
	return p.p.Close()
}

// SetSize updates p's cell dimensions and pixel cell size.
func (p *PTY) SetSize(size style.Size, cell image.Point) {
	p.p.SetSize(size, cell)
}

// Type writes input to the PTY master end.
func (p *PTY) Type(input string) {
	p.p.Type(input)
}

// Output returns all output read from the PTY so far.
func (p *PTY) Output() string {
	return p.p.Output()
}

// WaitOutput blocks until the accumulated PTY output contains want.
func (p *PTY) WaitOutput(want string) {
	p.p.WaitOutput(want)
}

// Raw reports whether p is currently in raw mode.
func (p *PTY) Raw() bool {
	return p.p.Raw()
}
