//go:build darwin

package matrix

import "golang.org/x/sys/unix"

const darwinFDSetSize = 1024

// waitTTYReadable waits until either inFd or wakeFd becomes readable.
// On Darwin, XNU poll(2) returns POLLNVAL immediately on /dev/tty, whereas
// select(2) waits properly on the controlling TTY's input queue.
func waitTTYReadable(inFd, wakeFd int) (inReady, wakeReady, inInvalid bool, err error) {
	if inFd >= darwinFDSetSize || wakeFd < 0 || wakeFd >= darwinFDSetSize {
		return waitTTYReadablePoll(inFd, wakeFd)
	}
	nfds := wakeFd + 1
	if inFd >= 0 && inFd+1 > nfds {
		nfds = inFd + 1
	}
	var rfds unix.FdSet
	for {
		rfds.Zero()
		rfds.Set(wakeFd)
		if inFd >= 0 {
			rfds.Set(inFd)
		}
		_, err = unix.Select(nfds, &rfds, nil, nil, nil)
		if err == unix.EINTR {
			continue
		}
		if err == unix.EBADF {
			fds := []unix.PollFd{{Fd: int32(wakeFd), Events: unix.POLLIN}}
			for {
				_, pollErr := unix.Poll(fds, 0)
				if pollErr == unix.EINTR {
					continue
				}
				if pollErr == nil && fds[0].Revents != 0 {
					return false, true, false, nil
				}
				break
			}
			if inFd < 0 {
				return false, false, false, err
			}
			return true, false, true, nil
		}
		if err != nil {
			return false, false, false, err
		}
		return inFd >= 0 && rfds.IsSet(inFd), rfds.IsSet(wakeFd), false, nil
	}
}
