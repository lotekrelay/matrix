//go:build freebsd || netbsd || openbsd || dragonfly

package pty

import "golang.org/x/sys/unix"

const ioctlGetTermios = unix.TIOCGETA

func waitReadable(master, wake int) (hungUp bool, err error) {
	return pollReadable(master, wake)
}
