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

// conDevice implements [device] using a Windows Pseudo Console (ConPTY).
// ConPTY does not expose a slave file descriptor; child processes attach via startup attributes.
type conDevice struct {
	console windows.Handle
	input   *os.File
	output  *os.File

	mu      sync.Mutex
	partial string          // Incomplete escape sequence carried over to the next Read.
	modes   map[string]bool // Active DEC private modes inferred from output.
}

func openDevice(size style.Size) (device, *os.File, error) {
	// Probe ConPTY entry points first because x/sys/windows panics on missing procs (pre-Windows 10 1809).
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	for _, name := range []string{"CreatePseudoConsole", "ResizePseudoConsole", "ClosePseudoConsole"} {
		if err := kernel32.NewProc(name).Find(); err != nil {
			return nil, nil, err
		}
	}
	// ConPTY requires non-inheritable blocking pipes.
	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, nil, err
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		return nil, nil, errors.Join(err, windows.CloseHandle(inRead), windows.CloseHandle(inWrite))
	}
	var console windows.Handle
	err := windows.CreatePseudoConsole(coord(size), inRead, outWrite, 0, &console)
	// Close the console-side pipe ends now that ConPTY owns duplicates; otherwise output never hits EOF.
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

// setSize resizes the pseudo-console; cell pixel dimensions are ignored because ConPTY has no cell-size API.
func (c *conDevice) setSize(size style.Size, _ image.Point) error {
	return windows.ResizePseudoConsole(c.console, coord(size))
}

// raw infers raw-mode state from observed output sequences because external processes cannot
// query a ConPTY's console mode directly.
func (c *conDevice) raw() (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.modes) > 0, nil
}

// follow parses CSI private mode sequences from written output to track raw-mode indicators.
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
				on = !on // Mode 25 (DECTCEM) is inverted: hiding the cursor (?25l) marks raw/TUI mode active.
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

// hangUp closes the ConPTY handle while the reader goroutine drains remaining output, preventing ClosePseudoConsole from deadlocking.
func (c *conDevice) hangUp() {
	windows.ClosePseudoConsole(c.console)
}

func (c *conDevice) close() error {
	return errors.Join(c.input.Close(), c.output.Close())
}
