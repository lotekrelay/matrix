package style

import "github.com/lotekrelay/matrix/internal/names"

// Switch is a tri-state boolean whose zero value means unset (defer to component defaults).
type Switch uint8

// Switch values.
const (
	SwitchAuto Switch = iota // Unset.
	On
	Off
)

// OnOff returns [On] when on is true and [Off] otherwise.
func OnOff(on bool) Switch {
	if on {
		return On
	}
	return Off
}

// Display selects an element's child layout algorithm.
type Display uint8

// Layout algorithms.
const (
	DisplayAuto Display = iota // Component default.
	DisplayFlex                // Single-axis flexbox layout.
	DisplayGrid                // Two-dimensional CSS grid layout.
	DisplayNone                // Hidden from layout and input while preserving component state.
)

// Direction sets a container's main axis and child order.
type Direction uint8

// Layout directions. Oriented components such as sliders and dividers also use these values.
const (
	DirectionAuto Direction = iota // Component default; plain boxes stack children vertically.
	Row
	Column
	RowReverse
	ColumnReverse
)

// Align controls box alignment along an axis, following CSS box alignment semantics.
type Align uint8

// Alignment options.
const (
	AlignAuto    Align = iota // Component default.
	Start                     // Pack toward the start of the axis.
	Center                    // Center along the axis.
	End                       // Pack toward the end of the axis.
	Stretch                   // Stretch to fill the axis.
	SpaceBetween              // Distribute evenly with outer items flush against the edges.
	SpaceAround               // Distribute evenly with half-size spacing at the edges.
	SpaceEvenly               // Distribute evenly with equal spacing between items and edges.
)

// Position selects how an element's positional offsets are calculated.
type Position uint8

// Positioning schemes.
const (
	PositionAuto     Position = iota // Component default.
	PositionRelative                 // Positioned within normal layout flow.
	PositionAbsolute                 // Removed from flow and offset relative to the parent's edges.
	PositionSticky                   // Scrolls in flow, then pins to an edge (top by default, or whichever edge has an offset).
)

// Overflow controls how content extending beyond an element's bounds is handled.
type Overflow uint8

// Overflow modes.
const (
	OverflowUnset   Overflow = iota // Component default (unlike CSS "auto", which corresponds to OverflowScroll).
	OverflowVisible                 // Render overflowing content outside the box.
	OverflowHidden                  // Clip overflowing content.
	OverflowScroll                  // Clip overflowing content and enable scrolling.
)

// PointerEvents controls whether an element participates in mouse hit testing.
type PointerEvents uint8

// Hit-testing modes.
const (
	PointerAuto PointerEvents = iota // Component default.
	PointerHit                       // Element receives pointer events.
	PointerNone                      // Pointer events pass through to underlying elements.
)

// MouseShape specifies the mouse cursor shape over an element, matching CSS cursor keywords.
type MouseShape uint8

// Mouse pointer shapes.
const (
	MouseShapeAuto MouseShape = iota
	MouseShapeDefault
	MouseShapePointer
	MouseShapeText
	MouseShapeCrosshair
	MouseShapeMove
	MouseShapeGrab
	MouseShapeGrabbing
	MouseShapeResizeEW
	MouseShapeResizeNS
	MouseShapeNotAllowed
	MouseShapeWait
	MouseShapeProgress
	MouseShapeHelp
)

// String returns the CSS cursor keyword for m.
func (m MouseShape) String() string {
	return names.MouseShape(uint8(m))
}

// TextWrap controls how overflowing lines of text wrap or truncate.
type TextWrap uint8

// Text wrapping modes.
const (
	WrapAuto     TextWrap = iota // Component default: prose wraps at word boundaries and code does not wrap.
	WrapWord                     // Wrap at word boundaries.
	WrapChar                     // Wrap between characters.
	WrapNone                     // Do not wrap.
	WrapTruncate                 // Truncate overflowing text with an ellipsis.
)

// TextDirection sets the base direction of a bidirectional text paragraph.
type TextDirection uint8

// Paragraph text directions.
const (
	DirInherit TextDirection = iota // Inherit from parent, defaulting to left-to-right at the root.
	DirLTR                          // Left-to-right.
	DirRTL                          // Right-to-left.
	DirAuto                         // Infer from the first strongly directional character.
)
