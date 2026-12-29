package event

import (
	"time"

	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Event is implemented by all event types in this package. Concrete events are
// always passed as pointers.
type Event interface {
	StopPropagation()
	PropagationStopped() bool
	PreventDefault()
	DefaultPrevented() bool
	event()
}

// Phase identifies the current stage of event dispatch through the tree.
type Phase uint8

// Event dispatch phases.
const (
	PhaseNone    Phase = iota // Not currently being dispatched.
	PhaseCapture              // Descending from root toward Target.
	PhaseTarget               // Dispatched at Target.
	PhaseBubble               // Bubbling from Target back toward root.
)

// Propagation holds the common metadata and dispatch state embedded in every
// [Event].
type Propagation struct {
	Target        *element.Host // Original target element of the event.
	CurrentTarget *element.Host // Element whose listener is currently executing.
	RelatedTarget *element.Host // Secondary element involved in focus, pointer, or drag transitions, if any.
	Phase         Phase         // Current dispatch phase.
	TimeStamp     time.Time     // Time when the event occurred.

	stopped   bool
	prevented bool
}

// StopPropagation prevents any subsequent handlers from receiving the event.
func (p *Propagation) StopPropagation() {
	p.stopped = true
}

// PropagationStopped reports whether [Propagation.StopPropagation] was called.
func (p *Propagation) PropagationStopped() bool {
	return p.stopped
}

// PreventDefault cancels Matrix's default post-dispatch action (such as moving
// focus on Tab).
func (p *Propagation) PreventDefault() {
	p.prevented = true
}

// DefaultPrevented reports whether [Propagation.PreventDefault] was called.
func (p *Propagation) DefaultPrevented() bool {
	return p.prevented
}

func (*Propagation) event() {}

// FocusEvent represents an element gaining or losing keyboard focus.
type FocusEvent struct {
	Propagation
}

// ClipboardEvent represents a copy, cut, or paste operation.
type ClipboardEvent struct {
	Text string // Clipboard text; OnCopy and OnCut handlers may modify it.
	Propagation
}

// TransitionEvent signals that a [style.Style.Transition] animation has
// finished.
type TransitionEvent struct {
	Elapsed time.Duration // Total transition duration.
	Propagation
}

// ResizeEvent signals a change in terminal dimensions.
type ResizeEvent struct {
	style.Size      // New terminal dimensions in cells.
	Resumed    bool // True when emitted after regaining the terminal from suspend or exec.
	Propagation
}
