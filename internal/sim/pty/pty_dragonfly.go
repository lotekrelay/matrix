package pty

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// fiodname is struct fiodname_args: a buffer for the name of a device.
type fiodname struct {
	name *byte
	size uint32
}

// ioctlDeviceName is FIODNAME, _IOW('f', 120, struct fiodname_args).
const ioctlDeviceName = 0x80000000 | uint(unsafe.Sizeof(fiodname{}))<<16 | 'f'<<8 | 120

func openFiles() (master, slave *os.File, err error) {
	master, err = openTTYFile("/dev/ptmx")
	if err != nil {
		return nil, nil, err
	}
	// Package unix has no call for this request, only others that pass a pointer on. The size of what it points to is
	// a part of the request.
	name := make([]byte, 64)
	args := &fiodname{name: &name[0], size: uint32(len(name))}
	err = unix.IoctlSetWinsize(int(master.Fd()), ioctlDeviceName, (*unix.Winsize)(unsafe.Pointer(args)))
	if err == nil {
		slave, err = openTTYFile("/dev/" + unix.ByteSliceToString(name))
	}
	if err != nil {
		return nil, nil, errors.Join(err, master.Close())
	}
	return master, slave, nil
}
