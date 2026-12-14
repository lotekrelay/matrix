//go:build darwin

package utils

import (
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	ptyReadTermiosReq = unix.TIOCGETA
	darwinPTYNameLen  = 128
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
