//go:build !unix && !windows

package session

import (
	"errors"
	"os"
)

// interruptSignals are those that keys send to every program on the terminal.
var interruptSignals = []os.Signal{os.Interrupt}

func open(string) error { return errors.ErrUnsupported }
