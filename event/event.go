package event

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Event is any event of this package. They are always passed as pointers.
type Event interface {
	StopPropagation()
	PropagationStopped() bool
	PreventDefault()
	DefaultPrevented() bool
	event()
}

// Phase is how far an event is on its way through the tree.
type Phase uint8

// Phases.
const (
	PhaseNone    Phase = iota // Not on its way.
	PhaseCapture              // On its way down to the target.
	PhaseTarget               // At the target.
	PhaseBubble               // On its way back up.
)

// Propagation is what all events have in common: the elements they are about, and their way through the tree.
type Propagation struct {
	Target        *element.Host // Element that the event is for.
	CurrentTarget *element.Host // Element whose handler is running.
	RelatedTarget *element.Host // Element that the focus, the mouse or what is dragged has come from or goes to, if there is one.
	Phase         Phase         // How far the event is.
	TimeStamp     time.Time     // When it happened.

	stopped   bool
	prevented bool
}

// StopPropagation keeps the event from all handlers that are still to come.
func (p *Propagation) StopPropagation() {
	p.stopped = true
}

// PropagationStopped reports whether StopPropagation was called.
func (p *Propagation) PropagationStopped() bool {
	return p.stopped
}

// PreventDefault keeps Matrix from doing what it does after the handlers, such as to move the focus on Tab.
func (p *Propagation) PreventDefault() {
	p.prevented = true
}

// DefaultPrevented reports whether PreventDefault was called.
func (p *Propagation) DefaultPrevented() bool {
	return p.prevented
}

func (*Propagation) event() {}

// FocusEvent is an element getting or losing the focus.
type FocusEvent struct {
	Propagation
}

// ClipboardEvent is text on its way to or from the clipboard.
type ClipboardEvent struct {
	Text string // The text. A handler for copy or cut can put another one in its place.
	Propagation
}

// TransitionEvent is the end of a movement that [style.Style.Transition] has caused.
type TransitionEvent struct {
	Elapsed time.Duration // Time that it took.
	Propagation
}

// ResizeEvent is the terminal getting another size.
type ResizeEvent struct {
	style.Size      // The new size.
	Resumed    bool // The program has just got the terminal back, which may have changed meanwhile.
	Propagation
}
