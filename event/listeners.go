package event

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dispatch/late"
	"github.com/lotekrelay/matrix/state"
)

// Handlers are the functions that an element answers events with. Any of them may be nil.
type Handlers struct {
	OnClick       func(*MouseEvent) // Clicked with the left button, or Enter or Space was pressed while it had the focus.
	OnDoubleClick func(*MouseEvent) // Clicked twice in a row.
	OnContextMenu func(*MouseEvent) // Pressed with the right button, or the menu key was while it had the focus.
	OnMouseDown   func(*MouseEvent) // A button was pressed on it.
	OnMouseUp     func(*MouseEvent) // The button that was pressed on it was released, wherever the mouse is by then.
	OnMouseMove   func(*MouseEvent) // The mouse moved across it. While a button is held, moves are for the element it was pressed on.
	OnMouseEnter  func(*MouseEvent) // The mouse came onto it. This is for no other element.
	OnMouseLeave  func(*MouseEvent) // The mouse left it. This is for no other element.
	OnWheel       func(*WheelEvent) // The wheel was turned over it.

	OnKeyDown func(*KeyEvent) // A key was pressed, or repeats.
	OnKeyUp   func(*KeyEvent) // A key was released, where the terminal reports it.

	OnFocus func(*FocusEvent) // It, or something inside it, got the focus.
	OnBlur  func(*FocusEvent) // It, or something inside it, lost the focus.

	OnCopy  func(*ClipboardEvent) // The selection is about to be copied.
	OnCut   func(*ClipboardEvent) // The selection is about to be cut.
	OnPaste func(*ClipboardEvent) // Text was pasted.

	OnDragStart func(*DragEvent) // It is about to be dragged.
	OnDragEnd   func(*DragEvent) // It was let go of.
	OnDragEnter func(*DragEvent) // Something is dragged onto it.
	OnDragOver  func(*DragEvent) // Something is dragged across it. PreventDefault lets it be dropped here.
	OnDragLeave func(*DragEvent) // Something is dragged off it.
	OnDrop      func(*DragEvent) // Something was dropped on it.

	OnTransitionEnd func(*TransitionEvent) // It has arrived where its Transition took it.
}

// Listeners are the handlers of an element for both ways of an event. Those for the way up, where handlers usually
// belong, are its own fields. Those in Capture are for the way down, ahead of the elements inside.
type Listeners struct {
	Handlers
	Capture Handlers
}

// Listen adds listeners to elements that are on the screen, for a component that wraps children it knows nothing about.
// Those of a fragment are added to elements that appear in it later as well. For an element of your own, use its props.
func Listen(target element.Mounted, listeners Listeners) state.Cleanup {
	return late.Listen(target, &listeners)
}
