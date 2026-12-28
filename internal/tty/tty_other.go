//go:build !unix && !windows

package tty

import (
	"io"
	"os"
)

// Here nothing is a terminal, and these files do not exist.
const (
	inputPath  = "/dev/tty"
	outputPath = "/dev/tty"
)

// system is what a terminal needs on a system that has none.
type system struct{}

func isTerminal(*os.File) bool { return false }

func (t *Terminal) open() (source, error) { return nil, nil }

func (t *Terminal) setRaw(Mode) error { return nil }

func (t *Terminal) setCooked() error { return nil }

func (t *Terminal) size() (Size, error) { return Size{}, ErrNoTerminal }

// newFileSource returns a source that reads f like any other stream.
func newFileSource(f *os.File) (source, error) { return newStream(io.Reader(f)), nil }

// StartSignals does nothing on a system without terminals.
func (t *Terminal) StartSignals() {}

// StopSignals undoes [Terminal.StartSignals].
func (t *Terminal) StopSignals() {}

// CanSuspend reports whether [Terminal.Suspend] works, which it does not.
func (t *Terminal) CanSuspend() bool { return false }

// Suspend returns [ErrUnsupported].
func (t *Terminal) Suspend() error { return ErrUnsupported }

// Raise returns [ErrUnsupported], and the caller has to exit.
func Raise(os.Signal) error { return ErrUnsupported }
