package pty

import (
	"errors"
	"image"
	"os"
	"strings"
	"sync"

	"golang.org/x/sys/windows"

	"github.com/lotekrelay/matrix/internal/sim"
	"github.com/lotekrelay/matrix/style"
)

// conDevice is a pseudo-console of Windows. Only programs that are started on it have its console, so there is no file
// for that end.
type conDevice struct {
	console windows.Handle
	input   *os.File
	output  *os.File

	mu      sync.Mutex
	partial string          // Start of an escape sequence that the next output goes on with.
	modes   map[string]bool // Private modes that the program has turned on.
}

func openDevice(size style.Size) (device, *os.File, error) {
	// Package windows panics where a function is missing, as these are before Windows 10 1809.
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	for _, name := range []string{"CreatePseudoConsole", "ResizePseudoConsole", "ClosePseudoConsole"} {
		if err := kernel32.NewProc(name).Find(); err != nil {
			return nil, nil, err
		}
	}
	// The ends that the console gets have to be plain, blocking pipes that no other program inherits.
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, nil, err
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		return nil, nil, errors.Join(err, windows.CloseHandle(inRead), windows.CloseHandle(inWrite))
	}
	var console windows.Handle
	err := windows.CreatePseudoConsole(coord(size), inRead, outWrite, 0, &console)
	// The console has its own handles of these ends, and the output only ends when no other is left.
	_, _ = windows.CloseHandle(inRead), windows.CloseHandle(outWrite)
	if err != nil {
		return nil, nil, errors.Join(err, windows.CloseHandle(inWrite), windows.CloseHandle(outRead))
	}
	return &conDevice{
		console: console,
		input:   os.NewFile(uintptr(inWrite), "conpty-in"),
		output:  os.NewFile(uintptr(outRead), "conpty-out"),
		modes:   make(map[string]bool),
	}, nil, nil
}

func coord(size style.Size) windows.Coord {
	return windows.Coord{X: int16(min(max(size.W, 1), 1<<15-1)), Y: int16(min(max(size.H, 1), 1<<15-1))}
}

func (c *conDevice) Read(p []byte) (int, error) {
	n, err := c.output.Read(p)
	c.follow(string(p[:n]))
	return n, err
}

func (c *conDevice) Write(p []byte) (int, error) {
	return c.input.Write(p)
}

// setSize leaves out the size of a cell, which a pseudo-console does not have.
func (c *conDevice) setSize(size style.Size, _ image.Point) error {
	return windows.ResizePseudoConsole(c.console, coord(size))
}

// raw goes by the output, since a program outside of the console cannot read its mode: one that wants raw input turns
// on some of the private modes that come with it, or hides the cursor.
func (c *conDevice) raw() (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.modes) > 0, nil
}

// follow keeps track of the modes that the program turns on and off.
func (c *conDevice) follow(written string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	rest := c.partial + written
	for rest != "" {
		seq, n := sim.Next(rest)
		if n == 0 {
			break
		}
		rest = rest[n:]
		params, private := strings.CutPrefix(seq.Body, "?")
		if seq.Kind != sim.CSI || !private || seq.Final != 'h' && seq.Final != 'l' {
			continue
		}
		for mode := range strings.SplitSeq(params, ";") {
			on := seq.Final == 'h'
			switch mode {
			case "25":
				on = !on // The cursor shows unless the program hides it.
			case "1000", "1002", "1003", "1004", "1006", "1049", "2004", "9001":
			default:
				continue
			}
			if on {
				c.modes[mode] = true
			} else {
				delete(c.modes, mode)
			}
		}
	}
	c.partial = rest
}

// hangUp closes the console while its output is still being read, since it waits for the last of that to be taken.
func (c *conDevice) hangUp() {
	windows.ClosePseudoConsole(c.console)
}

func (c *conDevice) close() error {
	return errors.Join(c.input.Close(), c.output.Close())
}
