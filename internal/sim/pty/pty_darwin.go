package pty

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

const ioctlGetTermios = unix.TIOCGETA

func openFiles() (master, slave *os.File, err error) {
	master, err = openTTYFile("/dev/ptmx")
	if err != nil {
		return nil, nil, err
	}
	fd := int(master.Fd())
	if err = unix.IoctlSetInt(fd, unix.TIOCPTYGRANT, 0); err == nil {
		err = unix.IoctlSetInt(fd, unix.TIOCPTYUNLK, 0)
	}
	if err == nil {
		// x/sys/unix lacks a dedicated TIOCPTYGNAME helper; IoctlSetWinsize forwards the
		// pointer directly, and the ioctl code already encodes the 128-byte buffer size.
		var name [128]byte
		if err = unix.IoctlSetWinsize(fd, unix.TIOCPTYGNAME, (*unix.Winsize)(unsafe.Pointer(&name))); err == nil {
			slave, err = openTTYFile(unix.ByteSliceToString(name[:]))
		}
	}
	if err != nil {
		return nil, nil, errors.Join(err, master.Close())
	}
	return master, slave, nil
}

// waitReadable uses select instead of poll because macOS poll does not support terminal devices.
func waitReadable(master, wake int) (hungUp bool, err error) {
	if max(master, wake) >= unix.FD_SETSIZE {
		return pollReadable(master, wake)
	}
	for {
		var fds unix.FdSet
		fds.Set(master)
		fds.Set(wake)
		if _, err := unix.Select(max(master, wake)+1, &fds, nil, nil, nil); err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			return false, err
		}
		return fds.IsSet(wake), nil
	}
}
