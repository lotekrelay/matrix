package dom

import (
	"image"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Kind is what a node is.
type Kind uint8

// Kinds of nodes.
const (
	Box     Kind = iota // It lays out children.
	Text                // It shows a text, and has no children.
	Drawing             // It shows cells or pixels that are drawn by hand, and has no children.
)

// runtimeStates are the states that only the runtime knows.
const runtimeStates = style.Hovered | style.FocusWithin | style.Focused | style.FocusVisible | style.Editing |
	style.Pressed | style.DropTarget | style.Dragged

// Attrs are what an element says about its node. They are made anew for each render and never change after that. The
// Kind of a node stays the same.
type Attrs struct {
	Kind Kind
	Tag  string // Name of the component, such as "Box".
	ID   string // Name to find it by.

	Label    string // What it is called.
	Role     string // What it is, as an ARIA role.
	Tooltip  string // Hint to show beside it.
	Shortcut string // Key that does what a press on it does, which the hint shows.

	State style.State // States that the props set. Those that only the runtime knows are ignored.

	Focusable bool // Can have the focus.
	AutoFocus bool // Takes the focus when it mounts.
	FocusTrap bool // Keeps the focus inside.
	TabIndex  int  // Place in the order of the Tab key. A negative one leaves it out.

	// Scroll is the offset that whoever has it wants the node to be at. If it is nil the node keeps its own, which
	// starts at StartScroll. OnScroll is called with the offset that the node is to scroll to, or has scrolled to if it
	// is its own. With a Scroll and no OnScroll the node cannot be scrolled.
	Scroll      *style.Point
	StartScroll style.Point
	OnScroll    func(offset style.Point)

	CaretAt *style.Point // Cell of the content that has the text caret, or nil.
	Drag    any          // Data of a drag that starts here, or nil.

	Style *style.Style // How it looks. Never nil, and kept, so it must not change.
	Theme *style.Theme // Theme of the node and of everything in it, or nil for the one around it.

	Listeners any // For the runtime: what is called on events.
	OnLayout  any // For the runtime: what is called on a new layout. With one, the node is reported in [Tree.Changed].

	Text    []text.Span // One paragraph, without escape sequences, of a node of the kind Text.
	Drawing *Picture    // What a node of the kind Drawing shows.
}

// Picture is what a [Drawing] shows. One of Cells, Pixels and Image is set, or both Cells and Pixels, one for each
// render mode.
type Picture struct {
	Cells  func(b *graphics.Buffer)       // Draws it in cells.
	Pixels func(fb *graphics.Framebuffer) // Draws it in pixels.
	Image  image.Image                    // Shows an image,
	Fit    graphics.Fit                   // fitted like this.
	Detail graphics.Detail                // What Text Mode favors when it shows pixels.

	// Size is how many cells it likes to have, in a direction that the style leaves open. Zero takes what there is. If
	// there are fewer columns for an Image, or its width is given, its height keeps in proportion.
	Size style.Size

	Revision uint64 // Another number means that it has to be drawn again.
}

// state returns the states that a sets.
func (a *Attrs) state() style.State { return a.State &^ runtimeStates }

// samePoint reports whether a and b are the same point, or both nil.
func samePoint(a, b *style.Point) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// Disabled reports whether a disables the node and what is in it.
func (a *Attrs) Disabled() bool { return a.State.Has(style.Disabled) }
