//go:build darwin

package matrixtest

import (
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	ptyReadTermiosReq = unix.TIOCGETA
	darwinPTYNameLen  = 128
	darwinFDSetSize   = 1024
)

// darwinPTYNameBuf is a 128-byte buffer matching macOS's TIOCPTYGNAME (0x40807453) output size,
// anchored by a unix.Winsize header so we can route the ioctl through unix.IoctlSetWinsize
// (which calls libSystem.B.dylib's ioctl) instead of raw unix.Syscall(SYS_IOCTL, ...).
type darwinPTYNameBuf struct {
	hdr  unix.Winsize
	rest [darwinPTYNameLen - unsafe.Sizeof(unix.Winsize{})]byte
}

const (
	_ = uint(darwinPTYNameLen - unsafe.Sizeof(darwinPTYNameBuf{}))
	_ = uint(unsafe.Sizeof(darwinPTYNameBuf{}) - darwinPTYNameLen)
)

func openPTYSlave(master *os.File) (*os.File, error) {
	defer runtime.KeepAlive(master)
	fd := int(master.Fd())
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err != nil {
		return nil, err
	}
	if err := unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0); err != nil {
		return nil, err
	}
	var buf darwinPTYNameBuf
	if err := unix.IoctlSetWinsize(fd, unix.TIOCPTYGNAME, &buf.hdr); err != nil {
		return nil, err
	}
	name := unix.ByteSliceToString(unsafe.Slice((*byte)(unsafe.Pointer(&buf)), unsafe.Sizeof(buf)))
	runtime.KeepAlive(&buf)
	return os.OpenFile(name, os.O_RDWR|unix.O_NOCTTY, 0)
}

// waitPTYReadable waits until either masterFd or wakeFd becomes readable.
// On Darwin, XNU poll(2) can return POLLNVAL on /dev/ptmx, whereas select(2)
// waits reliably on PTY master descriptors.
func waitPTYReadable(masterFd, wakeFd int) (masterReady, wakeReady, masterClosed bool, err error) {
	if masterFd < 0 || masterFd >= darwinFDSetSize || wakeFd < 0 || wakeFd >= darwinFDSetSize {
		return waitPTYReadablePoll(masterFd, wakeFd)
	}
	nfds := max(masterFd, wakeFd) + 1
	var rfds unix.FdSet
	for {
		rfds.Zero()
		rfds.Set(masterFd)
		rfds.Set(wakeFd)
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
			return false, false, true, nil
		}
		if err != nil {
			return false, false, false, err
		}
		if rfds.IsSet(wakeFd) {
			return false, true, false, nil
		}
		if rfds.IsSet(masterFd) {
			return true, false, false, nil
		}
	}
}
