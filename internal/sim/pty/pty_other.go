//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !windows

package pty

import (
	"errors"
	"os"

	"github.com/lotekrelay/matrix/style"
)

func openDevice(style.Size) (device, *os.File, error) {
	return nil, nil, errors.ErrUnsupported
}
