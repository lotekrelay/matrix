package matrix

import "slices"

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
	return r.Inset(Pad(n))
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
	BorderHidden         = Border{' ', ' ', ' ', ' ', ' ', ' ', ' ', ' '}
	BorderASCII          = Border{'+', '-', '+', '|', '|', '+', '-', '+'}
	BorderMarkdown       = Border{'|', '-', '|', '|', '|', '|', '-', '|'}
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

// Pct returns a percentage [Dimension] relative to the parent extent.
func Pct(p float64) Dimension { return Dimension{value: p, unit: unitPercent} }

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
	if prefU == unitCells && loU != unitPercent && hiU != unitPercent {
		v := max(0, int(prefVal))
		if hiU == unitCells && v > max(0, int(hiVal)) {
			v = max(0, int(hiVal))
		}
		if loU == unitCells && v < max(0, int(loVal)) {
			v = max(0, int(loVal))
		}
		return Cells(v)
	}
	return Dimension{
		value: prefVal,
		loVal: loVal,
		hiVal: hiVal,
		unit:  unitClamp,
		prefU: prefU,
		loU:   loU,
		hiU:   hiU,
	}
}

// IsAuto reports whether d uses unconstrained automatic intrinsic sizing.
func (d Dimension) IsAuto() bool { return d.unit == unitAuto }

// Resolve computes the concrete cell count given a parent extent, returning false for [Auto]
// or a clamped dimension with an [Auto] preferred value.
func (d Dimension) Resolve(parent int) (int, bool) {
	switch d.unit {
	case unitCells, unitPercent:
		return resolveDimAtom(d.unit, d.value, parent)
	case unitClamp:
		v, ok := resolveDimAtom(d.prefU, d.value, parent)
		if !ok {
			return 0, false
		}
		if hi, ok := resolveDimAtom(d.hiU, d.hiVal, parent); ok && v > hi {
			v = hi
		}
		if lo, ok := resolveDimAtom(d.loU, d.loVal, parent); ok && v < lo {
			v = lo
		}
		return max(0, v), true
	default:
		return 0, false
	}
}

// Edges represents top, right, bottom, and left spacing in terminal cells.
type Edges struct {
	Top, Right, Bottom, Left int // Edge insets in terminal cells.
}

// Pad creates uniform spacing across all four sides.
func Pad(all int) Edges { return Edges{Top: all, Right: all, Bottom: all, Left: all} }

// PadXY creates symmetric horizontal (x) and vertical (y) spacing.
func PadXY(x, y int) Edges { return Edges{Top: y, Right: x, Bottom: y, Left: x} }

// PadTRBL creates explicit top, right, bottom, and left spacing.
func PadTRBL(t, r, b, l int) Edges { return Edges{Top: t, Right: r, Bottom: b, Left: l} }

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

// GridTrack defines the sizing rule for a single CSS Grid column or row track.
type GridTrack struct {
	kind    trackKind
	repeat  trackRepeat
	value   float64
	minKind trackKind
	minVal  float64
	maxKind trackKind
	maxVal  float64
}

// TrackAuto creates an auto-sized CSS Grid track fitted to its content.
func TrackAuto() GridTrack { return GridTrack{kind: trackKindAuto} }

// TrackCells creates a fixed n-cell CSS Grid track.
func TrackCells(n int) GridTrack { return GridTrack{kind: trackKindCells, value: float64(max(0, n))} }

// TrackPct creates a percentage-sized CSS Grid track in [0, 100].
func TrackPct(p float64) GridTrack { return GridTrack{kind: trackKindPct, value: max(0, p)} }

// Fr creates a flexible fractional CSS Grid track (for example, Fr(1) or Fr(2)).
func Fr(weight float64) GridTrack { return GridTrack{kind: trackKindFr, value: max(0, weight)} }

// MinMax creates a CSS Grid minmax(minTrack, maxTrack) track definition.
func MinMax(minTrack, maxTrack GridTrack) GridTrack {
	return GridTrack{
		kind:    trackKindMinMax,
		minKind: minTrack.kind,
		minVal:  minTrack.value,
		maxKind: maxTrack.kind,
		maxVal:  maxTrack.value,
	}
}

// AutoFit repeats track as many times as fit in the container, collapsing empty tracks
// and their adjacent gaps so occupied tracks expand to fill the available space, mirroring
// CSS Grid repeat(auto-fit, track). When even one track exceeds the container, the single
// column clamps to the available space instead of overflowing.
func AutoFit(track GridTrack) GridTrack {
	track.repeat = trackRepeatAutoFit
	return track
}

// AutoFill repeats track as many times as fit in the container while preserving empty
// track slots, mirroring CSS Grid repeat(auto-fill, track). When even one track exceeds
// the container, the single column clamps to the available space instead of overflowing.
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

// Tracks constructs a [GridTrack] slice from variadic track arguments.
func Tracks(tracks ...GridTrack) []GridTrack { return tracks }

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
	// TextAuto is the zero value: the element's own alignment, which is left for text, border
	// titles and table cells, and centered for [DisplayText].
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

// OptInt holds an optional integer offset without heap allocations.
type OptInt struct {
	Val int  // Stored integer value when Set is true.
	Set bool // Reports whether Val was explicitly configured.
}

// Int constructs a set [OptInt] holding v.
func Int(v int) OptInt { return OptInt{Val: v, Set: true} }

// Style specifies layout, spacing, border, Neo morphonic relief, color, and typography properties
// for a virtual DOM node. It supports both declarative struct literals and fluent immutable chaining
// via [NewStyle].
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

	FlexDirection  FlexDirection  // Main axis direction for flex children.
	FlexWrap       FlexWrap       // Controls single-line or multi-line flex wrapping.
	JustifyContent JustifyContent // Main-axis distribution of flex children.
	AlignItems     AlignItems     // Cross-axis alignment of children.
	AlignSelf      AlignItems     // Per-item override of the parent's AlignItems.
	FlexGrow       float64        // Flex growth factor for remaining main-axis space.
	FlexShrink     float64        // Flex shrink factor when overflowing; defaults to 1 unless NoShrink is set.
	NoShrink       bool           // Disables flex shrinking when true.
	FlexBasis      Dimension      // Initial main-axis size before growing or shrinking.
	Gap            int            // Uniform spacing between children in terminal cells.
	RowGap         int            // Vertical gap between rows, overriding Gap when > 0.
	ColGap         int            // Horizontal gap between columns, overriding Gap when > 0.

	// 2D CSS Grid container & item properties

	GridTemplateColumns []GridTrack  // Explicit column track definitions.
	GridTemplateRows    []GridTrack  // Explicit row track definitions.
	GridAutoColumns     GridTrack    // Sizing rule for implicitly created columns.
	GridAutoRows        GridTrack    // Sizing rule for implicitly created rows.
	GridAutoFlow        GridAutoFlow // Placement direction and dense packing for auto-placed items.
	GridColumn          int          // 1-based explicit grid column start line (0 for auto).
	GridRow             int          // 1-based explicit grid row start line (0 for auto).
	ColSpan             int          // Number of grid columns spanned (0 or 1 for a single column).
	RowSpan             int          // Number of grid rows spanned (0 or 1 for a single row).
	JustifyItems        AlignItems   // Inline-axis alignment of grid children within their cells.
	JustifySelf         AlignItems   // Per-item override of the parent's JustifyItems.

	// Box model & positioning

	Padding                Edges         // Inner spacing between border and content.
	Margin                 Edges         // Outer spacing around the box.
	Position               Position      // Flow, absolute overlay, or sticky positioning mode.
	Top                    OptInt        // Optional top offset in terminal cells.
	Right                  OptInt        // Optional right offset in terminal cells.
	Bottom                 OptInt        // Optional bottom offset in terminal cells.
	Left                   OptInt        // Optional left offset in terminal cells.
	ZIndex                 int           // Stacking order among overlapping boxes.
	TranslateX, TranslateY int           // Visual and hit-test translation offsets in cells without affecting flow.
	Overflow               Overflow      // Clipping and scrollport behavior for overflowing content.
	PointerEvents          PointerEvents // Controls whether the box captures mouse hit-tests.
	MouseShape             MouseShape    // OSC 22 cursor shape shown while hovered.
	Layer                  bool          // Caches the subtree in a dedicated compositor layer when true.

	// Classic box-drawing border

	Border               Border      // Box-drawing runes for a classic container border.
	BorderSides          BorderSides // Bitmask selecting which classic border sides are drawn.
	BorderColors         [4]Color    // Per-side border colors in top, right, bottom, left order.
	BorderTitle          string      // Optional title embedded in the top classic border.
	BorderTitleAlign     TextAlign   // Horizontal alignment of BorderTitle.
	BorderGradient       []Color     // Perceptual OKLCH gradient stops painted along the classic border.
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
	surfaceTween        surfaceTweenFrom
	surfaceTweenT       float64

	// Colors, gradients, shadows & typography

	FG             Color         // Foreground text color.
	BG             Color         // Background fill color.
	Attrs          TextAttr      // Character attributes and underline flags.
	UnderlineColor Color         // Custom SGR 58 underline color.
	GradientFrom   Color         // Starting color for horizontal text gradients.
	GradientTo     Color         // Ending color for horizontal text gradients.
	Shadow         bool          // Enables a classic box drop shadow when true.
	ShadowColor    Color         // Custom color for the classic box drop shadow.
	TextAlign      TextAlign     // Horizontal alignment for text content.
	TextWrap       TextWrap      // Wrapping or truncation mode for overflowing text.
	Direction      TextDirection // Base paragraph direction for bidirectional text (UAX #9).
	LinkURL        string        // Optional OSC 8 hyperlink target URL.
}

// NewStyle returns a blank immutable [Style] ready for fluent method chaining:
//
//	st := matrix.NewStyle().PadXY(2, 1).GapAll(1).Raised(2).Rounded(matrix.RadiusLG)
func NewStyle() Style { return Style{} }

// W sets fixed width in terminal cells.
func (s Style) W(cells int) Style { s.Width = Cells(cells); return s }

// H sets fixed height in terminal cells.
func (s Style) H(cells int) Style { s.Height = Cells(cells); return s }

// WPct sets percentage width in [0, 100].
func (s Style) WPct(pct float64) Style { s.Width = Pct(pct); return s }

// HPct sets percentage height in [0, 100].
func (s Style) HPct(pct float64) Style { s.Height = Pct(pct); return s }

// WClamp sets a clamped width via [Clamp] (CSS clamp(min, preferred, max)).
func (s Style) WClamp(minDim, preferred, maxDim Dimension) Style {
	s.Width = Clamp(minDim, preferred, maxDim)
	return s
}

// HClamp sets a clamped height via [Clamp] (CSS clamp(min, preferred, max)).
func (s Style) HClamp(minDim, preferred, maxDim Dimension) Style {
	s.Height = Clamp(minDim, preferred, maxDim)
	return s
}

// WAuto resets width to intrinsic [Auto] sizing.
func (s Style) WAuto() Style { s.Width = Auto(); return s }

// HAuto resets height to intrinsic [Auto] sizing.
func (s Style) HAuto() Style { s.Height = Auto(); return s }

// MinW sets minimum width in cells. Pass 0 to override automatic flex min-content width.
func (s Style) MinW(cells int) Style { s.MinWidth = Cells(cells); return s }

// MaxW sets maximum width in cells.
func (s Style) MaxW(cells int) Style { s.MaxWidth = Cells(cells); return s }

// MinH sets minimum height in cells.
func (s Style) MinH(cells int) Style { s.MinHeight = Cells(cells); return s }

// MaxH sets maximum height in cells.
func (s Style) MaxH(cells int) Style { s.MaxHeight = Cells(cells); return s }

// MinWPct sets minimum width as a percentage of the parent extent.
func (s Style) MinWPct(pct float64) Style { s.MinWidth = Pct(pct); return s }

// MaxWPct sets maximum width as a percentage of the parent extent.
func (s Style) MaxWPct(pct float64) Style { s.MaxWidth = Pct(pct); return s }

// MinHPct sets minimum height as a percentage of the parent extent.
func (s Style) MinHPct(pct float64) Style { s.MinHeight = Pct(pct); return s }

// MaxHPct sets maximum height as a percentage of the parent extent.
func (s Style) MaxHPct(pct float64) Style { s.MaxHeight = Pct(pct); return s }

// Flex configures proportional flex sizing matching CSS flex: <grow> 1 0
// ([Style.FlexGrow] set to grow, shrinking enabled, and [Style.FlexBasis] set to [Cells](0)).
func (s Style) Flex(grow float64) Style {
	s.FlexGrow = max(0, grow)
	s.NoShrink = false
	s.FlexBasis = Cells(0)
	return s
}

// Grow sets [Style.FlexGrow].
func (s Style) Grow(g float64) Style { s.FlexGrow = g; return s }

// Shrink sets [Style.FlexShrink], or disables shrinking when sh <= 0.
func (s Style) Shrink(sh float64) Style {
	if sh <= 0 {
		s.NoShrink = true
		s.FlexShrink = 0
	} else {
		s.NoShrink = false
		s.FlexShrink = sh
	}
	return s
}

// Fixed disables flex shrinking by setting [Style.NoShrink] to true.
func (s Style) Fixed() Style { s.NoShrink = true; return s }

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

// GapAll sets uniform row and column gap in cells.
func (s Style) GapAll(cells int) Style { s.Gap = cells; return s }

// GapXY sets explicit column (x) and row (y) gaps in cells.
func (s Style) GapXY(colGap, rowGap int) Style { s.ColGap, s.RowGap = colGap, rowGap; return s }

// Justify sets [Style.JustifyContent].
func (s Style) Justify(j JustifyContent) Style { s.JustifyContent = j; return s }

// Align sets [Style.AlignItems].
func (s Style) Align(a AlignItems) Style { s.AlignItems = a; return s }

// SelfAlign sets [Style.AlignSelf].
func (s Style) SelfAlign(a AlignItems) Style { s.AlignSelf = a; return s }

// PadAll sets uniform padding on all four sides.
func (s Style) PadAll(all int) Style { s.Padding = Pad(all); return s }

// PadXY sets horizontal (x) and vertical (y) padding.
func (s Style) PadXY(x, y int) Style { s.Padding = PadXY(x, y); return s }

// PadTRBL sets explicit top, right, bottom, and left padding.
func (s Style) PadTRBL(t, r, b, l int) Style { s.Padding = PadTRBL(t, r, b, l); return s }

// MarginAll sets uniform margin on all four sides.
func (s Style) MarginAll(all int) Style { s.Margin = Pad(all); return s }

// MarginXY sets horizontal (x) and vertical (y) margins.
func (s Style) MarginXY(x, y int) Style { s.Margin = PadXY(x, y); return s }

// MarginTRBL sets explicit top, right, bottom, and left margins.
func (s Style) MarginTRBL(t, r, b, l int) Style { s.Margin = PadTRBL(t, r, b, l); return s }

// Translate shifts the laid-out box and its hit target in terminal cells without changing flow.
func (s Style) Translate(x, y int) Style { s.TranslateX, s.TranslateY = x, y; return s }

// Absolute enables [PositionAbsolute] overlay positioning.
func (s Style) Absolute() Style { s.Position = PositionAbsolute; return s }

// Sticky enables [PositionSticky] scroll-pinned positioning.
func (s Style) Sticky() Style { s.Position = PositionSticky; return s }

// TopOffset sets the top offset in cells.
func (s Style) TopOffset(n int) Style { s.Top = Int(n); return s }

// RightOffset sets the right offset in cells.
func (s Style) RightOffset(n int) Style { s.Right = Int(n); return s }

// BottomOffset sets the bottom offset in cells.
func (s Style) BottomOffset(n int) Style { s.Bottom = Int(n); return s }

// LeftOffset sets the left offset in cells.
func (s Style) LeftOffset(n int) Style { s.Left = Int(n); return s }

// Z sets [Style.ZIndex].
func (s Style) Z(z int) Style { s.ZIndex = z; return s }

// Clip sets [OverflowHidden].
func (s Style) Clip() Style { s.Overflow = OverflowHidden; return s }

// Scroll sets [OverflowScroll].
func (s Style) Scroll() Style { s.Overflow = OverflowScroll; return s }

// WithLayer caches the subtree's painted cells in a dedicated compositor layer.
func (s Style) WithLayer() Style { s.Layer = true; return s }

// CursorShape sets the OSC 22 CSS mouse pointer shape while hovered.
func (s Style) CursorShape(shape MouseShape) Style { s.MouseShape = shape; return s }

// IgnorePointer makes the box itself transparent to mouse hit-testing ([PointerNone]).
func (s Style) IgnorePointer() Style { s.PointerEvents = PointerNone; return s }

// FGColor sets foreground color.
func (s Style) FGColor(c Color) Style { s.FG = c; return s }

// BGColor sets background color.
func (s Style) BGColor(c Color) Style { s.BG = c; return s }

// Bold enables bold text ([AttrBold]).
func (s Style) Bold() Style { s.Attrs |= AttrBold; return s }

// Dim enables faint/dim text ([AttrDim]).
func (s Style) Dim() Style { s.Attrs |= AttrDim; return s }

// Italic enables italic text ([AttrItalic]).
func (s Style) Italic() Style { s.Attrs |= AttrItalic; return s }

// Underline enables single underline ([AttrUnderline]).
func (s Style) Underline() Style { s.Attrs |= AttrUnderline; return s }

// CurlyUnderline enables wavy underline ([AttrCurlyUnderline], SGR 4:3).
func (s Style) CurlyUnderline() Style { s.Attrs |= AttrCurlyUnderline; return s }

// DottedUnderline enables dotted underline ([AttrDottedUnderline], SGR 4:4).
func (s Style) DottedUnderline() Style { s.Attrs |= AttrDottedUnderline; return s }

// DashedUnderline enables dashed underline ([AttrDashedUnderline], SGR 4:5).
func (s Style) DashedUnderline() Style { s.Attrs |= AttrDashedUnderline; return s }

// Strikethrough enables strikethrough ([AttrStrikethrough]).
func (s Style) Strikethrough() Style { s.Attrs |= AttrStrikethrough; return s }

// Reverse enables inverse video ([AttrReverse]).
func (s Style) Reverse() Style { s.Attrs |= AttrReverse; return s }

// WithUnderlineColor sets SGR 58 custom underline color.
func (s Style) WithUnderlineColor(c Color) Style { s.UnderlineColor = c; return s }

// Gradient sets a horizontal perceptual foreground color gradient across text spans.
func (s Style) Gradient(from, to Color) Style { s.GradientFrom, s.GradientTo = from, to; return s }

// AlignText sets horizontal text alignment ([TextLeft], [TextCenter], [TextRight]).
func (s Style) AlignText(a TextAlign) Style { s.TextAlign = a; return s }

// Dir sets the base paragraph direction ([DirLTR], [DirRTL], [DirAuto]).
func (s Style) Dir(d TextDirection) Style { s.Direction = d; return s }

// WrapMode sets text wrapping behavior ([WrapWord], [WrapNone], [WrapChar], [WrapTruncate]).
func (s Style) WrapMode(w TextWrap) Style { s.TextWrap = w; return s }

// NoWrapText disables automatic line wrapping ([WrapNone]).
func (s Style) NoWrapText() Style { s.TextWrap = WrapNone; return s }

// Truncate truncates single-line overflowing text with an ellipsis ([WrapTruncate]).
func (s Style) Truncate() Style { s.TextWrap = WrapTruncate; return s }

// Link attaches an OSC 8 clickable hyperlink URL.
func (s Style) Link(url string) Style { s.LinkURL = url; return s }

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

// WithBorderGradient sets perceptual OKLCH perimeter gradient stops and starting cell offset
// for classic borders.
func (s Style) WithBorderGradient(offset int, stops ...Color) Style {
	s.BorderGradient = stops
	s.BorderGradientOffset = offset
	return s
}

// WithBorderTitle sets a title along the top border edge.
func (s Style) WithBorderTitle(title string, align ...TextAlign) Style {
	s.BorderTitle = title
	if len(align) > 0 {
		s.BorderTitleAlign = align[0]
	}
	return s
}

// Surface enables native Neo morphonic rendering on this box (elevation 0 flat rim by default).
func (s Style) Surface() Style {
	s.Morph = true
	s.Border = BorderNone
	return s
}

// Elevation enables Neo morphonic relief at signed elevation level in [-5, +5].
func (s Style) Elevation(level int) Style {
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceElevation = coerceElevation(level, MinElevation, MaxElevation)
	return s
}

// Raised enables raised Neo morphonic relief at level in [1, 5].
func (s Style) Raised(level int) Style {
	return s.Elevation(max(1, absInt(level)))
}

// Inset enables carved inset Neo morphonic relief at depth in [1, 5].
func (s Style) Inset(depth int) Style {
	s.SurfacePressed = false
	return s.Elevation(-max(1, absInt(depth)))
}

// Pressed enables combined outer-raised + inner-carved pressed Neo relief at depth in [1, 5].
func (s Style) Pressed(depth ...int) Style {
	d := 2
	if len(depth) > 0 && depth[0] != 0 {
		d = absInt(depth[0])
	}
	s.Morph = true
	s.Border = BorderNone
	s.SurfacePressed = true
	s.SurfaceElevation = -coerceElevation(d, 1, MaxElevation)
	return s
}

// Convex enables dome-lit convex Neo relief (positive elevation with inverted inner bevels).
func (s Style) Convex() Style {
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceConvex = true
	if s.SurfaceElevation <= 0 {
		s.SurfaceElevation = 2
	}
	return s
}

// Glass enables translucent frosted-glass Neo material and lit-edge specular hairline.
func (s Style) Glass() Style {
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceGlass = true
	return s
}

// Filled enables high-contrast solid accent/foreground fill.
func (s Style) Filled() Style {
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceFilled = true
	return s
}

// Opaque enables opaque filled-border hairline lighting on elevated panels.
func (s Style) Opaque() Style {
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceOpaque = true
	return s
}

// Tinted mixes 2-5% of the active role/text accent into the surface material.
func (s Style) Tinted() Style {
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceTinted = true
	return s
}

// Borderless hides the 1px border hairline while keeping full directional shadow relief.
func (s Style) Borderless() Style {
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceBorderless = true
	return s
}

// ShadowHalo enables a directional drop shadow on a morphonic surface without altering its
// layout geometry (casting a 1-cell outer halo in native pixel terminals and a directional
// half-block drop shadow in text mode).
func (s Style) ShadowHalo() Style {
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceShadow = true
	return s
}

// Rounded sets the Neo corner rounding preset (defaulting to [RadiusLG] if called without args).
func (s Style) Rounded(r ...Radius) Style {
	s.Morph = true
	s.Border = BorderNone
	if len(r) > 0 {
		s.SurfaceRadius = r[0]
	} else {
		s.SurfaceRadius = RadiusLG
	}
	return s
}

// Pill configures full semicircular capsule/pill corner rounding ([RadiusPill]).
func (s Style) Pill() Style {
	return s.Rounded(RadiusPill)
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
	s.Morph = true
	s.Border = BorderNone
	s.SurfaceSkeleton = true
	s.surfacePulsePhase = normZero(pulsePhase)
	return s
}

// Equal reports whether s and o specify identical layout, visual, and morphonic properties.
func (s Style) Equal(o Style) bool {
	return sameStyleGeometry(&s, &o) &&
		s.ZIndex == o.ZIndex &&
		s.PointerEvents == o.PointerEvents &&
		s.MouseShape == o.MouseShape &&
		s.Layer == o.Layer &&
		s.Border == o.Border &&
		s.BorderSides == o.BorderSides &&
		s.BorderColors == o.BorderColors &&
		s.BorderTitle == o.BorderTitle &&
		s.BorderTitleAlign == o.BorderTitleAlign &&
		slices.Equal(s.BorderGradient, o.BorderGradient) &&
		s.BorderGradientOffset == o.BorderGradientOffset &&
		s.Morph == o.Morph &&
		s.SurfaceElevation == o.SurfaceElevation &&
		s.SurfacePressed == o.SurfacePressed &&
		s.SurfaceConvex == o.SurfaceConvex &&
		s.SurfaceGlass == o.SurfaceGlass &&
		s.SurfaceFilled == o.SurfaceFilled &&
		s.SurfaceOpaque == o.SurfaceOpaque &&
		s.SurfaceTinted == o.SurfaceTinted &&
		s.SurfaceBorderless == o.SurfaceBorderless &&
		s.SurfaceShadow == o.SurfaceShadow &&
		s.SurfaceRadius == o.SurfaceRadius &&
		s.SurfaceRole == o.SurfaceRole &&
		s.SurfaceHovered == o.SurfaceHovered &&
		s.SurfaceFocused == o.SurfaceFocused &&
		s.SurfaceActive == o.SurfaceActive &&
		s.SurfaceSkeleton == o.SurfaceSkeleton &&
		floatsIdentical(s.surfacePulsePhase, o.surfacePulsePhase) &&
		floatsIdentical(s.surfaceWave, o.surfaceWave) &&
		s.surfaceWaveElev == o.surfaceWaveElev &&
		s.surfaceWaveCoalesce == o.surfaceWaveCoalesce &&
		s.surfaceTween == o.surfaceTween &&
		floatsIdentical(s.surfaceTweenT, o.surfaceTweenT) &&
		s.FG == o.FG &&
		s.BG == o.BG &&
		s.Attrs == o.Attrs &&
		s.UnderlineColor == o.UnderlineColor &&
		s.GradientFrom == o.GradientFrom &&
		s.GradientTo == o.GradientTo &&
		s.Shadow == o.Shadow &&
		s.ShadowColor == o.ShadowColor &&
		s.TextAlign == o.TextAlign &&
		s.Direction == o.Direction &&
		s.LinkURL == o.LinkURL
}

// Merge returns s with every non-zero property of over laid on top.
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
		s.NoShrink = false
	}
	if over.NoShrink {
		s.NoShrink = true
		s.FlexShrink = 0
	}
	if !over.FlexBasis.IsAuto() {
		s.FlexBasis = over.FlexBasis
	}
	if over.Gap != 0 {
		s.Gap = over.Gap
	}
	if over.RowGap != 0 {
		s.RowGap = over.RowGap
	}
	if over.ColGap != 0 {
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
		s.SurfaceElevation = over.SurfaceElevation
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

func resolveDimAtom(u unitKind, val float64, parent int) (int, bool) {
	switch u {
	case unitCells:
		return max(0, int(val)), true
	case unitPercent:
		if parent <= 0 {
			return 0, true
		}
		return max(0, int((val*float64(parent))/100.0)), true
	default:
		return 0, false
	}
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

func (d Dimension) clampIntrinsic(v, parent int) int {
	if d.unit != unitClamp || d.prefU != unitAuto {
		return v
	}
	if hi, ok := resolveDimAtom(d.hiU, d.hiVal, parent); ok && v > hi {
		v = hi
	}
	if lo, ok := resolveDimAtom(d.loU, d.loVal, parent); ok && v < lo {
		v = lo
	}
	return max(0, v)
}

type trackKind uint8

const (
	trackKindAuto trackKind = iota
	trackKindCells
	trackKindPct
	trackKindFr
	trackKindMinMax
)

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
		a.NoShrink == b.NoShrink &&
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
	if s.NoShrink {
		return 0
	}
	if s.FlexShrink > 0 {
		return s.FlexShrink
	}
	return 1
}

func (s Style) effectiveRowGap() int {
	if s.RowGap > 0 {
		return s.RowGap
	}
	return s.Gap
}

func (s Style) effectiveColGap() int {
	if s.ColGap > 0 {
		return s.ColGap
	}
	return s.Gap
}

func (s Style) borderInsets() Edges {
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

func (s Style) morphInsets() Edges {
	w, wOK := s.Width.isFixedCells()
	h, hOK := s.Height.isFixedCells()
	return s.morphEdges(w, wOK, h, hOK)
}

// borderInsetsAt is borderInsets for a node laid out at w×h cells. A surface
// takes its edges from that size, the one its perimeter is painted at, rather
// than from its declared dimensions.
func (s Style) borderInsetsAt(w, h int) Edges {
	if !s.Morph {
		return s.borderInsets()
	}
	return s.morphEdges(w, true, h, true)
}

// morphEdges resolves a surface's insets from its width and height, each
// known or not. Drop shadows paint without altering layout geometry.
func (s Style) morphEdges(w int, wOK bool, h int, hOK bool) Edges {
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
			if !wOK || w >= 4 {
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
