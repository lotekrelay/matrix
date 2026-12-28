package tty

import (
	"errors"

	"golang.org/x/sys/unix"
)

// waitReadable waits until in or wake can be read. It uses select, since poll on macOS does not wait for /dev/tty but
// calls it invalid.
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

// canRead reports whether fd can be read right now.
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
