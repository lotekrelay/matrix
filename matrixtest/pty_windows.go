//go:build windows

package matrixtest

import (
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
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
	writeMu sync.Mutex
	out     strings.Builder
	closed  bool
	done    chan struct{}

	// Incremental DEC private-mode tracker for ConPTY host-side raw-mode reporting
	// when no direct console Slave handle is attached.
	vtState      uint8
	vtPrivate    bool
	vtParam      int
	vtHasParam   bool
	vtParams     [16]int
	vtParamCount int
	rawModes     uint32
}

// OpenPTY opens a Windows pseudo-console (ConPTY) that closes when the test
// ends. It reports false where ConPTY is unavailable (such as pre-1809 Windows).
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
		done:    make(chan struct{}),
	}
	go p.record()
	tb.Cleanup(func() {
		_ = p.Close()
	})
	return p, true
}

// Close closes the pseudo-console, waits for the output recorder to exit, and
// closes its pipes.
func (p *PTY) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	hpc := p.hpc
	p.hpc = 0
	p.mu.Unlock()

	// ClosePseudoConsole must run while record() is still draining outRead to avoid
	// blocking if the ConPTY output pipe is full; once ConPTY exits, outRead hits EOF.
	if hpc != 0 {
		windows.ClosePseudoConsole(hpc)
	}
	p.writeMu.Lock()
	errIn := p.inWrite.Close()
	p.writeMu.Unlock()
	<-p.done
	errOut := p.outRead.Close()
	if errOut != nil {
		return errOut
	}
	return errIn
}

// SetSize sets the pseudo-console window size in cells.
func (p *PTY) SetSize(cols, rows, widthPx, heightPx int) {
	p.tb.Helper()
	p.mu.Lock()
	if p.closed || p.hpc == 0 {
		p.mu.Unlock()
		return
	}
	size := windows.Coord{
		X: int16(max(1, min(cols, 32767))),
		Y: int16(max(1, min(rows, 32767))),
	}
	err := windows.ResizePseudoConsole(p.hpc, size)
	p.mu.Unlock()
	if err != nil {
		p.tb.Fatalf("matrixtest: resizing the PTY: %v", err)
	}
}

// Type sends input to the pseudo-console.
func (p *PTY) Type(input string) {
	p.tb.Helper()
	p.writeMu.Lock()
	defer p.writeMu.Unlock()
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return
	}
	if _, err := p.inWrite.WriteString(input); err != nil {
		p.mu.Lock()
		closed = p.closed
		p.mu.Unlock()
		if closed {
			return
		}
		p.tb.Fatalf("matrixtest: typing into the PTY: %v", err)
	}
}

// Output returns everything written by the pseudo-console so far.
func (p *PTY) Output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.out.String()
}

// WaitOutput waits until substr has been written by the pseudo-console, failing
// the test after 5s.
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

// Raw reports whether the terminal is in raw virtual-terminal input mode. When
// a direct console Slave handle is present, it inspects the Win32 console mode
// directly; for host-side ConPTY handles without a Slave, it reports the live
// DEC private-mode state observed on the ConPTY output stream.
func (p *PTY) Raw() bool {
	p.tb.Helper()
	if p.Slave != nil {
		p.mu.Lock()
		if p.closed {
			p.mu.Unlock()
			return false
		}
		var mode uint32
		err := windows.GetConsoleMode(windows.Handle(p.Slave.Fd()), &mode)
		runtime.KeepAlive(p.Slave)
		p.mu.Unlock()
		if err != nil {
			p.tb.Fatalf("matrixtest: reading the PTY's console mode: %v", err)
			return false
		}
		const cookedMask = windows.ENABLE_ECHO_INPUT |
			windows.ENABLE_LINE_INPUT |
			windows.ENABLE_PROCESSED_INPUT |
			windows.ENABLE_QUICK_EDIT_MODE
		return mode&cookedMask == 0 && mode&windows.ENABLE_VIRTUAL_TERMINAL_INPUT != 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return false
	}
	return p.rawModes != 0
}

func (p *PTY) record() {
	defer close(p.done)
	buf := make([]byte, 4096)
	for {
		n, err := p.outRead.Read(buf)
		if n > 0 {
			p.mu.Lock()
			if !p.closed {
				p.out.Write(buf[:n])
				p.scanVTModesLocked(buf[:n])
			}
			p.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (p *PTY) applyVTModeLocked(mode int, enable bool) {
	if mode == 25 {
		if !enable {
			p.rawModes |= decModeCursorHiddenBit
		} else {
			p.rawModes &^= decModeCursorHiddenBit
		}
		return
	}
	bit := decPrivateRawModeBit(mode)
	if bit == 0 {
		return
	}
	if enable {
		p.rawModes |= bit
	} else {
		p.rawModes &^= bit
	}
}

func (p *PTY) scanVTModesLocked(data []byte) {
	const (
		vtGround = iota
		vtEsc
		vtCSIStart
		vtCSIParams
	)
	for _, b := range data {
		switch p.vtState {
		case vtGround:
			if b == 0x1b {
				p.vtState = vtEsc
			}
		case vtEsc:
			switch b {
			case '[':
				p.vtState = vtCSIStart
				p.vtPrivate = false
				p.vtParam = 0
				p.vtHasParam = false
				p.vtParamCount = 0
			case 0x1b:
				p.vtState = vtEsc
			default:
				p.vtState = vtGround
			}
		case vtCSIStart:
			switch {
			case b == '?':
				p.vtPrivate = true
				p.vtState = vtCSIParams
			case b >= '0' && b <= '9':
				p.vtParam = int(b - '0')
				p.vtHasParam = true
				p.vtState = vtCSIParams
			case b == 0x1b:
				p.vtState = vtEsc
			default:
				p.vtState = vtGround
			}
		case vtCSIParams:
			switch {
			case b >= '0' && b <= '9':
				if p.vtParam < 100000 {
					p.vtParam = p.vtParam*10 + int(b-'0')
				}
				p.vtHasParam = true
			case b == ';':
				if p.vtHasParam && p.vtParamCount < len(p.vtParams) {
					p.vtParams[p.vtParamCount] = p.vtParam
					p.vtParamCount++
				}
				p.vtParam = 0
				p.vtHasParam = false
			case b == 'h' || b == 'l':
				if p.vtPrivate {
					enable := b == 'h'
					for i := range p.vtParamCount {
						p.applyVTModeLocked(p.vtParams[i], enable)
					}
					if p.vtHasParam {
						p.applyVTModeLocked(p.vtParam, enable)
					}
				}
				p.vtState = vtGround
			case b == 0x1b:
				p.vtState = vtEsc
			default:
				p.vtState = vtGround
			}
		}
	}
}

var (
	kernel32                = windows.NewLazySystemDLL("kernel32.dll")
	procCreatePseudoConsole = kernel32.NewProc("CreatePseudoConsole")
	procResizePseudoConsole = kernel32.NewProc("ResizePseudoConsole")
	procClosePseudoConsole  = kernel32.NewProc("ClosePseudoConsole")
)

const decModeCursorHiddenBit uint32 = 1 << 8

func decPrivateRawModeBit(mode int) uint32 {
	switch mode {
	case 1049:
		return 1 << 0
	case 2004:
		return 1 << 1
	case 1004:
		return 1 << 2
	case 1000:
		return 1 << 3
	case 1002:
		return 1 << 4
	case 1003:
		return 1 << 5
	case 1006:
		return 1 << 6
	case 9001:
		return 1 << 7
	default:
		return 0
	}
}
