package element

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/style"
)

// Node is a virtual DOM node rendered by Matrix.
type Node interface {
	isVNode()
}

// Element is an immutable virtual DOM descriptor implementing [Node].
type Element struct{}

// Key returns a shallow copy of e with sibling reconciliation key set.
func (e *Element) Key(key string) *Element {
	panic("not implemented")
}

func (*Element) isVNode() {}

// HostNode is a read-only handle to a mounted host element implementing [event.Target].
type HostNode struct{}

// ID returns the element identifier assigned via [Props.ID].
func (n *HostNode) ID() string {
	panic("not implemented")
}

// Tag returns the host element tag name such as "Box" or "Text".
func (n *HostNode) Tag() string {
	panic("not implemented")
}

// Bounds returns the computed outer border-box rectangle in terminal cells.
func (n *HostNode) Bounds() style.Rect {
	panic("not implemented")
}

// ContentRect returns the inner content rectangle inset by borders and padding.
func (n *HostNode) ContentRect() style.Rect {
	panic("not implemented")
}

// ClipRect returns Bounds intersected with enclosing overflow clip rectangles.
func (n *HostNode) ClipRect() style.Rect {
	panic("not implemented")
}

// ScrollOffset returns the current horizontal and vertical scroll offset in cells.
func (n *HostNode) ScrollOffset() (scrollX, scrollY int) {
	panic("not implemented")
}

// ScrollBounds returns the maximum horizontal and vertical scroll offsets in cells.
func (n *HostNode) ScrollBounds() (maxX, maxY int) {
	panic("not implemented")
}

// Truncated reports whether text content was clipped during the last paint pass.
func (n *HostNode) Truncated() bool {
	panic("not implemented")
}

// Parent returns the parent HostNode, or nil at a root or portal boundary.
func (n *HostNode) Parent() *HostNode {
	panic("not implemented")
}

// CursorShape selects the hardware terminal text caret shape (DECSCUSR).
type CursorShape uint8

// Hardware cursor shapes.
const (
	CursorBlock     CursorShape = iota // Block caret.
	CursorBar                          // Vertical bar caret.
	CursorUnderline                    // Horizontal underline caret.
)

// Cursor configures the hardware terminal text caret inside a host element.
type Cursor struct {
	Active bool        // Show the hardware caret when true.
	X      int         // 0-based column offset relative to ContentRect.
	Y      int         // 0-based row offset relative to ContentRect.
	Shape  CursorShape // Hardware caret glyph shape.
	Blink  bool        // Enable hardware caret blinking.
	Color  style.Color // Optional OSC 12 caret color override.
}

// ScrollOffset stores a 2D scroll position in terminal cells.
type ScrollOffset struct {
	X int // Horizontal scroll offset in cells.
	Y int // Vertical scroll offset in cells.
}

// Props configures a host element's identity, style, focus, scroll, cursor, and event handlers.
type Props struct {
	Key   string      // Reconciliation key among siblings.
	ID    string      // Element and focus target identifier.
	Style style.Style // Layout, border, surface, color, and text style.
	Ref   any         // Accepts *state.Ref[*HostNode], func(*HostNode), or func(*HostNode) func().

	Focusable bool // Allow the element to receive keyboard focus.
	AutoFocus bool // Claim focus on mount unless blocked by a focus trap.
	TabIndex  int  // Explicit tab order; negative excludes from tab cycling.
	FocusTrap bool // Restrict tab and spatial focus cycling to descendants.

	Scroll        *ScrollOffset // Controlled scroll offset; nil uses internal scroll state.
	DefaultScroll ScrollOffset  // Initial scroll offset on mount when Scroll is nil.

	Cursor Cursor // Hardware text cursor configuration.

	OnLayout func(style.Rect)   // Called with committed border-box bounds after layout.
	OnScroll func(ScrollOffset) // Called when user input requests a new scroll offset.

	OnClick            func(*event.MouseEvent)
	OnClickCapture     func(*event.MouseEvent)
	OnMouseDown        func(*event.MouseEvent)
	OnMouseDownCapture func(*event.MouseEvent)
	OnMouseUp          func(*event.MouseEvent)
	OnMouseUpCapture   func(*event.MouseEvent)
	OnMouseMove        func(*event.MouseEvent)
	OnMouseMoveCapture func(*event.MouseEvent)
	OnMouseEnter       func(*event.MouseEvent)
	OnMouseLeave       func(*event.MouseEvent)
	OnWheel            func(*event.MouseEvent)
	OnWheelCapture     func(*event.MouseEvent)
	OnKeyDown          func(*event.KeyEvent)
	OnKeyDownCapture   func(*event.KeyEvent)
	OnKeyUp            func(*event.KeyEvent)
	OnKeyUpCapture     func(*event.KeyEvent)
	OnFocus            func(*event.FocusEvent)
	OnFocusCapture     func(*event.FocusEvent)
	OnBlur             func(*event.FocusEvent)
	OnBlurCapture      func(*event.FocusEvent)
	OnPaste            func(*event.PasteEvent)
	OnPasteCapture     func(*event.PasteEvent)
}
