package style

import "github.com/lotekrelay/matrix/internal/names"

// Switch turns something on or off. Its zero value is not set, which leaves it to the component.
type Switch uint8

// Switch positions.
const (
	SwitchAuto Switch = iota // Not set.
	On
	Off
)

// OnOff returns [On] if on is true, and [Off] otherwise.
func OnOff(on bool) Switch {
	if on {
		return On
	}
	return Off
}

// Display selects how an element lays out its children.
type Display uint8

// Layout algorithms.
const (
	DisplayAuto Display = iota // The component's own.
	DisplayFlex                // In one row or column that flexes.
	DisplayGrid                // In rows and columns at once.
	DisplayNone                // Not at all: the element keeps its state, but takes no space and no input.
)

// Direction is the main axis of a container and the order of its children along it.
type Direction uint8

// Directions. Components with an orientation, such as a slider or a divider, follow them as well.
const (
	DirectionAuto Direction = iota // The component's own. A plain box stacks its children.
	Row
	Column
	RowReverse
	ColumnReverse
)

// Align places things along an axis. As in CSS box alignment, one vocabulary serves every property.
type Align uint8

// Alignments.
const (
	AlignAuto    Align = iota // The component's own.
	Start                     // Against the start of the axis.
	Center                    // In the middle.
	End                       // Against the end of the axis.
	Stretch                   // As long as the axis.
	SpaceBetween              // Apart, with the outer ones against the ends.
	SpaceAround               // Apart, with half a space at the ends.
	SpaceEvenly               // Apart, with a whole space at the ends.
)

// Position selects what the offsets of an element are measured from.
type Position uint8

// Positioning schemes.
const (
	PositionAuto     Position = iota // The component's own.
	PositionRelative                 // In the flow.
	PositionAbsolute                 // Out of the flow, against the sides of the parent.
	PositionSticky                   // In the flow until it would scroll away, then held at a side: the top, unless another has an offset.
)

// Overflow selects what becomes of content that does not fit.
type Overflow uint8

// Overflow behaviors.
const (
	OverflowUnset   Overflow = iota // The component's own. It is not the "auto" of CSS, which is OverflowScroll.
	OverflowVisible                 // It shows outside of the box.
	OverflowHidden                  // It is cut off.
	OverflowScroll                  // It is cut off, and scrolls into view.
)

// PointerEvents selects whether the mouse can hit an element.
type PointerEvents uint8

// Hit-test behaviors.
const (
	PointerAuto PointerEvents = iota // The component's own.
	PointerHit                       // It can.
	PointerNone                      // It reaches what is behind the element.
)

// MouseShape is the shape of the mouse pointer over an element, by its CSS cursor keyword.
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

// String returns the CSS cursor keyword of m.
func (m MouseShape) String() string {
	return names.MouseShape(uint8(m))
}

// TextWrap selects what becomes of a line of text that does not fit.
type TextWrap uint8

// Wrapping modes.
const (
	WrapAuto     TextWrap = iota // The component's own: prose wraps at words, and code does not wrap.
	WrapWord                     // It breaks between words.
	WrapChar                     // It breaks between characters.
	WrapNone                     // It runs on.
	WrapTruncate                 // It ends in an ellipsis.
)

// TextDirection is the base direction of a paragraph of bidirectional text.
type TextDirection uint8

// Paragraph directions.
const (
	DirInherit TextDirection = iota // That of what is around it, and left to right at the top.
	DirLTR                          // Left to right.
	DirRTL                          // Right to left.
	DirAuto                         // That of the first character that has one.
)
