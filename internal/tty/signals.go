package tty

import "os"

// Signals is what the system tells the process about its terminal. Each channel holds one signal of a kind until it is
// received, so none has to be received in time.
type Signals struct {
	Resize  chan os.Signal // The terminal may have another size.
	Suspend chan os.Signal // The process is asked to stop, as with Ctrl+Z in the shell. See [Terminal.Suspend].
	Resume  chan os.Signal // The process runs again after it was stopped, by whatever. The terminal has lost its modes.
	End     chan os.Signal // The process is asked to end. See [Raise].
}

func (s *Signals) init() {
	s.Resize = make(chan os.Signal, 1)
	s.Suspend = make(chan os.Signal, 1)
	s.Resume = make(chan os.Signal, 1)
	s.End = make(chan os.Signal, 4)
}

// Signals returns the channels for signals. They are never closed, and are silent unless [Terminal.StartSignals] was
// called.
func (t *Terminal) Signals() Signals {
	return t.signals
}
