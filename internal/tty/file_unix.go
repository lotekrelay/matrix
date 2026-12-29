//go:build unix

package tty

import (
	"errors"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

// fileSource reads from an os.File while polling a wake pipe so blocked reads can be interrupted.
type fileSource struct{ f, wakeR, wakeW *os.File }

func newFileSource(f *os.File) (source, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	return &fileSource{f: f, wakeR: r, wakeW: w}, nil
}

func (s *fileSource) read(p []byte) (int, error) {
	defer runtime.KeepAlive(s)
	ready, err := waitReadable(int(s.f.Fd()), int(s.wakeR.Fd()))
	if err != nil {
		return 0, err
	}
	if ready.wake {
		var drained [64]byte
		_, _ = s.wakeR.Read(drained[:])
		return 0, errWoken
	}
	if !ready.in {
		return 0, errWoken
	}
	n, err := s.f.Read(p)
	if n == 0 && err == nil && ready.invalid {
		err = unix.EBADF
	}
	return n, err
}

func (s *fileSource) wake() { _, _ = s.wakeW.Write([]byte{0}) }

func (s *fileSource) close() { closeFiles([]*os.File{s.wakeR, s.wakeW}) }

// readiness reports which file descriptors are ready to read without blocking.
type readiness struct {
	in, wake bool
	invalid  bool // Kernel refused to poll/select in; caller must probe with Read.
}

// pollReadable blocks in poll(2) until in or wake becomes readable.
func pollReadable(in, wake int) (readiness, error) {
	fds := []unix.PollFd{
		{Fd: int32(in), Events: unix.POLLIN},
		{Fd: int32(wake), Events: unix.POLLIN},
	}
	for {
		_, err := unix.Poll(fds, -1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return readiness{}, err
		}
		return readiness{
			in:      fds[0].Revents&(unix.POLLIN|unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0,
			wake:    fds[1].Revents != 0,
			invalid: fds[0].Revents&unix.POLLNVAL != 0,
		}, nil
	}
}
