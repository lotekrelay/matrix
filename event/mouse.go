package event

import "github.com/lotekrelay/matrix/style"

// Pointer holds the common position, button, and modifier fields shared by
// pointer-based events.
type Pointer struct {
	style.Point             // Terminal cell coordinates of the pointer.
	Local       style.Point // Pointer coordinates relative to CurrentTarget's top-left corner.
	Button      MouseButton // Button involved in the event, or currently held button during moves (MouseNone if none).
	Mod         ModMask     // Active modifier keys.
	Propagation
}

// MouseButton identifies a mouse button.
type MouseButton uint8

// Mouse buttons.
const (
	MouseNone MouseButton = iota
	MouseLeft
	MouseMiddle
	MouseRight
	MouseButton4
	MouseButton5
)

// MouseAction identifies the kind of mouse input in a [MouseEvent].
type MouseAction uint8

// Mouse actions.
const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMove
)

// MouseEvent represents a mouse button press, release, or pointer movement.
type MouseEvent struct {
	Pointer
	Action MouseAction
	Clicks int // Consecutive click count on the same cell (for example, 2 for a double-click).
}

// WheelEvent represents a mouse scroll wheel event.
type WheelEvent struct {
	Pointer
	Delta style.Point // Scroll delta in cells.
}

// DragEvent represents an in-app element drag (via a Drag prop) or external
// files dragged into the terminal.
//
// When the terminal does not report drop coordinates for external files, the
// event targets the currently focused element.
type DragEvent struct {
	Pointer
	Data  any    // Payload from the dragged element's Drag prop; nil for external files.
	Files []File // External files dropped into the terminal; if unhandled by OnDrop, their paths are pasted as text.
}

// File describes a local file or directory dropped into the terminal.
type File struct {
	Path  string // Filesystem path.
	IsDir bool   // True if Path refers to a directory.
}
