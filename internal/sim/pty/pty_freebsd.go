package pty

import (
	"errors"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

func openFiles() (master, slave *os.File, err error) {
	// Use posix_openpt directly because /dev/ptmx requires loading the optional pty kernel module.
	fd, _, errno := unix.Syscall(unix.SYS_POSIX_OPENPT, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0, 0)
	if errno != 0 {
		return nil, nil, os.NewSyscallError("posix_openpt", errno)
	}
	master = os.NewFile(fd, "ptmx")
	n, err := unix.IoctlGetInt(int(fd), unix.TIOCGPTN)
	if err == nil {
		slave, err = openTTYFile("/dev/pts/" + strconv.Itoa(n))
	}
	if err != nil {
		return nil, nil, errors.Join(err, master.Close())
	}
	return master, slave, nil
}
