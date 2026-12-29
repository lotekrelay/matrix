//go:build !unix && !windows

package tty

import (
	"io"
	"os"
)

// Placeholder paths for platforms without terminal support.
const (
	inputPath  = "/dev/tty"
	outputPath = "/dev/tty"
)

type system struct{}

func isTerminal(*os.File) bool { return false }

func (t *Terminal) open() (source, error) { return nil, nil }

func (t *Terminal) setRaw(Mode) error { return nil }

func (t *Terminal) setCooked() error { return nil }

func (t *Terminal) size() (Size, error) { return Size{}, ErrNoTerminal }

func newFileSource(f *os.File) (source, error) { return newStream(io.Reader(f)), nil }

// StartSignals is a no-op on platforms without terminal support.
func (t *Terminal) StartSignals() {}

// StopSignals is a no-op on platforms without terminal support.
func (t *Terminal) StopSignals() {}

// CanSuspend always returns false on platforms without terminal support.
func (t *Terminal) CanSuspend() bool { return false }

// Suspend always returns [ErrUnsupported] on platforms without terminal support.
func (t *Terminal) Suspend() error { return ErrUnsupported }

// Raise always returns [ErrUnsupported] on platforms without terminal support.
func Raise(os.Signal) error { return ErrUnsupported }
