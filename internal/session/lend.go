package session

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/style"
)

// takeAway writes what clear returns and takes back what was set about the window. From then on nothing but the
// session itself writes to the terminal.
func (s *Session) takeAway(clear func() []byte, mark func()) error {
	if !s.lock() {
		return ErrStalled
	}
	defer s.unlock()
	seq := bytesOf(clear)
	caps := s.Caps()
	s.mu.Lock()
	mark()
	s.stale = true
	seq += s.takeOff(caps)
	s.mu.Unlock()
	if seq == "" {
		return nil
	}
	return s.write([]byte(seq))
}

// regained says that the terminal is back from the shell. It shows nothing of what was set.
func (s *Session) regained() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.away, s.stale = false, true
	s.shown, s.pointer = windowState{}, style.MouseShapeAuto
}

// Resumed says that everything will be drawn anew, so that [Session.WriteFrame] writes again. It also sets the window
// as it was. It is to be called for a [*event.ResizeEvent] that is Resumed, and before a last frame.
func (s *Session) Resumed() {
	s.mu.Lock()
	back := s.stale && !s.lent && !s.away
	if back {
		s.stale = false
	}
	s.mu.Unlock()
	if back {
		s.showWindow()
	}
}

// handOver returns what takes the program off the screen when it has not done so itself.
func (s *Session) handOver() string {
	caps := s.Caps()
	s.mu.Lock()
	here := s.raw && !s.lent && !s.away && !s.closed
	s.mu.Unlock()
	if !here {
		return ""
	}
	seq := bytesOf(s.cfg.HandOver)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.away, s.stale = true, true
	return seq + s.takeOff(caps)
}

// Suspend stops the process and returns when it is continued, with the terminal in its modes again. It returns
// [errors.ErrUnsupported] if there is no shell that could continue it. clear is as for [Session.Close], and is not
// called if the process will not be stopped. Frames that were handed to another goroutine are to be written before.
//
// A resize that is Resumed follows among the messages.
func (s *Session) Suspend(clear func() []byte) error {
	return s.suspendProcess(clear, false)
}

// SuspendAsked is [Session.Suspend] for a message [SuspendAsked]. It does nothing if the process was stopped meanwhile.
func (s *Session) SuspendAsked(clear func() []byte) error {
	return s.suspendProcess(clear, true)
}

func (s *Session) suspendProcess(clear func() []byte, asked bool) error {
	if err := s.checkAvailable(); err != nil {
		return err
	}
	if s.dev == nil || !s.dev.canSuspend() {
		return errors.ErrUnsupported
	}
	if asked && !s.dev.stopAsked.Load() {
		return nil
	}
	s.drain()
	if err := s.takeAway(clear, func() { s.away = true }); err != nil {
		s.comeBack()
		return err
	}
	stopped, err := s.dev.suspend(asked)
	if !stopped {
		s.comeBack()
		return err
	}
	select {
	case <-s.dev.continued:
	case <-s.dev.done:
	}
	return nil
}

// comeBack has everything drawn anew after the terminal was about to be given away, but was not.
func (s *Session) comeBack() {
	s.regained()
	notify(s.resumed)
}

// Release stops reading input and puts the terminal back as it was before the program, for another one to use. clear
// is as for [Session.Close]. Frames that were handed to another goroutine are to be written before. Until
// [Session.Restore], the keys that interrupt or quit a program are for the other one only.
func (s *Session) Release(clear func() []byte) error {
	s.mu.Lock()
	raw := s.raw
	switch {
	case s.closed:
		s.mu.Unlock()
		return ErrEnded
	case s.lent || s.away:
		s.mu.Unlock()
		return ErrLent
	}
	s.mu.Unlock()
	s.drain()
	if s.releaser != nil {
		s.releaser.PauseInput()
	}
	s.catchInterrupts()
	if !raw {
		s.mu.Lock()
		s.lent, s.stale = true, true
		s.mu.Unlock()
		return nil
	}
	err := s.takeAway(clear, func() { s.lent = true })
	if err == nil {
		err = s.restore()
	}
	if err == nil {
		return nil
	}
	s.mu.Lock()
	s.lent = false
	raw = s.raw
	s.mu.Unlock()
	if !raw {
		_ = s.enter()
	}
	s.takeInput()
	s.comeBack()
	return err
}

// Restore undoes [Session.Release]. If it fails, the terminal remains with the other program. A resize that is Resumed
// follows among the messages.
func (s *Session) Restore() error {
	s.mu.Lock()
	lent, started, closed := s.lent, s.started, s.closed
	s.mu.Unlock()
	switch {
	case closed:
		return ErrEnded
	case !lent:
		return nil
	case started:
		if err := s.enter(); err != nil {
			return err
		}
	}
	s.mu.Lock()
	s.lent = false
	s.mu.Unlock()
	s.takeInput()
	s.comeBack()
	return nil
}

// takeInput has the input and the keys that interrupt a program be for this one again.
func (s *Session) takeInput() {
	signal.Stop(s.interrupts)
	if s.releaser != nil {
		s.releaser.ResumeInput()
	}
}

// catchInterrupts takes the signals for keys such as Ctrl+C. The system sends them to this process as well as to the
// one that has the terminal, and they would end it.
func (s *Session) catchInterrupts() {
	in, out, _ := s.files()
	if s.Modes().Without&FeatureSignals != 0 || !IsTerminal(in) && !IsTerminal(out) {
		return
	}
	for _, sig := range interruptSignals {
		if !signal.Ignored(sig) {
			signal.Notify(s.interrupts, sig)
		}
	}
}

// files returns the files with which another program uses the terminal.
func (s *Session) files() (in, out, errOut *os.File) {
	in, out, errOut = os.Stdin, os.Stdout, os.Stderr
	if s.releaser != nil {
		ttyIn, ttyOut := s.releaser.TTYFiles()
		if ttyIn != nil {
			in = ttyIn
		}
		if ttyOut != nil {
			out, errOut = ttyOut, ttyOut
		}
	}
	return in, out, errOut
}

// Exec lends the terminal to cmd, and returns when that has ended. The standard streams that cmd does not set are the
// terminal. clear is as for [Session.Release].
func (s *Session) Exec(cmd *exec.Cmd, clear func() []byte) error {
	if cmd == nil {
		return nil
	}
	if err := s.checkAvailable(); err != nil {
		return err
	}
	if err := s.Release(clear); err != nil {
		return err
	}
	in, out, errOut := s.files()
	if cmd.Stdin == nil {
		cmd.Stdin = in
	}
	if cmd.Stdout == nil {
		cmd.Stdout = out
	}
	if cmd.Stderr == nil {
		cmd.Stderr = errOut
	}
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, tokenEnv+"=")
	})
	runErr := cmd.Run()
	restoreErr := s.Restore()
	if runErr != nil {
		return runErr
	}
	return restoreErr
}
