package tty

import "os"

// Signals delivers OS terminal lifecycle signals to the process.
// Channels are buffered so signals are not dropped if not immediately received.
type Signals struct {
	Resize  chan os.Signal // Terminal size may have changed.
	Suspend chan os.Signal // Process suspend requested (for example, Ctrl+Z). See [Terminal.Suspend].
	Resume  chan os.Signal // Process resumed after suspension; terminal modes must be re-applied.
	End     chan os.Signal // Process termination requested. See [Raise].
}

func (s *Signals) init() {
	s.Resize = make(chan os.Signal, 1)
	s.Suspend = make(chan os.Signal, 1)
	s.Resume = make(chan os.Signal, 1)
	s.End = make(chan os.Signal, 4)
}

// Signals returns the terminal signal channels.
// The channels are never closed and deliver no signals until [Terminal.StartSignals] is called.
func (t *Terminal) Signals() Signals {
	return t.signals
}
