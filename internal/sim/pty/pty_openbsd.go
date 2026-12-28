package pty

import (
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// ptmget is struct ptmget: both ends of a new pseudo-terminal, and their names.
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
	// Package unix has no call for this request, only others that pass a pointer on. The size of what it points to is
	// a part of the request.
	var pair ptmget
	if err := unix.IoctlSetWinsize(int(ptm.Fd()), ioctlPtmGet, (*unix.Winsize)(unsafe.Pointer(&pair))); err != nil {
		return nil, nil, err
	}
	unix.CloseOnExec(int(pair.master))
	unix.CloseOnExec(int(pair.slave))
	return os.NewFile(uintptr(pair.master), unix.ByteSliceToString(pair.masterName[:])),
		os.NewFile(uintptr(pair.slave), unix.ByteSliceToString(pair.slaveName[:])), nil
}
