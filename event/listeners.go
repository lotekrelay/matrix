package event

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dispatch/late"
	"github.com/lotekrelay/matrix/state"
)

// Handlers holds event callback functions for an element. Any field may be nil.
type Handlers struct {
	OnClick       func(*MouseEvent) // Left-click, or Enter/Space while focused.
	OnDoubleClick func(*MouseEvent) // Two consecutive clicks on the same cell.
	OnContextMenu func(*MouseEvent) // Right-click, or Menu key while focused.
	OnMouseDown   func(*MouseEvent) // Mouse button pressed on the element.
	OnMouseUp     func(*MouseEvent) // Mouse button released after pressing on the element, regardless of cursor position.
	OnMouseMove   func(*MouseEvent) // Pointer moved over the element, or anywhere while a button pressed on it is held.
	OnMouseEnter  func(*MouseEvent) // Pointer entered the element (does not bubble).
	OnMouseLeave  func(*MouseEvent) // Pointer left the element (does not bubble).
	OnWheel       func(*WheelEvent) // Scroll wheel turned over the element.

	OnKeyDown func(*KeyEvent) // Key pressed or repeated.
	OnKeyUp   func(*KeyEvent) // Key released, when reported by the terminal.

	OnFocus func(*FocusEvent) // Element or a descendant gained focus.
	OnBlur  func(*FocusEvent) // Element or a descendant lost focus.

	OnCopy  func(*ClipboardEvent) // Selection is being copied.
	OnCut   func(*ClipboardEvent) // Selection is being cut.
	OnPaste func(*ClipboardEvent) // Text was pasted.

	OnDragStart func(*DragEvent) // Drag gesture started on the element.
	OnDragEnd   func(*DragEvent) // Drag gesture ended.
	OnDragEnter func(*DragEvent) // Dragged item entered the element.
	OnDragOver  func(*DragEvent) // Dragged item moved over the element; call PreventDefault to allow dropping.
	OnDragLeave func(*DragEvent) // Dragged item left the element.
	OnDrop      func(*DragEvent) // Dragged item dropped on the element.

	OnTransitionEnd func(*TransitionEvent) // Style transition completed.
}

// Listeners pairs bubble-phase and capture-phase event handlers for an element.
// Embedded [Handlers] fields run during the bubble phase; Capture fields run
// during the capture phase before descendants.
type Listeners struct {
	Handlers
	Capture Handlers
}

// Listen attaches listeners imperatively to mounted elements, useful for
// wrapper components that do not construct their own children. When target is
// an [element.FragmentHandle], listeners also apply to elements mounted into
// the fragment later. Prefer element props when attaching listeners directly.
func Listen(target element.Mounted, listeners Listeners) state.Cleanup {
	return late.Listen(target, &listeners)
}
