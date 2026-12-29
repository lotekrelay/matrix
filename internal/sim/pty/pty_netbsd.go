package pty

import (
	"errors"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// ioctlPtsName is TIOCPTSNAME (_IOR('t', 72, struct ptmget)).
// x/sys/unix defines a legacy constant sized for older, shorter device names that mismatches unix.Ptmget.
const ioctlPtsName = 0x40000000 | uint(unsafe.Sizeof(unix.Ptmget{}))<<16 | 't'<<8 | 72

func openFiles() (master, slave *os.File, err error) {
	master, err = openTTYFile("/dev/ptmx")
	if err != nil {
		return nil, nil, err
	}
	fd := int(master.Fd())
	if err = unix.IoctlSetInt(fd, unix.TIOCGRANTPT, 0); err == nil {
		var names *unix.Ptmget
		if names, err = unix.IoctlGetPtmget(fd, ioctlPtsName); err == nil {
			slave, err = openTTYFile(unix.ByteSliceToString(names.Sn[:]))
		}
	}
	if err != nil {
		return nil, nil, errors.Join(err, master.Close())
	}
	return master, slave, nil
}
