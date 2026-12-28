package utility

import (
	"image"
	"os"

	"github.com/lotekrelay/matrix/internal/sim/pty"
	"github.com/lotekrelay/matrix/style"
)

// PTY is a pseudo-terminal of the operating system.
type PTY struct {
	Slave *os.File // The end that a program runs on; nil where it is not a file.

	p *pty.PTY
}

// OpenPTY opens a PTY until the end of the test. It returns false where the system has none.
func OpenPTY(tb TB) (*PTY, bool) {
	tb.Helper()
	p, ok := pty.Open(tb)
	if !ok {
		return nil, false
	}
	return &PTY{Slave: p.Slave, p: p}, true
}

// Close closes p before the test is over.
func (p *PTY) Close() error {
	return p.p.Close()
}

// SetSize gives p another size, with cells of the given size in pixels.
func (p *PTY) SetSize(size style.Size, cell image.Point) {
	p.p.SetSize(size, cell)
}

// Type sends input to the program.
func (p *PTY) Type(input string) {
	p.p.Type(input)
}

// Output returns everything the program has written.
func (p *PTY) Output() string {
	return p.p.Output()
}

// WaitOutput waits until the program has written want.
func (p *PTY) WaitOutput(want string) {
	p.p.WaitOutput(want)
}

// Raw reports whether p is in raw mode.
func (p *PTY) Raw() bool {
	return p.p.Raw()
}
