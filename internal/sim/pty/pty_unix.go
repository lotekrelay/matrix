//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package pty

import (
	"errors"
	"image"
	"io"
	"os"

	"golang.org/x/sys/unix"

	"github.com/lotekrelay/matrix/style"
)

// unixDevice is a pseudo-terminal of a Unix system.
type unixDevice struct {
	master *os.File
	slave  *os.File
	wake   *os.File // Has something to read once the terminal is hung up.
	hang   *os.File // The other end of wake.
}

func openDevice(style.Size) (device, *os.File, error) {
	master, slave, err := openFiles()
	if err != nil {
		return nil, nil, err
	}
	wake, hang, err := os.Pipe()
	if err != nil {
		return nil, nil, errors.Join(err, master.Close(), slave.Close())
	}
	return &unixDevice{master: master, slave: slave, wake: wake, hang: hang}, slave, nil
}

// openTTYFile opens a terminal without making it the one that controls this process. It stays in blocking mode, since
// a program that inherits it would inherit the other mode too.
func openTTYFile(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), nil
}

func (t *unixDevice) Read(p []byte) (int, error) {
	// Closing a file does not end a read that blocks, so this waits first, for the pipe as well.
	hungUp, err := waitReadable(int(t.master.Fd()), int(t.wake.Fd()))
	switch {
	case err != nil:
		return 0, err
	case hungUp:
		return 0, io.EOF
	}
	return t.master.Read(p)
}

func (t *unixDevice) Write(p []byte) (int, error) {
	return t.master.Write(p)
}

func (t *unixDevice) setSize(size style.Size, cell image.Point) error {
	return unix.IoctlSetWinsize(int(t.master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{
		Col:    winsize(size.W),
		Row:    winsize(size.H),
		Xpixel: winsize(size.W * cell.X),
		Ypixel: winsize(size.H * cell.Y),
	})
}

func winsize(n int) uint16 {
	return uint16(min(max(n, 0), 1<<16-1))
}

func (t *unixDevice) raw() (bool, error) {
	mode, err := unix.IoctlGetTermios(int(t.slave.Fd()), ioctlGetTermios)
	if err != nil {
		return false, err
	}
	return mode.Lflag&(unix.ECHO|unix.ICANON|unix.ISIG) == 0, nil
}

func (t *unixDevice) hangUp() {
	_ = t.hang.Close()
}

func (t *unixDevice) close() error {
	slaveErr := t.slave.Close()
	if errors.Is(slaveErr, os.ErrClosed) {
		slaveErr = nil // It may well be closed once a program has it.
	}
	return errors.Join(t.master.Close(), slaveErr, t.wake.Close())
}

// pollReadable waits until there is something to read from a terminal, or until wake is closed on the other end.
func pollReadable(master, wake int) (hungUp bool, err error) {
	fds := []unix.PollFd{
		{Fd: int32(master), Events: unix.POLLIN},
		{Fd: int32(wake), Events: unix.POLLIN},
	}
	for {
		if _, err := unix.Poll(fds, -1); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return false, err
		}
		return fds[1].Revents != 0, nil
	}
}
