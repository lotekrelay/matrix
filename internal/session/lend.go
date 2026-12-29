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

// takeAway runs mark, writes any cleanup bytes from clear, and resets window state
// so the terminal can be handed off to another process or the shell.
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

// regained marks the terminal as reclaimed from the shell with stale screen and window state.
func (s *Session) regained() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.away, s.stale = false, true
	s.shown, s.pointer = windowState{}, style.MouseShapeAuto
}

// Resumed clears the stale state so [Session.WriteFrame] resumes writing and
// reapplies window properties. Call it upon receiving a [*event.ResizeEvent]
// with Resumed set, before painting the next frame.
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

// handOver returns cleanup and window-reset sequences for forced handoff to the shell.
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

// Suspend stops the process and blocks until it is resumed, restoring terminal
// modes afterward. It returns [errors.ErrUnsupported] when job control is not
// available. clear works like the callback in [Session.Close] and is skipped if
// the process cannot be suspended. Flush any asynchronously queued frames before
// calling Suspend.
//
// A [*event.ResizeEvent] with Resumed set is delivered after resuming.
func (s *Session) Suspend(clear func() []byte) error {
	return s.suspendProcess(clear, false)
}

// SuspendAsked suspends the process in response to a [SuspendAsked] message.
// It is a no-op if the suspend signal was already handled.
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

// comeBack restores session state and triggers a resumed resize event after a failed or canceled handoff.
func (s *Session) comeBack() {
	s.regained()
	notify(s.resumed)
}

// Release pauses input reading and restores the terminal so another process can
// use it. clear works like the callback in [Session.Close]. Flush any
// asynchronously queued frames before calling Release. Until [Session.Restore],
// terminal interrupt and quit signals are ignored by this process so they affect
// only the foreground process.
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

// Restore reclaims the terminal after [Session.Release]. If re-entering raw
// mode fails, the session remains released. On success, a [*event.ResizeEvent]
// with Resumed set is delivered.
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

// takeInput stops ignoring interrupt signals and resumes terminal input reading.
func (s *Session) takeInput() {
	signal.Stop(s.interrupts)
	if s.releaser != nil {
		s.releaser.ResumeInput()
	}
}

// catchInterrupts absorbs terminal interrupt signals (such as Ctrl+C) while a
// child process owns the terminal, preventing them from terminating this process.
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

// files returns the standard I/O files to attach to a child process.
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

// Exec runs cmd with exclusive access to the terminal, releasing the session
// before execution and restoring it afterward. Any nil Stdin, Stdout, or Stderr
// fields on cmd default to the terminal's files. clear works as in [Session.Release].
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
