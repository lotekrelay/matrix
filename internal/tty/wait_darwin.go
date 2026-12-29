package tty

import (
	"errors"

	"golang.org/x/sys/unix"
)

// waitReadable blocks until in or wake is readable.
// It uses select(2) because macOS poll(2) returns POLLNVAL for /dev/tty.
func waitReadable(in, wake int) (readiness, error) {
	if in < 0 || in >= unix.FD_SETSIZE || wake >= unix.FD_SETSIZE {
		return pollReadable(in, wake)
	}
	for {
		var fds unix.FdSet
		fds.Set(in)
		fds.Set(wake)
		_, err := unix.Select(max(in, wake)+1, &fds, nil, nil, nil)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case errors.Is(err, unix.EBADF):
			return readiness{in: true, wake: canRead(wake), invalid: true}, nil
		case err != nil:
			return readiness{}, err
		}
		return readiness{in: fds.IsSet(in), wake: fds.IsSet(wake)}, nil
	}
}

// canRead reports whether fd is immediately readable without blocking.
func canRead(fd int) bool {
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	for {
		_, err := unix.Poll(fds, 0)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		return err == nil && fds[0].Revents != 0
	}
}
