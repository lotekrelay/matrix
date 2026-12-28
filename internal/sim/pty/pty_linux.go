package pty

import (
	"errors"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

const ioctlGetTermios = unix.TCGETS

func openFiles() (master, slave *os.File, err error) {
	master, err = openTTYFile("/dev/ptmx")
	if err != nil {
		return nil, nil, err
	}
	fd := int(master.Fd())
	if err = unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err == nil {
		var n int
		if n, err = unix.IoctlGetInt(fd, unix.TIOCGPTN); err == nil {
			slave, err = openTTYFile("/dev/pts/" + strconv.Itoa(n))
		}
	}
	if err != nil {
		return nil, nil, errors.Join(err, master.Close())
	}
	return master, slave, nil
}

func waitReadable(master, wake int) (hungUp bool, err error) {
	return pollReadable(master, wake)
}
