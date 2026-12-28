// Package pty opens pseudo-terminals of the operating system.
package pty

import (
	"image"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/style"
)

// PTY is a pseudo-terminal of the operating system.
type PTY struct {
	Slave *os.File // The end that a program runs on; nil where it is not a file.

	tb       sim.TB
	device   device
	recorded chan struct{} // Is closed once nothing more is read from the device.

	mu     sync.Mutex // Also keeps the device open while it is asked something.
	output strings.Builder
	closed bool
}

// device is the end of a pseudo-terminal that a terminal emulator has. Reading from it returns what the program has
// written, and writing to it is input.
type device interface {
	io.ReadWriter
	setSize(size style.Size, cell image.Point) error
	raw() (bool, error)
	hangUp()      // Ends a Read that waits, and all that follow.
	close() error // Is called after the last Read.
}

// waitTimeout is how long [PTY.WaitOutput] waits.
const waitTimeout = 5 * time.Second

// Open opens a PTY until the end of the test. It returns false where the system has none.
func Open(tb sim.TB) (*PTY, bool) {
	tb.Helper()
	size := style.Size{W: 80, H: 24}
	device, slave, err := openDevice(size)
	if err != nil {
		return nil, false
	}
	p := &PTY{Slave: slave, tb: tb, device: device, recorded: make(chan struct{})}
	go p.record()
	tb.Cleanup(func() { _ = p.Close() })
	p.SetSize(size, image.Point{})
	return p, true
}

// Close closes p before the test is over.
func (p *PTY) Close() error {
	p.mu.Lock()
	closed := p.closed
	p.closed = true
	p.mu.Unlock()
	if closed {
		return nil
	}
	p.device.hangUp()
	<-p.recorded
	return p.device.close()
}

// SetSize gives p another size, with cells of the given size in pixels.
func (p *PTY) SetSize(size style.Size, cell image.Point) {
	p.tb.Helper()
	if err := p.whileOpen(func() error { return p.device.setSize(size, cell) }); err != nil {
		p.tb.Fatalf("utility: setting the size of the pseudo-terminal: %v", err)
	}
}

// Type sends input to the program.
func (p *PTY) Type(input string) {
	p.tb.Helper()
	// This can wait for the program to read, so it does not hold the lock.
	_, err := io.WriteString(p.device, input)
	if err = p.whileOpen(func() error { return err }); err != nil {
		p.tb.Fatalf("utility: typing into the pseudo-terminal: %v", err)
	}
}

// Output returns everything the program has written.
func (p *PTY) Output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.output.String()
}

// WaitOutput waits until the program has written want.
func (p *PTY) WaitOutput(want string) {
	p.tb.Helper()
	for deadline := time.Now().Add(waitTimeout); !strings.Contains(p.Output(), want); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			p.tb.Fatalf("utility: the program has not written %q within %v, only %q", want, waitTimeout, p.Output())
			return
		}
	}
}

// Raw reports whether p is in raw mode.
func (p *PTY) Raw() bool {
	p.tb.Helper()
	raw := false
	err := p.whileOpen(func() (err error) {
		raw, err = p.device.raw()
		return err
	})
	if err != nil {
		p.tb.Fatalf("utility: reading the mode of the pseudo-terminal: %v", err)
	}
	return raw
}

// whileOpen calls fn, or does nothing if p is closed.
func (p *PTY) whileOpen(fn func() error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	return fn()
}

// record collects what the program writes.
func (p *PTY) record() {
	defer close(p.recorded)
	buf := make([]byte, 4096)
	for {
		n, err := p.device.Read(buf)
		p.mu.Lock()
		p.output.Write(buf[:n])
		p.mu.Unlock()
		if err != nil {
			return
		}
	}
}
