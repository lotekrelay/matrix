//go:build !unix && !windows

package session

import (
	"errors"
	"os"
)

// interruptSignals are terminal-generated signals delivered to the foreground process group.
var interruptSignals = []os.Signal{os.Interrupt}

func open(string) error { return errors.ErrUnsupported }
