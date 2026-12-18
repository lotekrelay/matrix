//go:build linux

package matrixtest

import (
	"fmt"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

const ptyReadTermiosReq = unix.TCGETS

func openPTYSlave(master *os.File) (*os.File, error) {
	defer runtime.KeepAlive(master)
	fd := int(master.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		return nil, err
	}
	n, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	if err != nil {
		return nil, err
	}
	return os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
}

func waitPTYReadable(masterFd, wakeFd int) (masterReady, wakeReady, masterClosed bool, err error) {
	return waitPTYReadablePoll(masterFd, wakeFd)
}
