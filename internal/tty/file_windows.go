package tty

import (
	"os"
	"runtime"
	"sync/atomic"

	"golang.org/x/sys/windows"
)

// fileSource reads a file with calls that wait, and that CancelIoEx stops.
type fileSource struct {
	f       *os.File
	reading atomic.Bool
	woken   atomic.Bool
}

func newFileSource(f *os.File) (source, error) { return &fileSource{f: f}, nil }

func (s *fileSource) read(p []byte) (n int, err error) {
	err = s.cancelable(func() (err error) {
		n, err = s.f.Read(p)
		return err
	})
	if n > 0 {
		return n, nil
	}
	return 0, err
}

// cancelable runs read. It returns errWoken if wake keeps that from starting or cuts it short.
func (s *fileSource) cancelable(read func() error) error {
	s.reading.Store(true)
	defer s.reading.Store(false)
	if s.woken.Swap(false) {
		return errWoken
	}
	err := read()
	if err != nil && s.woken.Swap(false) {
		return errWoken
	}
	return err
}

func (s *fileSource) wake() {
	s.woken.Store(true)
	if s.reading.Load() {
		_ = windows.CancelIoEx(windows.Handle(s.f.Fd()), nil)
		runtime.KeepAlive(s.f)
	}
}

func (s *fileSource) close() {}
