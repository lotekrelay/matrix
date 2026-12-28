package event

import "github.com/lotekrelay/matrix/style"

// Pointer is what all events of the mouse have in common: where it is, and what is held down.
type Pointer struct {
	style.Point             // Cell of the terminal that it is on.
	Local       style.Point // The same cell, counted from the top left corner of CurrentTarget.
	Button      MouseButton // Button that the event is about. For a move it is the one that is held, or MouseNone.
	Mod         ModMask     // Modifier keys that are held.
	Propagation
}

// MouseButton is a button of the mouse.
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

// MouseAction is what the mouse did.
type MouseAction uint8

// Mouse actions.
const (
	MousePress MouseAction = iota
	MouseRelease
	MouseMove
)

// MouseEvent is a button going down or up, or the mouse moving.
type MouseEvent struct {
	Pointer
	Action MouseAction // What the mouse did.
	Clicks int         // How often in a row the button was pressed on the same cell: 2 for a double click.
}

// WheelEvent is the wheel turning.
type WheelEvent struct {
	Pointer
	Delta style.Point // Cells to scroll by.
}

// DragEvent is something dragged: an element with a Drag prop, or files from outside of the terminal.
//
// Where the terminal does not tell where files are dropped, they are for the element with the focus.
type DragEvent struct {
	Pointer
	Data  any    // Value of the Drag prop. Files have none.
	Files []File // Files from outside. If nothing handles OnDrop, their paths are pasted as text.
}

// File is a file or a directory on this computer.
type File struct {
	Path  string // Where it is.
	IsDir bool   // Whether it is a directory.
}
