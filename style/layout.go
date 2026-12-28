package style

// Display selects the container layout algorithm.
type Display uint8

// Display modes.
const (
	DisplayFlex Display = iota // Flexbox layout.
	DisplayGrid                // Two-dimensional grid layout.
)

// FlexDirection selects the main axis and item ordering for flex containers.
type FlexDirection uint8

// Flex directions.
const (
	FlexColumn        FlexDirection = iota // Top to bottom.
	FlexRow                                // Left to right.
	FlexColumnReverse                      // Bottom to top.
	FlexRowReverse                         // Right to left.
)

// IsRow reports whether d lays out children horizontally.
func (d FlexDirection) IsRow() bool {
	panic("not implemented")
}

// IsReverse reports whether d reverses item order along the main axis.
func (d FlexDirection) IsReverse() bool {
	panic("not implemented")
}

// FlexWrap controls whether flex items wrap onto multiple lines.
type FlexWrap uint8

// Flex wrap modes.
const (
	NoWrap FlexWrap = iota // Keep all items on a single line.
	Wrap                   // Wrap overflowing items onto new lines.
)

// JustifyContent distributes flex items along the main axis.
type JustifyContent uint8

// Main-axis justification modes.
const (
	JustifyStart        JustifyContent = iota // Pack items at the start.
	JustifyCenter                             // Center items along the main axis.
	JustifyEnd                                // Pack items at the end.
	JustifySpaceBetween                       // Distribute remaining space between items.
	JustifySpaceAround                        // Place half-sized margins on outer edges.
	JustifySpaceEvenly                        // Place equal space before, between, and after items.
)

// AlignItems aligns children along the cross axis or within grid cells.
type AlignItems uint8

// Cross-axis alignment modes.
const (
	AlignAuto    AlignItems = iota // Inherit container default alignment.
	AlignStretch                   // Stretch items to fill the cross axis.
	AlignStart                     // Align items to the start edge.
	AlignCenter                    // Center items along the cross axis.
	AlignEnd                       // Align items to the end edge.
)

// OrDefault returns def when a is AlignAuto, otherwise a.
func (a AlignItems) OrDefault(def AlignItems) AlignItems {
	panic("not implemented")
}

// GridTrack describes the sizing rule for a grid column or row track.
type GridTrack struct{}

// Track returns a GridTrack with fixed or percentage dimension d.
func Track(d Dimension) GridTrack {
	panic("not implemented")
}

// Fr returns a flexible fractional GridTrack weighted by weight.
func Fr(weight float64) GridTrack {
	panic("not implemented")
}

// MinMax returns a GridTrack bounded by minTrack and maxTrack.
func MinMax(minTrack, maxTrack GridTrack) GridTrack {
	panic("not implemented")
}

// AutoFit repeats track to fit available space, collapsing empty tracks.
func AutoFit(track GridTrack) GridTrack {
	panic("not implemented")
}

// AutoFill repeats track to fit available space, keeping empty tracks.
func AutoFill(track GridTrack) GridTrack {
	panic("not implemented")
}

// Repeat duplicates tracks count times into a flat slice.
func Repeat(count int, tracks ...GridTrack) []GridTrack {
	panic("not implemented")
}

// GridAutoFlow controls grid auto-placement direction and dense packing.
type GridAutoFlow uint8

// Grid auto-flow modes.
const (
	GridFlowRow         GridAutoFlow = iota // Fill row by row.
	GridFlowColumn                          // Fill column by column.
	GridFlowRowDense                        // Fill row by row and backfill gaps.
	GridFlowColumnDense                     // Fill column by column and backfill gaps.
)

// IsColumn reports whether f places items column by column.
func (f GridAutoFlow) IsColumn() bool {
	panic("not implemented")
}

// IsDense reports whether f backfills earlier unoccupied cells.
func (f GridAutoFlow) IsDense() bool {
	panic("not implemented")
}

// Position selects how a box is positioned relative to its parent or scrollport.
type Position uint8

// Box positioning schemes.
const (
	PositionRelative Position = iota // Normal flow positioning.
	PositionAbsolute                 // Out-of-flow positioning anchored to the parent box.
	PositionSticky                   // In-flow box pinned against the nearest scroll ancestor.
)

// Overflow controls clipping and scrolling when children exceed box bounds.
type Overflow uint8

// Overflow behaviors.
const (
	OverflowVisible Overflow = iota // Draw overflowing children unclipped.
	OverflowHidden                  // Clip children to content bounds.
	OverflowScroll                  // Clip children and enable scrolling.
)

// PointerEvents controls whether a node participates in mouse hit-testing.
type PointerEvents uint8

// Pointer hit-test policies.
const (
	PointerAuto PointerEvents = iota // Receive mouse hit-tests normally.
	PointerNone                      // Ignore mouse hit-tests so events pass through.
)

// MouseShape selects the OSC 22 pointer cursor shown while hovering a node.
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
	panic("not implemented")
}

// TextAlign selects horizontal alignment for text, titles, and table cells.
type TextAlign uint8

// Horizontal text alignment modes.
const (
	TextAuto   TextAlign = iota // Use the element's default alignment.
	TextLeft                    // Align to the left edge.
	TextCenter                  // Center horizontally.
	TextRight                   // Align to the right edge.
)

// TextWrap controls line wrapping and truncation for overflowing text.
type TextWrap uint8

// Text wrapping modes.
const (
	WrapWord     TextWrap = iota // Wrap at word boundaries.
	WrapNone                     // Break only on explicit newlines.
	WrapChar                     // Wrap at grapheme boundaries.
	WrapTruncate                 // Keep single lines and truncate with an ellipsis.
)

// TextDirection sets the base paragraph direction for UAX #9 bidirectional text.
type TextDirection uint8

// Paragraph directions.
const (
	DirLTR  TextDirection = iota // Left-to-right.
	DirRTL                       // Right-to-left.
	DirAuto                      // Infer direction from the first strong rune.
)

// TextAttr is a bitmask of SGR character attributes.
type TextAttr uint16

// SGR text attribute flags.
const (
	AttrNone            TextAttr = 0
	AttrBold            TextAttr = 1 << iota // Bold intensity.
	AttrDim                                  // Dimmed intensity.
	AttrItalic                               // Italic text.
	AttrUnderline                            // Single straight underline.
	AttrCurlyUnderline                       // Curly underline (SGR 4:3).
	AttrDottedUnderline                      // Dotted underline (SGR 4:4).
	AttrDashedUnderline                      // Dashed underline (SGR 4:5).
	AttrBlink                                // Blinking text.
	AttrReverse                              // Swapped foreground and background.
	AttrStrikethrough                        // Strikethrough line.
)

// Has reports whether every bit in flag is set in a.
func (a TextAttr) Has(flag TextAttr) bool {
	panic("not implemented")
}

// Border presets for box-drawing container frames.
var (
	BorderNone           Border // Disables border drawing.
	BorderRounded        Border // Single-line border with rounded corners.
	BorderSingle         Border // Single-line border with square corners.
	BorderDouble         Border // Double-line box border.
	BorderHeavy          Border // Thick-line box border.
	BorderDashed         Border // Dashed single-line box border.
	BorderHalfBlock      Border // Outer half-block box border.
	BorderInnerHalfBlock Border // Inner half-block box border.
	BorderBar            Border // Flush block-bar edge border.
	BorderHairline       Border // Flush thin hairline edge border.
	BorderHidden         Border // Invisible space-filled border reserving 1 cell per side.
	BorderASCII          Border // Plain ASCII border using +, -, and |.
	BorderMarkdown       Border // Markdown table style border using | and -.
)

// Border defines the eight runes drawn around a bordered container.
type Border struct {
	TopLeft     rune
	Top         rune
	TopRight    rune
	Left        rune
	Right       rune
	BottomLeft  rune
	Bottom      rune
	BottomRight rune
}

// IsZero reports whether all eight border runes are zero.
func (b Border) IsZero() bool {
	panic("not implemented")
}

// BorderSides selects which sides of a [Border] draw and reserve layout space.
type BorderSides uint8

// Border side bitmask flags.
const (
	BorderAll    BorderSides = 0      // Draw all four sides.
	BorderTop    BorderSides = 1 << 0 // Draw the top side.
	BorderRight  BorderSides = 1 << 1 // Draw the right side.
	BorderBottom BorderSides = 1 << 2 // Draw the bottom side.
	BorderLeft   BorderSides = 1 << 3 // Draw the left side.
)

// HasTop reports whether the top border side is enabled.
func (s BorderSides) HasTop() bool {
	panic("not implemented")
}

// HasRight reports whether the right border side is enabled.
func (s BorderSides) HasRight() bool {
	panic("not implemented")
}

// HasBottom reports whether the bottom border side is enabled.
func (s BorderSides) HasBottom() bool {
	panic("not implemented")
}

// HasLeft reports whether the left border side is enabled.
func (s BorderSides) HasLeft() bool {
	panic("not implemented")
}

// Radius selects a corner rounding preset for surfaces.
type Radius uint8

// Corner radius presets.
const (
	RadiusAuto Radius = iota // Inherit component default rounding.
	RadiusNone               // Square corners.
	RadiusSM                 // Small radius.
	RadiusMD                 // Medium radius.
	RadiusLG                 // Large radius.
	RadiusPill               // Full capsule rounding.
	RadiusXL                 // Extra-large radius.
)

// String returns the lowercase name of r.
func (r Radius) String() string {
	panic("not implemented")
}
