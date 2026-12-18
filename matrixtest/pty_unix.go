//go:build linux || darwin

package matrixtest

import (
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// PTY is a pseudo-terminal for tests of the platform TTY backend. The
// application under test receives [PTY.Slave] as its terminal, while the test
// reads application output and writes input on the host side.
type PTY struct {
	// Slave is the terminal side, for [matrix.OpenTTY] or for a child process's stdin and stdout.
	Slave *os.File

	tb      TB
	master  *os.File
	wakeR   *os.File
	wakeW   *os.File
	mu      sync.Mutex
	writeMu sync.Mutex
	out     strings.Builder
	closed  bool
	done    chan struct{}
}

// OpenPTY opens a pseudo-terminal that closes when the test ends. It reports
// false where the system has none to give, such as a sandbox without /dev/ptmx.
func OpenPTY(tb TB) (*PTY, bool) {
	tb.Helper()
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, false
	}
	slave, err := openPTYSlave(master)
	if err != nil {
		_ = master.Close()
		return nil, false
	}
	wakeR, wakeW, err := os.Pipe()
	if err != nil {
		_ = slave.Close()
		_ = master.Close()
		return nil, false
	}
	p := &PTY{
		Slave:  slave,
		tb:     tb,
		master: master,
		wakeR:  wakeR,
		wakeW:  wakeW,
		done:   make(chan struct{}),
	}
	go p.record()
	tb.Cleanup(func() {
		_ = p.Close()
	})
	return p, true
}

// Close stops the background output recorder, waits for it to exit, and closes
// the PTY descriptors.
func (p *PTY) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	wakeW := p.wakeW
	p.wakeW = nil
	p.mu.Unlock()

	if wakeW != nil {
		_, _ = wakeW.Write([]byte{1})
		_ = wakeW.Close()
	}
	<-p.done

	_ = p.wakeR.Close()
	errSlave := p.Slave.Close()
	p.writeMu.Lock()
	errMaster := p.master.Close()
	p.writeMu.Unlock()
	if errMaster != nil {
		return errMaster
	}
	return errSlave
}

// SetSize sets the window size the terminal reports, in cells and in pixels.
func (p *PTY) SetSize(cols, rows, widthPx, heightPx int) {
	p.tb.Helper()
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	ws := &unix.Winsize{Col: uint16(cols), Row: uint16(rows), Xpixel: uint16(widthPx), Ypixel: uint16(heightPx)}
	err := unix.IoctlSetWinsize(int(p.master.Fd()), unix.TIOCSWINSZ, ws)
	runtime.KeepAlive(p.master)
	p.mu.Unlock()
	if err != nil {
		p.tb.Fatalf("matrixtest: setting the PTY window size: %v", err)
	}
}

// Type sends input to the application the way typing at the terminal does.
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
	if _, err := p.master.WriteString(input); err != nil {
		p.mu.Lock()
		closed = p.closed
		p.mu.Unlock()
		if closed {
			return
		}
		p.tb.Fatalf("matrixtest: typing into the PTY: %v", err)
	}
}

// Output returns everything written to the terminal so far.
func (p *PTY) Output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.out.String()
}

// WaitOutput waits until substr has been written to the terminal, failing the
// test after 5s.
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

// Raw reports whether the terminal is in raw input mode: it neither echoes nor
// edits input lines and does not turn control characters into signals.
func (p *PTY) Raw() bool {
	p.tb.Helper()
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return false
	}
	tio, err := unix.IoctlGetTermios(int(p.Slave.Fd()), ptyReadTermiosReq)
	runtime.KeepAlive(p.Slave)
	p.mu.Unlock()
	if err != nil {
		p.tb.Fatalf("matrixtest: reading the PTY's terminal modes: %v", err)
		return false
	}
	return tio.Lflag&(unix.ECHO|unix.ICANON|unix.ISIG) == 0
}

func (p *PTY) record() {
	defer close(p.done)
	defer runtime.KeepAlive(p.master)
	defer runtime.KeepAlive(p.wakeR)

	masterFd := int(p.master.Fd())
	wakeFd := int(p.wakeR.Fd())
	buf := make([]byte, 4096)
	for {
		masterReady, wakeReady, masterClosed, err := waitPTYReadable(masterFd, wakeFd)
		if err != nil || wakeReady || masterClosed {
			return
		}
		if masterReady {
			n, rerr := p.master.Read(buf)
			if n > 0 {
				p.mu.Lock()
				if !p.closed {
					p.out.Write(buf[:n])
				}
				p.mu.Unlock()
			}
			if rerr != nil {
				return
			}
		}
	}
}

func waitPTYReadablePoll(masterFd, wakeFd int) (masterReady, wakeReady, masterClosed bool, err error) {
	fds := []unix.PollFd{
		{Fd: int32(masterFd), Events: unix.POLLIN},
		{Fd: int32(wakeFd), Events: unix.POLLIN},
	}
	for {
		_, err = unix.Poll(fds, -1)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return false, false, false, err
		}
		if fds[1].Revents != 0 {
			return false, true, false, nil
		}
		if fds[0].Revents&unix.POLLIN != 0 {
			return true, false, false, nil
		}
		if fds[0].Revents&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 {
			return false, false, true, nil
		}
	}
}
