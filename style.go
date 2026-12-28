package matrix

import (
	"math"
	"reflect"
	"slices"
	"unsafe"
)

// Rect defines an axis-aligned rectangle in terminal cell coordinates.
type Rect struct {
	X, Y int // Top-left origin in terminal cell coordinates.
	W, H int // Width and height in terminal cells.
}

// Empty reports whether the rectangle has zero or negative area.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Right returns the exclusive right edge X + W.
func (r Rect) Right() int { return r.X + r.W }

// Bottom returns the exclusive bottom edge Y + H.
func (r Rect) Bottom() int { return r.Y + r.H }

// Contains reports whether cell coordinate (x, y) lies within r.
func (r Rect) Contains(x, y int) bool {
	return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
}

// Intersect returns the overlapping rectangle of r and o, or the zero [Rect] if disjoint.
func (r Rect) Intersect(o Rect) Rect {
	x1 := max(r.X, o.X)
	y1 := max(r.Y, o.Y)
	x2 := min(r.X+r.W, o.X+o.W)
	y2 := min(r.Y+r.H, o.Y+o.H)
	if x2 <= x1 || y2 <= y1 {
		return Rect{}
	}
	return Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

// Union returns the smallest bounding rectangle enclosing both r and o. Empty operands are ignored.
func (r Rect) Union(o Rect) Rect {
	if r.Empty() {
		return o
	}
	if o.Empty() {
		return r
	}
	x1 := min(r.X, o.X)
	y1 := min(r.Y, o.Y)
	x2 := max(r.X+r.W, o.X+o.W)
	y2 := max(r.Y+r.H, o.Y+o.H)
	return Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

// Inset shrinks r by edge insets e, clamping width and height to zero.
func (r Rect) Inset(e Edges) Rect {
	return Rect{
		X: r.X + e.Left,
		Y: r.Y + e.Top,
		W: max(0, r.W-e.Horizontal()),
		H: max(0, r.H-e.Vertical()),
	}
}

// InsetAll shrinks r uniformly by n cells on all four sides, clamping width and height to zero.
func (r Rect) InsetAll(n int) Rect {
	return r.Inset(All(n))
}

// TextAttr is a bitmask of character text attributes and underline decorations.
type TextAttr uint16

// TextAttr flags configure character text attributes and underline styles.
const (
	AttrNone TextAttr = 0
	AttrBold TextAttr = 1 << iota
	AttrDim
	AttrItalic
	AttrUnderline
	AttrCurlyUnderline
	AttrDottedUnderline
	AttrDashedUnderline
	AttrBlink
	AttrReverse
	AttrStrikethrough
)

// Has reports whether all bits in flag are present in a.
func (a TextAttr) Has(flag TextAttr) bool { return a&flag == flag }

// Border defines the eight box-drawing runes for a classic container border.
// The zero value ([BorderNone]) draws no border.
type Border struct {
	TopLeft, Top, TopRight          rune // Top corner and horizontal edge runes.
	Left, Right                     rune // Vertical edge runes.
	BottomLeft, Bottom, BottomRight rune // Bottom corner and horizontal edge runes.
}

// IsZero reports whether b defines no border runes ([BorderNone]).
func (b Border) IsZero() bool { return b == (Border{}) }

// Standard box-drawing presets for [Style.Border].
var (
	BorderNone           = Border{}
	BorderRounded        = Border{'╭', '─', '╮', '│', '│', '╰', '─', '╯'}
	BorderSingle         = Border{'┌', '─', '┐', '│', '│', '└', '─', '┘'}
	BorderDouble         = Border{'╔', '═', '╗', '║', '║', '╚', '═', '╝'}
	BorderHeavy          = Border{'┏', '━', '┓', '┃', '┃', '┗', '━', '┛'}
	BorderDashed         = Border{'┌', '┄', '┐', '┆', '┆', '└', '┄', '┘'}
	BorderHalfBlock      = Border{'▛', '▀', '▜', '▌', '▐', '▙', '▄', '▟'}
	BorderInnerHalfBlock = Border{'▗', '▄', '▖', '▐', '▌', '▝', '▀', '▘'}
	// BorderBar draws flush edge blocks (▎ left, ▕ right, ▁ top, ▔ bottom) that sit seamlessly
	// against a filled background with zero inner crack or outer bleed.
	BorderBar = Border{'▁', '▁', '▁', '▎', '▕', '▔', '▔', '▔'}
	// BorderHairline draws flush 1/8th-cell edge hairlines (▁ top, ▔ bottom, ▏ left, ▕ right)
	// that frame a filled surface with zero outer background halo and zero inner crack.
	BorderHairline = Border{'▁', '▁', '▁', '▏', '▕', '▔', '▔', '▔'}
	// borderInset draws hairlines on the inner side of the outermost cells, which all have the background of the
	// box. So none of them shows what is beneath, for which a cell has only one color.
	borderInset    = Border{'\U0001FB7D', '▔', '\U0001FB7E', '▏', '▕', '\U0001FB7C', '▁', '\U0001FB7F'}
	BorderHidden   = Border{' ', ' ', ' ', ' ', ' ', ' ', ' ', ' '}
	BorderASCII    = Border{'+', '-', '+', '|', '|', '+', '-', '+'}
	BorderMarkdown = Border{'|', '-', '|', '|', '|', '|', '-', '|'}
)

// BorderSides controls which edges of a classic container border are drawn.
// The zero value [BorderAll] draws all four sides whenever Border is non-zero (not [BorderNone]).
type BorderSides uint8

// BorderSides flags control which container edges render borders.
const (
	BorderAll    BorderSides = 0
	BorderTop    BorderSides = 1 << 0
	BorderRight  BorderSides = 1 << 1
	BorderBottom BorderSides = 1 << 2
	BorderLeft   BorderSides = 1 << 3
)

// HasTop reports whether the top border side is enabled.
func (s BorderSides) HasTop() bool { return s == 0 || s&BorderTop != 0 }

// HasRight reports whether the right border side is enabled.
func (s BorderSides) HasRight() bool { return s == 0 || s&BorderRight != 0 }

// HasBottom reports whether the bottom border side is enabled.
func (s BorderSides) HasBottom() bool { return s == 0 || s&BorderBottom != 0 }

// HasLeft reports whether the left border side is enabled.
func (s BorderSides) HasLeft() bool { return s == 0 || s&BorderLeft != 0 }

// Radius selects the Neo corner rounding preset for morphonic frames.
type Radius uint8

// Radius constants enumerate Neo corner rounding presets.
// The zero value [RadiusAuto] inherits the component's default corner rounding (or [RadiusMD] on raw surfaces).
const (
	RadiusAuto Radius = iota
	RadiusNone
	RadiusSM
	RadiusMD
	RadiusLG
	RadiusPill
	RadiusXL
)

// String returns the radius preset name.
func (r Radius) String() string {
	switch r {
	case RadiusAuto:
		return "auto"
	case RadiusNone:
		return "none"
	case RadiusSM:
		return "sm"
	case RadiusMD:
		return "md"
	case RadiusLG:
		return "lg"
	case RadiusXL:
		return "xl"
	case RadiusPill:
		return "pill"
	default:
		return "md"
	}
}

// Dimension represents an auto, fixed-cell, percentage, or clamped layout length.
type Dimension struct {
	value float64
	loVal float64
	hiVal float64
	unit  unitKind
	prefU unitKind
	loU   unitKind
	hiU   unitKind
}

// Auto returns an intrinsic/automatic layout [Dimension] (the zero value).
func Auto() Dimension { return Dimension{unit: unitAuto} }

// Cells returns a fixed terminal-cell [Dimension].
func Cells(n int) Dimension { return Dimension{value: float64(max(0, n)), unit: unitCells} }

// Pct returns a percentage [Dimension], p in [0, 100], relative to the parent extent.
func Pct(p float64) Dimension {
	if !(p > 0) { // NaN as well.
		p = 0
	}
	return Dimension{value: p, unit: unitPercent}
}

// Clamp returns a CSS clamp(min, preferred, max) [Dimension] that resolves preferred
// against the parent extent and clamps the result to [min, max] (with min taking precedence
// when min exceeds max). Pass [Auto] for min or max to leave that side unbounded.
func Clamp(minDim, preferred, maxDim Dimension) Dimension {
	loU, loVal := clampAtom(minDim)
	prefU, prefVal := clampAtom(preferred)
	hiU, hiVal := clampAtom(maxDim)
	if loU == unitAuto && hiU == unitAuto {
		return Dimension{value: prefVal, unit: prefU}
	}
	d := Dimension{
		value: prefVal,
		loVal: loVal,
		hiVal: hiVal,
		unit:  unitClamp,
		prefU: prefU,
		loU:   loU,
		hiU:   hiU,
	}
	if v, ok := d.isFixedCells(); ok {
		return Cells(v)
	}
	return d
}

// IsAuto reports whether d uses unconstrained automatic intrinsic sizing.
func (d Dimension) IsAuto() bool { return d.unit == unitAuto }

// Resolve computes the concrete cell count given a parent extent, returning false for [Auto]
// or a clamped dimension with an [Auto] preferred value.
func (d Dimension) Resolve(parent int) (int, bool) {
	v, ok := d.exact(parent)
	return wholeCells(v), ok
}

// exact is Resolve without rounding a percentage down to whole cells.
func (d Dimension) exact(parent int) (float64, bool) {
	if d.unit != unitClamp {
		return resolveDimAtom(d.unit, d.value, parent)
	}
	v, ok := resolveDimAtom(d.prefU, d.value, parent)
	if !ok {
		return 0, false
	}
	lo, hi := d.clampBounds(parent)
	return clamp(v, lo, hi), true
}

// Edges represents top, right, bottom, and left spacing in terminal cells.
type Edges struct {
	Top, Right, Bottom, Left int // Edge insets in terminal cells.
}

// All gives all four sides the same [Edges].
func All(n int) Edges { return Edges{Top: n, Right: n, Bottom: n, Left: n} }

// XY gives the left and right sides x cells and the top and bottom sides y cells.
func XY(x, y int) Edges { return Edges{Top: y, Right: x, Bottom: y, Left: x} }

// TRBL gives the top, right, bottom, and left sides their own number of cells.
func TRBL(t, r, b, l int) Edges { return Edges{Top: t, Right: r, Bottom: b, Left: l} }

// Horizontal returns Left + Right.
func (e Edges) Horizontal() int { return e.Left + e.Right }

// Vertical returns Top + Bottom.
func (e Edges) Vertical() int { return e.Top + e.Bottom }

// Display selects the container layout algorithm (Flexbox by default, or 2D CSS Grid).
type Display uint8

// Display constants choose between Flexbox and 2D CSS Grid container layout.
const (
	DisplayFlex Display = iota
	DisplayGrid
)

// FlexDirection defines the main axis orientation of a flex container.
type FlexDirection uint8

// FlexDirection constants define the main axis orientation of a flex container.
const (
	FlexColumn FlexDirection = iota
	FlexRow
	FlexColumnReverse
	FlexRowReverse
)

// IsRow reports whether d lays items out horizontally.
func (d FlexDirection) IsRow() bool { return d == FlexRow || d == FlexRowReverse }

// IsReverse reports whether d orders items in reverse along the main axis.
func (d FlexDirection) IsReverse() bool { return d == FlexRowReverse || d == FlexColumnReverse }

// FlexWrap controls whether flex items wrap onto multiple lines.
type FlexWrap uint8

// FlexWrap constants control line wrapping for flex items.
const (
	NoWrap FlexWrap = iota
	Wrap
)

// JustifyContent aligns items along a flex container's main axis.
type JustifyContent uint8

// JustifyContent constants align items along a flex container's main axis.
const (
	JustifyStart JustifyContent = iota
	JustifyCenter
	JustifyEnd
	JustifySpaceBetween
	JustifySpaceAround
	JustifySpaceEvenly
)

// AlignItems aligns items along the cross axis (or grid cell axis).
type AlignItems uint8

// AlignItems constants align items along the cross axis (or grid cell axis).
const (
	AlignAuto AlignItems = iota
	AlignStretch
	AlignStart
	AlignCenter
	AlignEnd
)

// OrDefault returns def when a is [AlignAuto], otherwise a.
func (a AlignItems) OrDefault(def AlignItems) AlignItems {
	if a == AlignAuto {
		return def
	}
	return a
}

// GridTrack defines the sizing rule for a single CSS Grid column or row track: a smallest and a largest
// size, or a flexible share in place of the largest. The zero value is Track(Auto()).
type GridTrack struct {
	min, max Dimension
	fr       float64
	repeat   trackRepeat
}

// Track creates a CSS Grid track of size d. A [Cells] track has that size, a [Pct] track is a share of the
// grid's size and is fitted to its content while that size is unknown. An [Auto] track is fitted to its
// content: it gives way down to the automatic minimum of its items when the grid is too small, and takes a
// share of the space left when the grid is larger.
//
// A [Clamp] track with a preferred size resolves like CSS clamp(). With an [Auto] preferred size it is
// fitted to its content between min and max, like CSS fit-content(max) with a floor, and takes no part in
// the space left unless max is [Auto]. In [MinMax] the same bounds hold for the side it is given for.
func Track(d Dimension) GridTrack { return GridTrack{min: d, max: d} }

// Fr creates a flexible fractional CSS Grid track (for example, Fr(1) or Fr(2)). It is no smaller than the
// automatic minimum of its items, as MinMax(Track(Auto()), Fr(weight)). A weight of 0 keeps it at that size.
func Fr(weight float64) GridTrack {
	// Within these bounds a weight always counts as flexible and sums stay finite.
	if !(weight > 1e-9) {
		weight = 1e-9
	}
	return GridTrack{fr: min(weight, 1e9)}
}

// MinMax creates a CSS Grid minmax(minTrack, maxTrack) track definition. A flexible minTrack counts as auto.
func MinMax(minTrack, maxTrack GridTrack) GridTrack {
	return GridTrack{min: minTrack.min, max: maxTrack.max, fr: maxTrack.fr}
}

// AutoFit repeats track as many times as fit in the container, collapsing empty tracks
// and their adjacent gaps so occupied tracks expand to fill the available space, mirroring
// CSS Grid repeat(auto-fit, track). When even one track exceeds the container, the single
// column clamps to the available space instead of overflowing. Rows are repeated to fill a height or
// [Style.MaxHeight] in cells; in a grid that is as high as its content the track occurs once.
func AutoFit(track GridTrack) GridTrack {
	track.repeat = trackRepeatAutoFit
	return track
}

// AutoFill repeats track as many times as fit in the container while preserving empty
// track slots, mirroring CSS Grid repeat(auto-fill, track). When even one track exceeds
// the container, the single column clamps to the available space instead of overflowing. Rows are repeated
// as for [AutoFit].
func AutoFill(track GridTrack) GridTrack {
	track.repeat = trackRepeatAutoFill
	return track
}

// Repeat repeats a track pattern count times, mirroring CSS Grid repeat(N, ...).
func Repeat(count int, tracks ...GridTrack) []GridTrack {
	if count <= 0 || len(tracks) == 0 {
		return nil
	}
	out := make([]GridTrack, 0, count*len(tracks))
	for range count {
		out = append(out, tracks...)
	}
	return out
}

// GridAutoFlow controls how auto-placed grid items fill rows and columns.
type GridAutoFlow uint8

// GridAutoFlow constants control automatic placement direction and dense packing.
const (
	GridFlowRow GridAutoFlow = iota
	GridFlowColumn
	GridFlowRowDense
	GridFlowColumnDense
)

// IsColumn reports whether auto-placement fills columns before rows.
func (f GridAutoFlow) IsColumn() bool { return f == GridFlowColumn || f == GridFlowColumnDense }

// IsDense reports whether auto-placement backfills earlier holes in the occupancy grid.
func (f GridAutoFlow) IsDense() bool { return f == GridFlowRowDense || f == GridFlowColumnDense }

// Position controls normal flow, absolute overlay, or scroll-pinned sticky positioning.
type Position uint8

// Position constants select normal flow, absolute overlay, or sticky positioning.
const (
	PositionRelative Position = iota
	PositionAbsolute
	PositionSticky
)

// Overflow controls container clipping and scrollport behavior.
type Overflow uint8

// Overflow constants control clipping and scroll container behavior.
const (
	OverflowVisible Overflow = iota
	OverflowHidden
	OverflowScroll
)

// MouseShape is the CSS cursor keyword the mouse pointer takes while over a node (OSC 22).
type MouseShape uint8

// MouseShape constants name pointer shapes after their CSS cursor keywords.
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

// String returns the CSS cursor keyword of the shape ("auto" for an unknown value).
func (m MouseShape) String() string {
	if int(m) < len(mouseShapeNames) {
		return mouseShapeNames[m]
	}
	return mouseShapeNames[MouseShapeAuto]
}

// PointerEvents controls whether a node itself captures mouse hit-tests.
type PointerEvents uint8

// PointerEvents constants control whether a node captures mouse hit tests.
const (
	PointerAuto PointerEvents = iota
	PointerNone
)

// TextAlign controls horizontal line alignment for text elements and border titles.
type TextAlign uint8

// TextAlign constants control horizontal line alignment for text and border titles.
const (
	// TextAuto is the zero value: the element's default alignment (left for text,
	// border titles, and table cells).
	TextAuto TextAlign = iota
	TextLeft
	TextCenter
	TextRight
)

// TextWrap controls how overflowing text is wrapped or truncated.
type TextWrap uint8

// TextWrap constants configure line wrapping and truncation behavior for text elements.
const (
	WrapWord TextWrap = iota
	WrapNone
	WrapChar
	WrapTruncate
)

// TextDirection specifies the base paragraph direction for bidirectional text rendering (UAX #9).
type TextDirection uint8

// TextDirection constants select the base paragraph direction for bidirectional text.
const (
	// DirLTR uses a left-to-right base direction (default; zero-allocation fast path for ASCII and LTR text).
	DirLTR TextDirection = iota
	// DirRTL uses a right-to-left base direction for scripts such as Arabic and Hebrew.
	DirRTL
	// DirAuto detects the base direction from the first strong directional character (UAX #9 P2/P3).
	DirAuto
)

// Opt holds an optional value without heap allocations. Set tells a zero value from none.
type Opt[T any] struct {
	Val T    // Stored value when Set is true.
	Set bool // Reports whether Val was explicitly configured.
}

// Some constructs a set [Opt] holding v.
func Some[T any](v T) Opt[T] { return Opt[T]{Val: v, Set: true} }

// OptInt holds an optional integer.
type OptInt = Opt[int]

// Int constructs a set [OptInt] holding v.
func Int(v int) OptInt { return Some(v) }

func (o Opt[T]) or(unset T) T {
	if o.Set {
		return o.Val
	}
	return unset
}

// Style specifies layout, spacing, border, Neo morphonic relief, color, and typography properties
// for a virtual DOM node. The builder methods, chained from [NewStyle], cover the common cases; every
// field can also be set directly, in a struct literal or on a style that builders returned.
type Style struct {
	// Sizing

	Width     Dimension // Preferred box width.
	Height    Dimension // Preferred box height.
	MinWidth  Dimension // Minimum box width.
	MaxWidth  Dimension // Maximum box width.
	MinHeight Dimension // Minimum box height.
	MaxHeight Dimension // Maximum box height.

	// Layout mode

	Display Display // Container layout algorithm (Flexbox or Grid).

	// Flexbox container & item properties

	FlexDirection  FlexDirection  // Main axis direction for flex children. [FlexRowReverse] and [FlexColumnReverse] lay them out last to first; set those on a [Box], as [Row] and [Col] set their own direction.
	FlexWrap       FlexWrap       // Controls single-line or multi-line flex wrapping.
	JustifyContent JustifyContent // Main-axis distribution of flex children.
	AlignItems     AlignItems     // Cross-axis alignment of children.
	AlignSelf      AlignItems     // Per-item override of the parent's AlignItems.
	FlexGrow       float64        // Flex growth factor for remaining main-axis space.
	FlexShrink     float64        // Flex shrink factor when overflowing: zero is the default factor of 1, a negative value never shrinks.
	FlexBasis      Dimension      // Initial main-axis size before growing or shrinking.
	Gap            int            // Uniform spacing between children in terminal cells.
	RowGap         OptInt         // Vertical gap between rows, in place of Gap when set, to 0 as well.
	ColGap         OptInt         // Horizontal gap between columns, in place of Gap when set, to 0 as well.

	// 2D CSS Grid container & item properties

	GridTemplateColumns []GridTrack  // Explicit column track definitions.
	GridTemplateRows    []GridTrack  // Explicit row track definitions.
	GridAutoColumns     GridTrack    // Size of every column past GridTemplateColumns that an item needs; the zero value is Track(Auto()).
	GridAutoRows        GridTrack    // Size of every row past GridTemplateRows that an item needs; the zero value is Track(Auto()).
	GridAutoFlow        GridAutoFlow // Placement direction and dense packing for auto-placed items.
	GridColumn          int          // 1-based explicit grid column start line (0 for auto).
	GridRow             int          // 1-based explicit grid row start line (0 for auto).
	ColSpan             int          // Number of grid columns spanned (0 or 1 for a single column).
	RowSpan             int          // Number of grid rows spanned (0 or 1 for a single row).
	JustifyItems        AlignItems   // Horizontal alignment of a grid's children in their cells, as AlignItems is the vertical one; [AlignAuto] stretches those without a width.
	JustifySelf         AlignItems   // Horizontal alignment of this grid item in its cell; [AlignAuto] takes the grid's JustifyItems.

	// Box model & positioning

	Padding                Edges         // Inner spacing between border and content.
	Margin                 Edges         // Outer spacing around the box.
	Position               Position      // Flow, absolute overlay, or sticky positioning mode.
	Top                    OptInt        // Optional top offset in terminal cells.
	Right                  OptInt        // Optional right offset in terminal cells.
	Bottom                 OptInt        // Optional bottom offset in terminal cells.
	Left                   OptInt        // Optional left offset in terminal cells.
	ZIndex                 int           // Stacking order among siblings; see [Style.Z].
	TranslateX, TranslateY int           // Visual and hit-test translation offsets in cells without affecting flow.
	Overflow               Overflow      // Clipping and scrollport behavior for overflowing content.
	PointerEvents          PointerEvents // Controls whether the box captures mouse hit-tests.
	MouseShape             MouseShape    // OSC 22 cursor shape shown while hovered.
	Layer                  bool          // Caches the painted subtree; see [Style.WithLayer].

	// Classic box-drawing border

	Border               Border      // Box-drawing runes for a classic container border.
	BorderSides          BorderSides // Sides that Border is drawn on and takes space on: any of [BorderTop], [BorderRight], [BorderBottom], [BorderLeft] combined with |, or [BorderAll].
	BorderColors         [4]Color    // Per-side border colors in top, right, bottom, left order.
	BorderTitle          string      // Optional title embedded in the top classic border; see [Style.WithBorderTitle].
	BorderTitleAlign     TextAlign   // Horizontal alignment of BorderTitle.
	BorderGradient       []Color     // Perceptual OKLCH gradient stops painted along the classic border; see [Style.WithBorderGradient].
	BorderGradientOffset int         // Starting cell offset for BorderGradient.

	// Native Neo morphonic directional relief

	Morph               bool      // Enables Neo morphonic surface rendering.
	SurfaceElevation    int       // Signed relief elevation in [-5, +5].
	SurfacePressed      bool      // Combines outer raised rim with carved inner well when true.
	SurfaceConvex       bool      // Enables dome-lit convex bevel lighting when true.
	SurfaceGlass        bool      // Enables translucent frosted-glass material when true.
	SurfaceFilled       bool      // Enables solid accent or foreground fill when true.
	SurfaceOpaque       bool      // Enables opaque filled-border hairline lighting when true.
	SurfaceTinted       bool      // Mixes role or foreground tint into the surface background when true.
	SurfaceBorderless   bool      // Omits the 1px rim hairline while preserving directional shadows.
	SurfaceShadow       bool      // Casts a directional drop shadow without changing layout geometry.
	SurfaceRadius       Radius    // Corner rounding preset for morphonic surfaces.
	SurfaceRole         ColorRole // Semantic accent role applied to the surface.
	SurfaceHovered      bool      // Enables hover lighting state on the surface.
	SurfaceFocused      bool      // Enables focus ring lighting on the surface.
	SurfaceActive       bool      // Enables active lighting state on the surface.
	SurfaceSkeleton     bool      // Renders the surface as a loading skeleton placeholder.
	surfacePulsePhase   float64
	surfaceWave         float64
	surfaceWaveElev     int
	surfaceWaveCoalesce bool
	surfaceFloats       bool // It lies over other content, whose edges it has to cover in whole cells.
	surfaceTween        surfaceTweenFrom
	surfaceTweenT       float64

	// Colors, gradients, shadows & typography

	FG             Color         // Foreground text color.
	BG             Color         // Background fill color.
	Attrs          TextAttr      // Attributes and underline of a text node ([Text], [RichText]) or [Span], combined with |, such as [AttrBold] | [AttrBlink]. The children of a box do not inherit them.
	UnderlineColor Color         // Custom SGR 58 underline color.
	GradientFrom   Color         // Starting color for horizontal text gradients.
	GradientTo     Color         // Ending color for horizontal text gradients.
	Shadow         bool          // Casts a classic one-cell shadow outside the right and bottom edges, taking no space in the layout. A morphonic surface ignores it; see [Style.ShadowHalo].
	ShadowColor    Color         // Color of Shadow, unset for the theme's dark shadow color. A translucent color tints the cells it falls on, an opaque one hides them.
	TextAlign      TextAlign     // Horizontal alignment for text content.
	TextWrap       TextWrap      // Wrapping or truncation mode for overflowing text.
	Direction      TextDirection // Base paragraph direction for bidirectional text (UAX #9); see [Style.Dir].
	LinkURL        string        // OSC 8 hyperlink target of a text node; see [Style.Link].
	Ornament       bool          // Marks the element's own text as decoration that [Selectable] leaves out of what it copies.
}

// NewStyle returns a blank immutable [Style] ready for fluent method chaining:
//
//	st := matrix.NewStyle().Pad(matrix.XY(2, 1)).GapAll(1).Elevation(2).Rounded(matrix.RadiusLG)
func NewStyle() Style { return Style{} }

// W sets the width: [Cells], [Pct] of the parent's width, [Clamp], or [Auto] for the intrinsic width.
func (s Style) W(d Dimension) Style { s.Width = d; return s }

// H sets the height: [Cells], [Pct] of the parent's height, [Clamp], or [Auto] for the intrinsic height.
func (s Style) H(d Dimension) Style { s.Height = d; return s }

// MinW sets the minimum width. A flex row does not shrink an item without one below the width its longest
// word needs, unless the item clips or scrolls; [Cells](0) lets it shrink further.
func (s Style) MinW(d Dimension) Style { s.MinWidth = d; return s }

// MaxW sets the maximum width.
func (s Style) MaxW(d Dimension) Style { s.MaxWidth = d; return s }

// MinH sets the minimum height. A flex column does not shrink an item without one below the height its
// content needs, unless the item clips or scrolls; [Cells](0) lets it shrink further.
func (s Style) MinH(d Dimension) Style { s.MinHeight = d; return s }

// MaxH sets the maximum height.
func (s Style) MaxH(d Dimension) Style { s.MaxHeight = d; return s }

// Flex configures proportional flex sizing matching CSS flex: <grow> 1 0
// ([Style.FlexGrow] set to grow, shrinking enabled, and [Style.FlexBasis] set to [Cells](0)).
func (s Style) Flex(grow float64) Style {
	s.FlexGrow = max(0, grow)
	s.FlexShrink = max(0, s.FlexShrink)
	s.FlexBasis = Cells(0)
	return s
}

// Grow sets [Style.FlexGrow].
func (s Style) Grow(g float64) Style { s.FlexGrow = g; return s }

// Shrink sets the factor by which the item shrinks when its siblings overflow the main axis. Without it
// the factor is 1; Shrink(0) keeps the item at its full size.
func (s Style) Shrink(sh float64) Style {
	if sh <= 0 {
		sh = -1
	}
	s.FlexShrink = sh
	return s
}

// Basis sets [Style.FlexBasis].
func (s Style) Basis(d Dimension) Style { s.FlexBasis = d; return s }

// Row configures horizontal Flexbox layout ([FlexRow]).
func (s Style) Row() Style { s.Display = DisplayFlex; s.FlexDirection = FlexRow; return s }

// Col configures vertical Flexbox layout ([FlexColumn]).
func (s Style) Col() Style { s.Display = DisplayFlex; s.FlexDirection = FlexColumn; return s }

// Grid configures 2D CSS Grid layout with column tracks cols.
func (s Style) Grid(cols ...GridTrack) Style {
	s.Display = DisplayGrid
	s.GridTemplateColumns = cols
	return s
}

// GridRows sets explicit CSS Grid row tracks.
func (s Style) GridRows(rows ...GridTrack) Style {
	s.Display = DisplayGrid
	s.GridTemplateRows = rows
	return s
}

// AutoFlow sets CSS Grid automatic placement flow.
func (s Style) AutoFlow(flow GridAutoFlow) Style { s.GridAutoFlow = flow; return s }

// Place positions an item at 1-based CSS Grid column and row indices.
func (s Style) Place(col, row int) Style { s.GridColumn, s.GridRow = col, row; return s }

// Span sets CSS Grid column and row spans.
func (s Style) Span(colSpan, rowSpan int) Style { s.ColSpan, s.RowSpan = colSpan, rowSpan; return s }

// WrapItems enables Flexbox multi-line wrapping.
func (s Style) WrapItems() Style { s.FlexWrap = Wrap; return s }

// GapAll sets the row and column gap in cells, except for one that [Style.GapXY] sets.
func (s Style) GapAll(cells int) Style { s.Gap = cells; return s }

// GapXY sets the column (x) and row (y) gaps in cells. Both take precedence over [Style.GapAll], a gap of 0
// included.
func (s Style) GapXY(colGap, rowGap int) Style {
	s.ColGap, s.RowGap = Int(colGap), Int(rowGap)
	return s
}

// Justify sets [Style.JustifyContent].
func (s Style) Justify(j JustifyContent) Style { s.JustifyContent = j; return s }

// Align sets [Style.AlignItems].
func (s Style) Align(a AlignItems) Style { s.AlignItems = a; return s }

// SelfAlign sets [Style.AlignSelf].
func (s Style) SelfAlign(a AlignItems) Style { s.AlignSelf = a; return s }

// Pad sets the padding, the space between border and content: [All], [XY], or [TRBL].
func (s Style) Pad(e Edges) Style { s.Padding = e; return s }

// WithMargin sets the margin, the space around the box: [All], [XY], or [TRBL].
func (s Style) WithMargin(e Edges) Style { s.Margin = e; return s }

// Translate shifts the laid-out box and its hit target in terminal cells without changing flow.
func (s Style) Translate(x, y int) Style { s.TranslateX, s.TranslateY = x, y; return s }

// Absolute enables [PositionAbsolute] overlay positioning.
func (s Style) Absolute() Style { s.Position = PositionAbsolute; return s }

// Sticky enables [PositionSticky] positioning: the box scrolls with the content of its nearest clipping or
// scrolling ancestor until it would pass one of its offsets ([Style.TopOffset], [Style.RightOffset],
// [Style.BottomOffset], [Style.LeftOffset]) from that ancestor's edges, and is held there while it fits in
// its parent. A side without an offset does not hold it; where two opposite offsets leave too little room,
// the top or left one holds. It is painted above siblings with the same
// [Style.ZIndex], and focus scrolls the siblings it covers clear of it.
func (s Style) Sticky() Style { s.Position = PositionSticky; return s }

// TopOffset sets the top offset in cells.
func (s Style) TopOffset(n int) Style { s.Top = Int(n); return s }

// RightOffset sets the right offset in cells.
func (s Style) RightOffset(n int) Style { s.Right = Int(n); return s }

// BottomOffset sets the bottom offset in cells.
func (s Style) BottomOffset(n int) Style { s.Bottom = Int(n); return s }

// LeftOffset sets the left offset in cells.
func (s Style) LeftOffset(n int) Style { s.Left = Int(n); return s }

// Z sets [Style.ZIndex], the stacking order among the children of one parent, for painting and mouse hits.
// It does not lift a box above anything outside its parent; use a [Portal] for that. Siblings with the same
// value stack in tree order, sticky ones on top.
func (s Style) Z(z int) Style { s.ZIndex = z; return s }

// Clip sets [OverflowHidden].
func (s Style) Clip() Style { s.Overflow = OverflowHidden; return s }

// Scroll sets [OverflowScroll].
func (s Style) Scroll() Style { s.Overflow = OverflowScroll; return s }

// WithLayer keeps the subtree's painted cells, clipped to the box, and repeats them while nothing in it or
// under it changes. It has no effect on a box with a translucent [Style.BG] or on a morphonic surface with
// a drop shadow ([Style.ShadowHalo]); those are painted as without it.
func (s Style) WithLayer() Style { s.Layer = true; return s }

// CursorShape sets the OSC 22 CSS mouse pointer shape while hovered.
func (s Style) CursorShape(shape MouseShape) Style { s.MouseShape = shape; return s }

// IgnorePointer makes the box itself transparent to mouse hit-testing ([PointerNone]).
func (s Style) IgnorePointer() Style { s.PointerEvents = PointerNone; return s }

// FGColor sets foreground color.
func (s Style) FGColor(c Color) Style { s.FG = c; return s }

// BGColor sets background color.
func (s Style) BGColor(c Color) Style { s.BG = c; return s }

// Bold enables bold text ([AttrBold]) on a text node. The children of a box do not inherit it.
func (s Style) Bold() Style { s.Attrs |= AttrBold; return s }

// Dim enables faint/dim text ([AttrDim]) on a text node. The children of a box do not inherit it.
func (s Style) Dim() Style { s.Attrs |= AttrDim; return s }

// Italic enables italic text ([AttrItalic]) on a text node. The children of a box do not inherit it.
func (s Style) Italic() Style { s.Attrs |= AttrItalic; return s }

// Underline enables single underline ([AttrUnderline]) on a text node. The children of a box do not
// inherit it.
func (s Style) Underline() Style { s.Attrs |= AttrUnderline; return s }

// CurlyUnderline enables wavy underline ([AttrCurlyUnderline], SGR 4:3) on a text node. The children of a
// box do not inherit it.
func (s Style) CurlyUnderline() Style { s.Attrs |= AttrCurlyUnderline; return s }

// DottedUnderline enables dotted underline ([AttrDottedUnderline], SGR 4:4) on a text node. The children of
// a box do not inherit it.
func (s Style) DottedUnderline() Style { s.Attrs |= AttrDottedUnderline; return s }

// DashedUnderline enables dashed underline ([AttrDashedUnderline], SGR 4:5) on a text node. The children of
// a box do not inherit it.
func (s Style) DashedUnderline() Style { s.Attrs |= AttrDashedUnderline; return s }

// Strikethrough enables strikethrough ([AttrStrikethrough]) on a text node. The children of a box do not
// inherit it.
func (s Style) Strikethrough() Style { s.Attrs |= AttrStrikethrough; return s }

// Reverse enables inverse video ([AttrReverse]) on a text node. The children of a box do not inherit it,
// and the box's own fill is not reversed.
func (s Style) Reverse() Style { s.Attrs |= AttrReverse; return s }

// WithUnderlineColor sets the SGR 58 color of a text node's underline, which one of the underline builders
// turns on. The children of a box do not inherit it.
func (s Style) WithUnderlineColor(c Color) Style { s.UnderlineColor = c; return s }

// drawnWith gives a foreground and background that are [DefaultColor] the RGB values the terminal draws
// them in.
func (s Style) drawnWith(d defaultColors) Style {
	s.FG, s.BG = s.FG.drawnAs(d.fg), s.BG.drawnAs(d.bg)
	return s
}

// Gradient sets a horizontal perceptual foreground color gradient. On a text node it fades once across each
// line, whatever spans that has; on a [Span] it fades across the text of the span.
func (s Style) Gradient(from, to Color) Style { s.GradientFrom, s.GradientTo = from, to; return s }

// AlignText sets horizontal text alignment ([TextLeft], [TextCenter], [TextRight]).
func (s Style) AlignText(a TextAlign) Style { s.TextAlign = a; return s }

// Dir sets the base paragraph direction ([DirLTR], [DirRTL], [DirAuto]) of a text node or of a box's border
// title. The children of a box do not inherit it, and it does not mirror the order of flex or grid items.
func (s Style) Dir(d TextDirection) Style { s.Direction = d; return s }

// WrapMode sets text wrapping behavior ([WrapWord], [WrapNone], [WrapChar], [WrapTruncate]).
func (s Style) WrapMode(w TextWrap) Style { s.TextWrap = w; return s }

// Link makes a text node an OSC 8 clickable hyperlink to url. On a box it does nothing, for the box or its
// children.
func (s Style) Link(url string) Style { s.LinkURL = url; return s }

// Decorative marks the element's own text as decoration, such as a selection mark or a scrollbar
// thumb: [Selectable] leaves it out of the text it copies.
func (s Style) Decorative() Style { s.Ornament = true; return s }

// WithBorder configures a classic box-drawing border (disabling morphonic surface mode).
func (s Style) WithBorder(b Border, sides ...BorderSides) Style {
	s.Morph = false
	s.Border = b
	if len(sides) > 0 {
		s.BorderSides = sides[0]
	}
	return s
}

// WithBorderColor sets classic border colors using CSS shorthand order:
// 1 color sets all four sides; 2 colors set top/bottom and right/left;
// 3 colors set top, right/left, and bottom; 4+ colors set top, right, bottom, and left.
func (s Style) WithBorderColor(c ...Color) Style {
	switch len(c) {
	case 0:
		return s
	case 1:
		s.BorderColors = [4]Color{c[0], c[0], c[0], c[0]}
	case 2:
		s.BorderColors = [4]Color{c[0], c[1], c[0], c[1]}
	case 3:
		s.BorderColors = [4]Color{c[0], c[1], c[2], c[1]}
	default:
		s.BorderColors = [4]Color{c[0], c[1], c[2], c[3]}
	}
	return s
}

// WithBorderGradient colors a classic border with perceptual OKLCH gradient stops that run clockwise from
// the top left corner, shifted by offset cells. A side with a color from [Style.WithBorderColor] keeps
// that color, and a morphonic surface ignores the gradient.
func (s Style) WithBorderGradient(offset int, stops ...Color) Style {
	s.BorderGradient = stops
	s.BorderGradientOffset = offset
	return s
}

// WithBorderTitle sets a title along the top edge of a classic border, cut with an ellipsis where it does
// not fit. It is not drawn on a border without a top side, with fewer than 3 cells between the corners, or
// on a morphonic surface.
func (s Style) WithBorderTitle(title string, align ...TextAlign) Style {
	s.BorderTitle = title
	if len(align) > 0 {
		s.BorderTitleAlign = align[0]
	}
	return s
}

// Surface enables native Neo morphonic rendering on this box (elevation 0 flat rim by default).
// Every builder below that shapes the surface turns it on too.
func (s Style) Surface() Style {
	s.Morph = true
	s.Border = BorderNone
	return s
}

// Elevation enables Neo morphonic relief at signed elevation level in [-5, +5]: positive raises
// the surface, negative carves it in. It replaces a relief set by [Style.Pressed].
func (s Style) Elevation(level int) Style {
	s = s.Surface()
	s.SurfacePressed = false
	s.SurfaceElevation = coerceElevation(level, MinElevation, MaxElevation)
	return s
}

// Pressed enables combined outer-raised + inner-carved pressed Neo relief at depth in [1, 5].
func (s Style) Pressed(depth ...int) Style {
	d := 2
	if len(depth) > 0 && depth[0] != 0 {
		d = absInt(depth[0])
	}
	s = s.Surface()
	s.SurfacePressed = true
	s.SurfaceElevation = -coerceElevation(d, 1, MaxElevation)
	return s
}

// Convex enables dome-lit convex Neo relief (positive elevation with inverted inner bevels). A surface that
// is not raised gets elevation 2.
func (s Style) Convex() Style {
	if s.SurfaceElevation <= 0 {
		s = s.Elevation(2)
	}
	s = s.Surface()
	s.SurfaceConvex = true
	return s
}

// Glass enables translucent frosted-glass Neo material and lit-edge specular hairline.
func (s Style) Glass() Style { s = s.Surface(); s.SurfaceGlass = true; return s }

// Filled enables high-contrast solid accent/foreground fill.
func (s Style) Filled() Style { s = s.Surface(); s.SurfaceFilled = true; return s }

// Opaque enables opaque filled-border hairline lighting on elevated panels.
func (s Style) Opaque() Style { s = s.Surface(); s.SurfaceOpaque = true; return s }

// Tinted mixes a little of the active role/text accent (about a tenth) into the surface material.
func (s Style) Tinted() Style { s = s.Surface(); s.SurfaceTinted = true; return s }

// Borderless hides the 1px border hairline while keeping full directional shadow relief.
func (s Style) Borderless() Style { s = s.Surface(); s.SurfaceBorderless = true; return s }

// ShadowHalo enables a directional drop shadow on a morphonic surface without altering its
// layout geometry (casting a 1-cell outer halo in native pixel terminals and a directional
// half-block drop shadow in text mode).
func (s Style) ShadowHalo() Style { s = s.Surface(); s.SurfaceShadow = true; return s }

// Rounded sets the Neo corner rounding preset (defaulting to [RadiusLG] if called without args).
func (s Style) Rounded(r ...Radius) Style {
	s = s.Surface()
	s.SurfaceRadius = RadiusLG
	if len(r) > 0 {
		s.SurfaceRadius = r[0]
	}
	return s
}

// Role sets the semantic Neo accent role ([RolePrimary], [RoleSecondary], [RoleSuccess], [RoleWarning], [RoleDanger]).
func (s Style) Role(role ColorRole) Style {
	s.SurfaceRole = role
	return s
}

// InteractionState annotates morphonic hovered, focused, and active states for dynamic lighting & focus rings.
func (s Style) InteractionState(hovered, focused, active bool) Style {
	s.SurfaceHovered = hovered
	s.SurfaceFocused = focused
	s.SurfaceActive = active
	return s
}

// Skeleton renders the surface as an animated Neo skeleton placeholder at normalized cycle phase in [0, 1).
func (s Style) Skeleton(pulsePhase float64) Style {
	s = s.Surface()
	s.SurfaceSkeleton = true
	s.surfacePulsePhase = normZero(pulsePhase)
	return s
}

// Equal reports whether s and o specify identical layout, visual, and morphonic properties.
//
//go:noinline
func (s Style) Equal(o Style) bool { // Inlined, it would copy both styles twice.
	return sameStyle(&s, &o)
}

// Merge returns s with every non-zero property of over laid on top. An elevation in over replaces the
// whole relief of s, pressed or not, as [Style.Elevation] does.
func (s Style) Merge(over Style) Style {
	if !over.Width.IsAuto() {
		s.Width = over.Width
	}
	if !over.Height.IsAuto() {
		s.Height = over.Height
	}
	if !over.MinWidth.IsAuto() {
		s.MinWidth = over.MinWidth
	}
	if !over.MaxWidth.IsAuto() {
		s.MaxWidth = over.MaxWidth
	}
	if !over.MinHeight.IsAuto() {
		s.MinHeight = over.MinHeight
	}
	if !over.MaxHeight.IsAuto() {
		s.MaxHeight = over.MaxHeight
	}
	if over.Display != 0 {
		s.Display = over.Display
	}
	if over.FlexDirection != 0 {
		s.FlexDirection = over.FlexDirection
	}
	if over.FlexWrap != 0 {
		s.FlexWrap = over.FlexWrap
	}
	if over.JustifyContent != 0 {
		s.JustifyContent = over.JustifyContent
	}
	if over.AlignItems != AlignAuto {
		s.AlignItems = over.AlignItems
	}
	if over.AlignSelf != AlignAuto {
		s.AlignSelf = over.AlignSelf
	}
	if over.FlexGrow != 0 {
		s.FlexGrow = over.FlexGrow
	}
	if over.FlexShrink != 0 {
		s.FlexShrink = over.FlexShrink
	}
	if !over.FlexBasis.IsAuto() {
		s.FlexBasis = over.FlexBasis
	}
	if over.Gap != 0 {
		s.Gap = over.Gap
	}
	if over.RowGap.Set {
		s.RowGap = over.RowGap
	}
	if over.ColGap.Set {
		s.ColGap = over.ColGap
	}
	if len(over.GridTemplateColumns) > 0 {
		s.GridTemplateColumns = over.GridTemplateColumns
	}
	if len(over.GridTemplateRows) > 0 {
		s.GridTemplateRows = over.GridTemplateRows
	}
	if over.GridAutoColumns != (GridTrack{}) {
		s.GridAutoColumns = over.GridAutoColumns
	}
	if over.GridAutoRows != (GridTrack{}) {
		s.GridAutoRows = over.GridAutoRows
	}
	if over.GridAutoFlow != 0 {
		s.GridAutoFlow = over.GridAutoFlow
	}
	if over.GridColumn != 0 {
		s.GridColumn = over.GridColumn
	}
	if over.GridRow != 0 {
		s.GridRow = over.GridRow
	}
	if over.ColSpan != 0 {
		s.ColSpan = over.ColSpan
	}
	if over.RowSpan != 0 {
		s.RowSpan = over.RowSpan
	}
	if over.JustifyItems != AlignAuto {
		s.JustifyItems = over.JustifyItems
	}
	if over.JustifySelf != AlignAuto {
		s.JustifySelf = over.JustifySelf
	}
	if over.Padding != (Edges{}) {
		s.Padding = over.Padding
	}
	if over.Margin != (Edges{}) {
		s.Margin = over.Margin
	}
	if over.Position != 0 {
		s.Position = over.Position
	}
	if over.Top.Set {
		s.Top = over.Top
	}
	if over.Right.Set {
		s.Right = over.Right
	}
	if over.Bottom.Set {
		s.Bottom = over.Bottom
	}
	if over.Left.Set {
		s.Left = over.Left
	}
	if over.TranslateX != 0 {
		s.TranslateX = over.TranslateX
	}
	if over.TranslateY != 0 {
		s.TranslateY = over.TranslateY
	}
	if over.ZIndex != 0 {
		s.ZIndex = over.ZIndex
	}
	if over.Overflow != 0 {
		s.Overflow = over.Overflow
	}
	if over.PointerEvents != 0 {
		s.PointerEvents = over.PointerEvents
	}
	if over.MouseShape != 0 {
		s.MouseShape = over.MouseShape
	}
	if over.Layer {
		s.Layer = true
	}
	if !over.Border.IsZero() {
		s.Border = over.Border
		s.Morph = false
	}
	if over.BorderSides != 0 {
		s.BorderSides = over.BorderSides
	}
	if over.BorderTitle != "" {
		s.BorderTitle = over.BorderTitle
	}
	if over.BorderTitleAlign != TextAuto {
		s.BorderTitleAlign = over.BorderTitleAlign
	}
	for i := range over.BorderColors {
		if over.BorderColors[i].IsSet() {
			s.BorderColors[i] = over.BorderColors[i]
		}
	}
	if len(over.BorderGradient) > 0 {
		s.BorderGradient = over.BorderGradient
	}
	if over.BorderGradientOffset != 0 {
		s.BorderGradientOffset = over.BorderGradientOffset
	}
	if over.Morph {
		s.Morph = true
		s.Border = BorderNone
	}
	if over.SurfaceElevation != 0 {
		s.SurfaceElevation, s.SurfacePressed = over.SurfaceElevation, false
	}
	if over.SurfacePressed {
		s.SurfacePressed = true
	}
	if over.SurfaceConvex {
		s.SurfaceConvex = true
	}
	if over.SurfaceGlass {
		s.SurfaceGlass = true
	}
	if over.SurfaceFilled {
		s.SurfaceFilled = true
	}
	if over.SurfaceOpaque {
		s.SurfaceOpaque = true
	}
	if over.SurfaceTinted {
		s.SurfaceTinted = true
	}
	if over.SurfaceBorderless {
		s.SurfaceBorderless = true
	}
	if over.SurfaceShadow {
		s.SurfaceShadow = true
	}
	if over.SurfaceRadius != RadiusAuto {
		s.SurfaceRadius = over.SurfaceRadius
	}
	if over.SurfaceRole != RoleDefault {
		s.SurfaceRole = over.SurfaceRole
	}
	if over.SurfaceHovered {
		s.SurfaceHovered = true
	}
	if over.SurfaceFocused {
		s.SurfaceFocused = true
	}
	if over.SurfaceActive {
		s.SurfaceActive = true
	}
	if over.SurfaceSkeleton {
		s.SurfaceSkeleton = true
	}
	if over.surfacePulsePhase != 0 {
		s.surfacePulsePhase = over.surfacePulsePhase
	}
	if over.surfaceWave != 0 {
		s.surfaceWave = over.surfaceWave
	}
	if over.surfaceWaveElev != 0 {
		s.surfaceWaveElev = over.surfaceWaveElev
	}
	if over.surfaceFloats {
		s.surfaceFloats = true
	}
	if over.surfaceWaveCoalesce {
		s.surfaceWaveCoalesce = true
	}
	if over.surfaceTween.Set {
		s.surfaceTween = over.surfaceTween
	}
	if over.surfaceTweenT != 0 {
		s.surfaceTweenT = over.surfaceTweenT
	}
	if over.FG.IsSet() {
		s.FG = over.FG
	}
	if over.BG.IsSet() {
		s.BG = over.BG
	}
	if over.Attrs != 0 {
		s.Attrs |= over.Attrs
	}
	if over.UnderlineColor.IsSet() {
		s.UnderlineColor = over.UnderlineColor
	}
	if over.GradientFrom.IsSet() {
		s.GradientFrom = over.GradientFrom
	}
	if over.GradientTo.IsSet() {
		s.GradientTo = over.GradientTo
	}
	if over.Shadow {
		s.Shadow = true
	}
	if over.ShadowColor.IsSet() {
		s.ShadowColor = over.ShadowColor
	}
	if over.TextAlign != TextAuto {
		s.TextAlign = over.TextAlign
	}
	if over.TextWrap != 0 {
		s.TextWrap = over.TextWrap
	}
	if over.Direction != 0 {
		s.Direction = over.Direction
	}
	if over.LinkURL != "" {
		s.LinkURL = over.LinkURL
	}
	if over.Ornament {
		s.Ornament = true
	}
	return s
}

// surfaceTweenFrom captures the origin interaction state during a smooth morphonic transition.
type surfaceTweenFrom struct {
	Set       bool
	Elevation int
	Pressed   bool
	Hovered   bool
	Focused   bool
	Active    bool
}

type unitKind uint8

const (
	unitAuto unitKind = iota
	unitCells
	unitPercent
	unitClamp
)

func clampAtom(d Dimension) (unitKind, float64) {
	switch d.unit {
	case unitCells:
		return unitCells, float64(max(0, int(d.value)))
	case unitPercent:
		return unitPercent, d.value
	case unitClamp:
		if !d.dependsOnParent() {
			if v, ok := d.Resolve(0); ok {
				return unitCells, float64(v)
			}
		}
		return d.prefU, d.value
	default:
		return unitAuto, 0
	}
}

func resolveDimAtom(u unitKind, val float64, parent int) (float64, bool) {
	switch u {
	case unitCells:
		return max(0, val), true
	case unitPercent:
		if v := val * float64(parent) / 100; parent > 0 && v > 0 {
			return min(v, math.MaxInt32), true
		}
		return 0, true
	default:
		return 0, false
	}
}

// wholeCells rounds v, which is not negative, down.
func wholeCells(v float64) int {
	if v >= math.MaxInt {
		return math.MaxInt
	}
	return int(v)
}

func (d Dimension) dependsOnParent() bool {
	switch d.unit {
	case unitPercent:
		return true
	case unitClamp:
		return d.prefU == unitPercent || d.loU == unitPercent || d.hiU == unitPercent
	default:
		return false
	}
}

func (d Dimension) isFixedCells() (int, bool) {
	if d.unit == unitCells {
		return max(0, int(d.value)), true
	}
	if d.unit == unitClamp && !d.dependsOnParent() && d.prefU == unitCells {
		return d.Resolve(0)
	}
	return 0, false
}

func (d Dimension) indefiniteAuto() Dimension {
	switch d.unit {
	case unitPercent:
		return Auto()
	case unitClamp:
		loU, loVal := d.loU, d.loVal
		prefU, prefVal := d.prefU, d.value
		hiU, hiVal := d.hiU, d.hiVal
		if loU == unitPercent {
			loU, loVal = unitAuto, 0
		}
		if prefU == unitPercent {
			prefU, prefVal = unitAuto, 0
		}
		if hiU == unitPercent {
			hiU, hiVal = unitAuto, 0
		}
		return Clamp(
			Dimension{unit: loU, value: loVal},
			Dimension{unit: prefU, value: prefVal},
			Dimension{unit: hiU, value: hiVal},
		)
	default:
		return d
	}
}

// clampBounds returns the least and the most cells of a [Clamp], 0 and infinity for a side without a bound.
func (d Dimension) clampBounds(parent int) (lo, hi float64) {
	lo, _ = resolveDimAtom(d.loU, d.loVal, parent)
	hi, ok := resolveDimAtom(d.hiU, d.hiVal, parent)
	if !ok {
		return lo, math.Inf(1)
	}
	return lo, max(lo, hi)
}

// autoBounds returns the bounds d sets for an automatic size: those of a [Clamp] with an [Auto] preferred
// size, else 0 and infinity.
func (d Dimension) autoBounds(parent int) (lo, hi float64) {
	if d.unit != unitClamp || d.prefU != unitAuto {
		return 0, math.Inf(1)
	}
	return d.clampBounds(parent)
}

type trackRepeat uint8

const (
	trackRepeatNone trackRepeat = iota
	trackRepeatAutoFit
	trackRepeatAutoFill
)

var mouseShapeNames = [...]string{
	MouseShapeAuto:       "auto",
	MouseShapeDefault:    "default",
	MouseShapePointer:    "pointer",
	MouseShapeText:       "text",
	MouseShapeCrosshair:  "crosshair",
	MouseShapeMove:       "move",
	MouseShapeGrab:       "grab",
	MouseShapeGrabbing:   "grabbing",
	MouseShapeResizeEW:   "ew-resize",
	MouseShapeResizeNS:   "ns-resize",
	MouseShapeNotAllowed: "not-allowed",
	MouseShapeWait:       "wait",
	MouseShapeProgress:   "progress",
	MouseShapeHelp:       "help",
}

// styleWords is the memory of a [Style].
type styleWords [unsafe.Sizeof(Style{}) / unsafe.Sizeof(uintptr(0))]uintptr

// styleValues masks what [sameStyle] compares of that memory: all but padding and the fields it compares by name.
var styleValues = func() (mask styleWords) {
	memory := (*[unsafe.Sizeof(mask)]byte)(unsafe.Pointer(&mask))
	var mark func(t reflect.Type, at uintptr, name string)
	mark = func(t reflect.Type, at uintptr, name string) {
		switch k := t.Kind(); {
		case k == reflect.Struct:
			for f := range t.Fields() {
				mark(f.Type, at+f.Offset, name+"."+f.Name)
			}
		case k == reflect.Array:
			for i := range t.Len() {
				mark(t.Elem(), at+uintptr(i)*t.Elem().Size(), name)
			}
		case k >= reflect.Bool && k <= reflect.Float64:
			for i := range t.Size() {
				memory[at+i] = 0xff
			}
		case name == ".GridTemplateColumns", name == ".GridTemplateRows", name == ".BorderTitle",
			name == ".BorderGradient", name == ".LinkURL":
		default:
			panic("matrix: sameStyle does not compare Style" + name + ", a " + t.String())
		}
	}
	mark(reflect.TypeFor[Style](), 0, "")
	return mask
}()

// sameStyle is [Style.Equal] without copies. It compares numbers by their bits, so 0 and -0 differ.
func sameStyle(a, b *Style) bool {
	v, w := (*styleWords)(unsafe.Pointer(a)), (*styleWords)(unsafe.Pointer(b))
	if a.TextWrap != b.TextWrap { // Early, because it lies near the end.
		return false
	}
	for at := 0; at+8 <= len(v); at += 8 {
		x, y := (*[8]uintptr)(v[at:at+8]), (*[8]uintptr)(w[at:at+8])
		if (x[0]^y[0])|(x[1]^y[1])|(x[2]^y[2])|(x[3]^y[3])|(x[4]^y[4])|(x[5]^y[5])|(x[6]^y[6])|(x[7]^y[7]) == 0 {
			continue
		}
		for i := range x {
			if (x[i]^y[i])&styleValues[at+i] != 0 {
				return false
			}
		}
	}
	for at := len(v) &^ 7; at < len(v); at++ {
		if (v[at]^w[at])&styleValues[at] != 0 {
			return false
		}
	}
	return a.FlexGrow == b.FlexGrow && a.FlexShrink == b.FlexShrink && // NaN equals nothing.
		a.BorderTitle == b.BorderTitle && a.LinkURL == b.LinkURL &&
		slices.Equal(a.GridTemplateColumns, b.GridTemplateColumns) &&
		slices.Equal(a.GridTemplateRows, b.GridTemplateRows) &&
		slices.Equal(a.BorderGradient, b.BorderGradient)
}

// sameStyleGeometry reports whether a and b have identical layout geometry.
// Geometry is independent of paint except for the space reserved by borders and halos.
func sameStyleGeometry(a, b *Style) bool {
	return a.Width == b.Width &&
		a.Height == b.Height &&
		a.MinWidth == b.MinWidth &&
		a.MaxWidth == b.MaxWidth &&
		a.MinHeight == b.MinHeight &&
		a.MaxHeight == b.MaxHeight &&
		a.Display == b.Display &&
		a.FlexDirection == b.FlexDirection &&
		a.FlexWrap == b.FlexWrap &&
		a.JustifyContent == b.JustifyContent &&
		a.AlignItems == b.AlignItems &&
		a.AlignSelf == b.AlignSelf &&
		a.FlexGrow == b.FlexGrow &&
		a.FlexShrink == b.FlexShrink &&
		a.FlexBasis == b.FlexBasis &&
		a.Gap == b.Gap &&
		a.RowGap == b.RowGap &&
		a.ColGap == b.ColGap &&
		slices.Equal(a.GridTemplateColumns, b.GridTemplateColumns) &&
		slices.Equal(a.GridTemplateRows, b.GridTemplateRows) &&
		a.GridAutoColumns == b.GridAutoColumns &&
		a.GridAutoRows == b.GridAutoRows &&
		a.GridAutoFlow == b.GridAutoFlow &&
		a.GridColumn == b.GridColumn &&
		a.GridRow == b.GridRow &&
		a.ColSpan == b.ColSpan &&
		a.RowSpan == b.RowSpan &&
		a.JustifyItems == b.JustifyItems &&
		a.JustifySelf == b.JustifySelf &&
		a.Padding == b.Padding &&
		a.Margin == b.Margin &&
		a.Position == b.Position &&
		a.TranslateX == b.TranslateX && a.TranslateY == b.TranslateY &&
		a.Top == b.Top &&
		a.Right == b.Right &&
		a.Bottom == b.Bottom &&
		a.Left == b.Left &&
		a.Overflow == b.Overflow &&
		a.TextWrap == b.TextWrap &&
		a.Morph == b.Morph &&
		(!a.Morph || (a.SurfaceBorderless == b.SurfaceBorderless &&
			hasRelief(a.SurfaceElevation, a.surfaceTween) == hasRelief(b.SurfaceElevation, b.surfaceTween)))
}

func (s Style) effectiveShrink() float64 {
	if s.FlexShrink == 0 {
		return 1
	}
	return max(0, s.FlexShrink)
}

func (s *Style) effectiveRowGap() int { return s.RowGap.or(s.Gap) }

func (s *Style) effectiveColGap() int { return s.ColGap.or(s.Gap) }

func (s *Style) borderInsets() Edges {
	if s.Morph {
		return s.morphInsets()
	}
	if s.Border.IsZero() {
		return Edges{}
	}
	var e Edges
	if s.BorderSides.HasTop() {
		e.Top = 1
	}
	if s.BorderSides.HasRight() {
		e.Right = 1
	}
	if s.BorderSides.HasBottom() {
		e.Bottom = 1
	}
	if s.BorderSides.HasLeft() {
		e.Left = 1
	}
	return e
}

func hasRelief(elev int, tween surfaceTweenFrom) bool {
	return elev != 0 || (tween.Set && tween.Elevation != 0)
}

func morphOuterHalo(s Style, body Rect) int {
	if s.SurfaceShadow && !s.SurfaceSkeleton && body.W >= 3 && body.H >= 3 {
		return 1
	}
	return 0
}

// splitOuter splits the style of a component whose box is wrapped in another: outer has what places it
// among its siblings and bounds it, inner everything else.
func (s Style) splitOuter() (outer, inner Style) {
	inner = s
	take(&outer.Width, &inner.Width)
	take(&outer.MinWidth, &inner.MinWidth)
	take(&outer.MaxWidth, &inner.MaxWidth)
	take(&outer.MinHeight, &inner.MinHeight)
	take(&outer.MaxHeight, &inner.MaxHeight)
	take(&outer.FlexGrow, &inner.FlexGrow)
	take(&outer.FlexShrink, &inner.FlexShrink)
	take(&outer.FlexBasis, &inner.FlexBasis)
	take(&outer.AlignSelf, &inner.AlignSelf)
	take(&outer.GridColumn, &inner.GridColumn)
	take(&outer.GridRow, &inner.GridRow)
	take(&outer.ColSpan, &inner.ColSpan)
	take(&outer.RowSpan, &inner.RowSpan)
	take(&outer.JustifySelf, &inner.JustifySelf)
	take(&outer.Margin, &inner.Margin)
	take(&outer.Position, &inner.Position)
	take(&outer.Top, &inner.Top)
	take(&outer.Right, &inner.Right)
	take(&outer.Bottom, &inner.Bottom)
	take(&outer.Left, &inner.Left)
	take(&outer.ZIndex, &inner.ZIndex)
	take(&outer.TranslateX, &inner.TranslateX)
	take(&outer.TranslateY, &inner.TranslateY)
	return outer, inner
}

// take moves the value at src to dst.
func take[T any](dst, src *T) {
	var zero T
	*dst, *src = *src, zero
}

func (s *Style) morphInsets() Edges {
	w, wOK := s.Width.isFixedCells()
	h, hOK := s.Height.isFixedCells()
	return s.morphEdges(w, wOK, h, hOK)
}

// borderInsetsAt is borderInsets for a node laid out at w×h cells. A surface
// takes its edges from that size, the one its perimeter is painted at, rather
// than from its declared dimensions.
func (s *Style) borderInsetsAt(w, h int) Edges {
	if !s.Morph {
		return s.borderInsets()
	}
	return s.morphEdges(w, true, h, true)
}

// morphEdges resolves a surface's insets from its width and height, each
// known or not. Drop shadows paint without altering layout geometry.
func (s *Style) morphEdges(w int, wOK bool, h int, hOK bool) Edges {
	var bt, bb, bl, br int
	if s.SurfaceBorderless && hasRelief(s.SurfaceElevation, s.surfaceTween) {
		if !hOK || h >= 3 {
			if s.Padding.Top == 0 {
				bt = 1
			}
			if s.Padding.Bottom == 0 {
				bb = 1
			}
			if s.Padding.Left == 0 {
				bl = 1
			}
			if s.Padding.Right == 0 {
				br = 1
			}
		}
	}
	if !s.SurfaceBorderless {
		if hOK && h <= 1 {
			// Both ends and something between them.
			if !wOK || w >= 3 {
				bl, br = 1, 1
			}
		} else {
			bt, bb, bl, br = 1, 1, 1, 1
		}
	}

	return Edges{
		Top:    bt,
		Right:  br,
		Bottom: bb,
		Left:   bl,
	}
}
