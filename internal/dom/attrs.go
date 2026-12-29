package dom

import (
	"image"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Kind identifies the role of a [Node].
type Kind uint8

// Node kinds.
const (
	Box     Kind = iota // Container that lays out child nodes.
	Text                // Leaf node that displays formatted text.
	Drawing             // Leaf node that displays custom cell or pixel graphics.
)

// runtimeStates are interactive states managed exclusively by the runtime.
const runtimeStates = style.Hovered | style.FocusWithin | style.Focused | style.FocusVisible | style.Editing |
	style.Pressed | style.DropTarget | style.Dragged

// Attrs holds the immutable attributes produced by an element for a [Node] on each render.
// A node's Kind must not change across renders.
type Attrs struct {
	Kind Kind
	Tag  string // Component name, such as "Box".
	ID   string // Optional lookup identifier.

	Label    string // Accessible label.
	Role     string // ARIA role.
	Tooltip  string // Hint text displayed alongside the node.
	Shortcut string // Keyboard shortcut for activating the node, shown in tooltips.

	State style.State // States set by element props; runtime-managed states are ignored.

	Focusable bool // Allows the node to receive focus.
	AutoFocus bool // Focuses the node when it mounts.
	FocusTrap bool // Traps focus navigation within this subtree.
	TabIndex  int  // Tab order position; negative values exclude the node from tab navigation.

	// Scroll controls the node's scroll offset externally. When nil, the node
	// manages its own scroll offset starting from StartScroll. OnScroll is called
	// with the requested offset (when controlled) or the new offset (when
	// uncontrolled). If Scroll is non-nil and OnScroll is nil, scrolling is disabled.
	Scroll      *style.Point
	StartScroll style.Point
	OnScroll    func(offset style.Point)

	CaretAt *style.Point // Content cell position of the text caret, or nil.
	Drag    any          // Payload for a drag starting on this node, or nil.

	Style *style.Style // Resolved base style; must be non-nil and treated as immutable.
	Theme *style.Theme // Theme override for this subtree, or nil to inherit the parent theme.

	Listeners any // Runtime-owned event listeners.
	OnLayout  any // Runtime-owned layout callback; when set, layout changes are reported in [Tree.Changed].

	Text    []text.Span // Single paragraph of text without escape sequences, for [Text] nodes.
	Drawing *Picture    // Custom graphics content, for [Drawing] nodes.
}

// Picture describes the graphics rendered by a [Drawing] node.
// Set one of Cells, Pixels, or Image, or both Cells and Pixels to provide
// separate implementations for each render mode.
type Picture struct {
	Cells  func(b *graphics.Buffer)       // Renders cell graphics.
	Pixels func(fb *graphics.Framebuffer) // Renders pixel graphics.
	Image  image.Image                    // Static image to render.
	Fit    graphics.Fit                   // Scaling mode for Image.
	Detail graphics.Detail                // Detail preference when rendering pixels in Text Mode.

	// Size specifies the preferred size in cells along any axis not constrained by style.
	// Zero takes available space. For an Image, height preserves aspect ratio when width
	// is fixed or constrained.
	Size style.Size

	Revision uint64 // Changing Revision triggers a redraw.
}

// state returns the prop-controlled states in a, excluding runtimeStates.
func (a *Attrs) state() style.State { return a.State &^ runtimeStates }

func samePoint(a, b *style.Point) bool {
	return a == b || a != nil && b != nil && *a == *b
}

// Disabled reports whether a marks the node and its subtree as disabled.
func (a *Attrs) Disabled() bool { return a.State.Has(style.Disabled) }
