package pty

import (
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// ptmget matches OpenBSD's struct ptmget, returning both PTY file descriptors and their device names.
type ptmget struct {
	master, slave         int32
	masterName, slaveName [16]byte
}

// ioctlPtmGet is PTMGET, _IOR('t', 1, struct ptmget).
const ioctlPtmGet = 0x40000000 | uint(unsafe.Sizeof(ptmget{}))<<16 | 't'<<8 | 1

func openFiles() (master, slave *os.File, err error) {
	ptm, err := openTTYFile("/dev/ptm")
	if err != nil {
		return nil, nil, err
	}
	defer ptm.Close()
	// x/sys/unix lacks a dedicated PTMGET helper; IoctlSetWinsize forwards the
	// pointer directly, and ioctlPtmGet already encodes sizeof(ptmget).
	var pair ptmget
	if err := unix.IoctlSetWinsize(int(ptm.Fd()), ioctlPtmGet, (*unix.Winsize)(unsafe.Pointer(&pair))); err != nil {
		return nil, nil, err
	}
	unix.CloseOnExec(int(pair.master))
	unix.CloseOnExec(int(pair.slave))
	return os.NewFile(uintptr(pair.master), unix.ByteSliceToString(pair.masterName[:])),
		os.NewFile(uintptr(pair.slave), unix.ByteSliceToString(pair.slaveName[:])), nil
}
