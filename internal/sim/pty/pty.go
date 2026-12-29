// Package pty opens OS pseudo-terminals for tests.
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

// PTY wraps an OS pseudo-terminal for testing terminal programs.
type PTY struct {
	Slave *os.File // Slave end for the program under test, or nil when the OS does not expose a file (Windows).

	tb       sim.TB
	device   device
	recorded chan struct{} // Closed when the background reader goroutine exits.

	mu     sync.Mutex // Guards output, closed, and keeps device open during queries.
	output strings.Builder
	closed bool
}

// device is the terminal-emulator side of an OS pseudo-terminal.
// Reads return program output and writes deliver program input.
type device interface {
	io.ReadWriter
	setSize(size style.Size, cell image.Point) error
	raw() (bool, error)
	hangUp()      // Unblocks any pending and future Read calls.
	close() error // Releases resources after the reader goroutine stops.
}

// waitTimeout is the maximum duration [PTY.WaitOutput] waits for expected output.
const waitTimeout = 5 * time.Second

// Open creates a PTY closed automatically when tb ends.
// It returns false if opening a PTY is unavailable or fails.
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

// Close shuts down p and releases its OS resources. Calling Close more than once is a no-op.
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

// SetSize updates p's terminal dimensions in cells and pixel cell size.
func (p *PTY) SetSize(size style.Size, cell image.Point) {
	p.tb.Helper()
	if err := p.whileOpen(func() error { return p.device.setSize(size, cell) }); err != nil {
		p.tb.Fatalf("utility: setting the size of the pseudo-terminal: %v", err)
	}
}

// Type writes input to the program attached to p.
func (p *PTY) Type(input string) {
	p.tb.Helper()
	// Avoid holding p.mu because writing can block until the program reads.
	_, err := io.WriteString(p.device, input)
	if err = p.whileOpen(func() error { return err }); err != nil {
		p.tb.Fatalf("utility: typing into the pseudo-terminal: %v", err)
	}
}

// Output returns all output written by the program so far.
func (p *PTY) Output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.output.String()
}

// WaitOutput blocks until [PTY.Output] contains want, failing tb on timeout.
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

// whileOpen runs fn while holding p.mu if p is still open.
func (p *PTY) whileOpen(fn func() error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	return fn()
}

// record reads output from p.device into p.output until Read fails.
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
