package event

import (
	"time"

	"github.com/lotekrelay/matrix/style"
)

// Event is an input event dispatched through the runtime event loop.
type Event interface {
	isInputEvent()
}

// Phase identifies the current stage of event propagation.
type Phase uint8

// Event propagation phases.
const (
	PhaseNone    Phase = iota // Event is not being propagated.
	PhaseCapture              // Top-down traversal toward Target.
	PhaseTarget               // Handler execution on Target itself.
	PhaseBubble               // Bottom-up traversal from Target to root.
)

// Target describes a mounted element referenced by an event's propagation fields.
type Target interface {
	ID() string
	Tag() string
	Bounds() style.Rect
}

// Propagation holds dispatch metadata and flow-control state shared across input events.
type Propagation struct {
	Target        Target    // Deepest element targeted by the event.
	CurrentTarget Target    // Element whose handler is currently running.
	Phase         Phase     // Active propagation phase.
	TimeStamp     time.Time // Dispatch timestamp recorded by the runtime.
}

// StopPropagation halts delivery to remaining handlers and root subscribers.
func (p *Propagation) StopPropagation() {
	panic("not implemented")
}

// PropagationStopped reports whether StopPropagation has been called.
func (p *Propagation) PropagationStopped() bool {
	panic("not implemented")
}

// PreventDefault suppresses the runtime's default action for the event.
func (p *Propagation) PreventDefault() {
	panic("not implemented")
}

// DefaultPrevented reports whether PreventDefault has been called.
func (p *Propagation) DefaultPrevented() bool {
	panic("not implemented")
}

// FocusDirection selects a cardinal direction for spatial focus movement.
type FocusDirection uint8

// Spatial focus directions.
const (
	FocusUp FocusDirection = iota
	FocusDown
	FocusLeft
	FocusRight
)

// FocusEvent reports that an element gained or lost keyboard focus.
type FocusEvent struct {
	RelatedTarget Target // Element losing or gaining focus alongside Target.
	Propagation
}

// PasteEvent carries text received from a bracketed paste sequence.
type PasteEvent struct {
	Text string // Raw pasted text.
	Propagation
}

func (PasteEvent) isInputEvent() {}

// ResizeEvent reports a change in terminal viewport dimensions.
type ResizeEvent struct {
	Width   int  // New viewport width in cells.
	Height  int  // New viewport height in cells.
	Resumed bool // True when emitted upon terminal resume from suspend or exec.
}

func (ResizeEvent) isInputEvent() {}

// DroppedPath represents an existing filesystem path parsed from dropped paste text.
type DroppedPath struct {
	Path  string // Cleaned path on disk.
	IsDir bool   // Reports whether Path is a directory.
}

// ParseDroppedPaths extracts existing file and directory paths from pasted drop text.
func ParseDroppedPaths(text string) []DroppedPath {
	panic("not implemented")
}
