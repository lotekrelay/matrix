//go:build windows

package matrixtest

import (
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

var (
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procCreatePseudoConsole = kernel32.NewProc("CreatePseudoConsole")
	procResizePseudoConsole = kernel32.NewProc("ResizePseudoConsole")
	procClosePseudoConsole  = kernel32.NewProc("ClosePseudoConsole")
)

// PTY is a Windows ConPTY pseudo-terminal for tests of the platform TTY backend.
type PTY struct {
	// Slave is nil on Windows ConPTY because ConPTY attaches console handles only to child
	// processes; host-side input and output flow through the pseudo-console pipes.
	Slave *os.File

	tb      TB
	hpc     windows.Handle
	inWrite *os.File
	outRead *os.File
	mu      sync.Mutex
	out     strings.Builder
}

// OpenPTY opens a Windows pseudo-console (ConPTY) that is closed when the test ends.
// It reports false where ConPTY is unavailable (such as pre-1809 Windows).
func OpenPTY(tb TB) (*PTY, bool) {
	tb.Helper()
	if procCreatePseudoConsole.Find() != nil ||
		procResizePseudoConsole.Find() != nil ||
		procClosePseudoConsole.Find() != nil {
		return nil, false
	}

	var inRead, inWrite, outRead, outWrite windows.Handle
	if err := windows.CreatePipe(&inRead, &inWrite, nil, 0); err != nil {
		return nil, false
	}
	if err := windows.CreatePipe(&outRead, &outWrite, nil, 0); err != nil {
		_ = windows.CloseHandle(inRead)
		_ = windows.CloseHandle(inWrite)
		return nil, false
	}

	var hpc windows.Handle
	if err := windows.CreatePseudoConsole(windows.Coord{X: 80, Y: 24}, inRead, outWrite, 0, &hpc); err != nil {
		_ = windows.CloseHandle(inRead)
		_ = windows.CloseHandle(inWrite)
		_ = windows.CloseHandle(outRead)
		_ = windows.CloseHandle(outWrite)
		return nil, false
	}
	_ = windows.CloseHandle(inRead)
	_ = windows.CloseHandle(outWrite)

	inFile := os.NewFile(uintptr(inWrite), "conpty-in")
	outFile := os.NewFile(uintptr(outRead), "conpty-out")
	p := &PTY{
		tb:      tb,
		hpc:     hpc,
		inWrite: inFile,
		outRead: outFile,
	}
	go p.record()
	tb.Cleanup(func() {
		windows.ClosePseudoConsole(hpc)
		_ = inFile.Close()
		_ = outFile.Close()
	})
	return p, true
}

func (p *PTY) record() {
	buf := make([]byte, 4096)
	for {
		n, err := p.outRead.Read(buf)
		if n > 0 {
			p.mu.Lock()
			p.out.Write(buf[:n])
			p.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

// SetSize sets the pseudo-console window size in cells.
func (p *PTY) SetSize(cols, rows, widthPx, heightPx int) {
	p.tb.Helper()
	size := windows.Coord{
		X: int16(max(1, min(cols, 32767))),
		Y: int16(max(1, min(rows, 32767))),
	}
	if err := windows.ResizePseudoConsole(p.hpc, size); err != nil {
		p.tb.Fatalf("matrixtest: resizing the PTY: %v", err)
	}
}

// Type sends input to the pseudo-console.
func (p *PTY) Type(input string) {
	p.tb.Helper()
	if _, err := p.inWrite.WriteString(input); err != nil {
		p.tb.Fatalf("matrixtest: typing into the PTY: %v", err)
	}
}

// Output returns everything written by the pseudo-console so far.
func (p *PTY) Output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.out.String()
}

// WaitOutput waits until substr has been written by the pseudo-console, failing the test after 5s.
func (p *PTY) WaitOutput(substr string) {
	p.tb.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(p.Output(), substr) {
		if time.Now().After(deadline) {
			p.tb.Fatalf("matrixtest: the terminal was never sent %q; it was sent %q", substr, p.Output())
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// Raw reports whether the terminal is in raw virtual-terminal input mode.
func (p *PTY) Raw() bool {
	p.tb.Helper()
	if p.Slave == nil {
		return false
	}
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(p.Slave.Fd()), &mode); err != nil {
		return false
	}
	return mode&(windows.ENABLE_ECHO_INPUT|windows.ENABLE_LINE_INPUT|windows.ENABLE_PROCESSED_INPUT) == 0 &&
		mode&windows.ENABLE_VIRTUAL_TERMINAL_INPUT != 0
}
