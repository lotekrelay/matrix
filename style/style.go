package style

// Style holds layout, positioning, border, surface, color, and typography properties.
type Style struct {
	Width     Dimension // Preferred outer width.
	Height    Dimension // Preferred outer height.
	MinWidth  Dimension // Minimum outer width.
	MaxWidth  Dimension // Maximum outer width.
	MinHeight Dimension // Minimum outer height.
	MaxHeight Dimension // Maximum outer height.

	Display        Display        // Layout engine (flex or grid).
	FlexDirection  FlexDirection  // Flex main-axis direction.
	FlexWrap       FlexWrap       // Flex wrapping policy.
	JustifyContent JustifyContent // Main-axis item distribution.
	AlignItems     AlignItems     // Cross-axis container alignment.
	AlignSelf      AlignItems     // Cross-axis item alignment override.
	FlexGrow       float64        // Flex growth weight.
	FlexShrink     float64        // Flex shrink weight (0 defaults to 1; negative disables shrinking).
	FlexBasis      Dimension      // Initial main-axis size before grow or shrink.
	Gap            int            // Uniform cell gap between children.
	RowGap         OptInt         // Explicit vertical gap overriding Gap.
	ColGap         OptInt         // Explicit horizontal gap overriding Gap.

	GridTemplateColumns []GridTrack  // Explicit grid column tracks.
	GridTemplateRows    []GridTrack  // Explicit grid row tracks.
	GridAutoColumns     GridTrack    // Implicit grid column track sizing.
	GridAutoRows        GridTrack    // Implicit grid row track sizing.
	GridAutoFlow        GridAutoFlow // Grid auto-placement rule.
	GridColumn          int          // 1-based explicit column start line.
	GridRow             int          // 1-based explicit row start line.
	ColSpan             int          // Number of grid columns spanned.
	RowSpan             int          // Number of grid rows spanned.
	JustifyItems        AlignItems   // Horizontal grid cell alignment.
	JustifySelf         AlignItems   // Horizontal grid item alignment override.

	Padding       Edges         // Inner box spacing.
	Margin        Edges         // Outer box spacing.
	Position      Position      // Relative, absolute, or sticky positioning.
	Top           OptInt        // Top inset offset for positioned boxes.
	Right         OptInt        // Right inset offset for positioned boxes.
	Bottom        OptInt        // Bottom inset offset for positioned boxes.
	Left          OptInt        // Left inset offset for positioned boxes.
	ZIndex        int           // Sibling stacking order.
	TranslateX    int           // Visual horizontal shift in cells.
	TranslateY    int           // Visual vertical shift in cells.
	Overflow      Overflow      // Clipping and scrolling policy.
	PointerEvents PointerEvents // Hit-test participation.
	MouseShape    MouseShape    // Hovered mouse pointer shape.
	Layer         bool          // Cache the painted subtree into a retained layer.

	Border               Border      // Classic box-drawing border runes.
	BorderSides          BorderSides // Enabled sides of Border.
	BorderColors         [4]Color    // Per-side border colors in top, right, bottom, left order.
	BorderTitle          string      // Title drawn along the top border edge.
	BorderTitleAlign     TextAlign   // Horizontal alignment of BorderTitle.
	BorderGradient       []Color     // Clockwise gradient stops for Border.
	BorderGradientOffset int         // Starting phase offset for BorderGradient.

	Morph             bool      // Enable surface relief rendering instead of classic Border.
	SurfaceElevation  int       // Signed relief elevation in [MinElevation, MaxElevation].
	SurfacePressed    bool      // Draw a recessed pressed relief well.
	SurfaceConvex     bool      // Draw convex dome-lit relief bevels.
	SurfaceGlass      bool      // Draw translucent frosted-glass fill.
	SurfaceFilled     bool      // Draw solid accent fill.
	SurfaceOpaque     bool      // Draw opaque neutral panel fill.
	SurfaceTinted     bool      // Tint surface background with its role color.
	SurfaceBorderless bool      // Omit the 1px surface rim hairline.
	SurfaceShadow     bool      // Cast a directional drop shadow halo.
	SurfaceRadius     Radius    // Surface corner rounding preset.
	SurfaceRole       ColorRole // Semantic accent role for the surface.
	SurfaceHovered    bool      // Hover visual state for surface lighting.
	SurfaceFocused    bool      // Focus visual state for surface highlights.
	SurfaceActive     bool      // Active visual state for surface lighting.
	SurfaceSkeleton   bool      // Draw a loading skeleton placeholder.

	FG             Color         // Foreground text color.
	BG             Color         // Background fill color.
	Attrs          TextAttr      // SGR character attribute flags.
	UnderlineColor Color         // Custom SGR 58 underline color.
	GradientFrom   Color         // Left start color for horizontal text gradient.
	GradientTo     Color         // Right end color for horizontal text gradient.
	Shadow         bool          // Draw a classic 1-cell drop shadow outside right and bottom edges.
	ShadowColor    Color         // Color of the classic drop shadow.
	TextAlign      TextAlign     // Horizontal text alignment.
	TextWrap       TextWrap      // Text wrapping and truncation policy.
	Direction      TextDirection // Base paragraph direction for bidirectional text.
	LinkURL        string        // OSC 8 hyperlink destination for text nodes and spans.
	Ornament       bool          // Mark text as decorative chrome excluded from text selection.
}

// New returns an empty Style for fluent method chaining.
func New() Style {
	panic("not implemented")
}

// W sets Width.
func (s Style) W(d Dimension) Style {
	panic("not implemented")
}

// H sets Height.
func (s Style) H(d Dimension) Style {
	panic("not implemented")
}

// MinW sets MinWidth.
func (s Style) MinW(d Dimension) Style {
	panic("not implemented")
}

// MaxW sets MaxWidth.
func (s Style) MaxW(d Dimension) Style {
	panic("not implemented")
}

// MinH sets MinHeight.
func (s Style) MinH(d Dimension) Style {
	panic("not implemented")
}

// MaxH sets MaxHeight.
func (s Style) MaxH(d Dimension) Style {
	panic("not implemented")
}

// Flex sets FlexGrow, enables shrinking, and sets FlexBasis to zero cells.
func (s Style) Flex(grow float64) Style {
	panic("not implemented")
}

// Grow sets FlexGrow.
func (s Style) Grow(g float64) Style {
	panic("not implemented")
}

// Shrink sets FlexShrink, mapping values <= 0 to -1 to disable shrinking.
func (s Style) Shrink(sh float64) Style {
	panic("not implemented")
}

// Basis sets FlexBasis.
func (s Style) Basis(d Dimension) Style {
	panic("not implemented")
}

// Row sets DisplayFlex and FlexRow.
func (s Style) Row() Style {
	panic("not implemented")
}

// Col sets DisplayFlex and FlexColumn.
func (s Style) Col() Style {
	panic("not implemented")
}

// Grid sets DisplayGrid and GridTemplateColumns.
func (s Style) Grid(cols ...GridTrack) Style {
	panic("not implemented")
}

// GridRows sets DisplayGrid and GridTemplateRows.
func (s Style) GridRows(rows ...GridTrack) Style {
	panic("not implemented")
}

// AutoFlow sets GridAutoFlow.
func (s Style) AutoFlow(flow GridAutoFlow) Style {
	panic("not implemented")
}

// Place sets 1-based GridColumn and GridRow placement.
func (s Style) Place(col, row int) Style {
	panic("not implemented")
}

// Span sets ColSpan and RowSpan.
func (s Style) Span(colSpan, rowSpan int) Style {
	panic("not implemented")
}

// WrapItems sets FlexWrap to Wrap.
func (s Style) WrapItems() Style {
	panic("not implemented")
}

// GapAll sets a uniform Gap in cells.
func (s Style) GapAll(cells int) Style {
	panic("not implemented")
}

// GapXY sets explicit ColGap and RowGap in cells.
func (s Style) GapXY(colGap, rowGap int) Style {
	panic("not implemented")
}

// Justify sets JustifyContent.
func (s Style) Justify(j JustifyContent) Style {
	panic("not implemented")
}

// Align sets AlignItems.
func (s Style) Align(a AlignItems) Style {
	panic("not implemented")
}

// SelfAlign sets AlignSelf.
func (s Style) SelfAlign(a AlignItems) Style {
	panic("not implemented")
}

// Pad sets Padding.
func (s Style) Pad(e Edges) Style {
	panic("not implemented")
}

// WithMargin sets Margin.
func (s Style) WithMargin(e Edges) Style {
	panic("not implemented")
}

// Translate sets visual TranslateX and TranslateY offsets in cells.
func (s Style) Translate(x, y int) Style {
	panic("not implemented")
}

// Absolute sets Position to PositionAbsolute.
func (s Style) Absolute() Style {
	panic("not implemented")
}

// Sticky sets Position to PositionSticky.
func (s Style) Sticky() Style {
	panic("not implemented")
}

// TopOffset sets Top.
func (s Style) TopOffset(n int) Style {
	panic("not implemented")
}

// RightOffset sets Right.
func (s Style) RightOffset(n int) Style {
	panic("not implemented")
}

// BottomOffset sets Bottom.
func (s Style) BottomOffset(n int) Style {
	panic("not implemented")
}

// LeftOffset sets Left.
func (s Style) LeftOffset(n int) Style {
	panic("not implemented")
}

// Z sets ZIndex.
func (s Style) Z(z int) Style {
	panic("not implemented")
}

// Clip sets Overflow to OverflowHidden.
func (s Style) Clip() Style {
	panic("not implemented")
}

// Scroll sets Overflow to OverflowScroll.
func (s Style) Scroll() Style {
	panic("not implemented")
}

// WithLayer enables retained subtree layer caching.
func (s Style) WithLayer() Style {
	panic("not implemented")
}

// CursorShape sets MouseShape for the hovered pointer.
func (s Style) CursorShape(shape MouseShape) Style {
	panic("not implemented")
}

// IgnorePointer sets PointerEvents to PointerNone.
func (s Style) IgnorePointer() Style {
	panic("not implemented")
}

// FGColor sets FG.
func (s Style) FGColor(c Color) Style {
	panic("not implemented")
}

// BGColor sets BG.
func (s Style) BGColor(c Color) Style {
	panic("not implemented")
}

// Bold adds AttrBold to Attrs.
func (s Style) Bold() Style {
	panic("not implemented")
}

// Dim adds AttrDim to Attrs.
func (s Style) Dim() Style {
	panic("not implemented")
}

// Italic adds AttrItalic to Attrs.
func (s Style) Italic() Style {
	panic("not implemented")
}

// Underline adds AttrUnderline to Attrs.
func (s Style) Underline() Style {
	panic("not implemented")
}

// CurlyUnderline adds AttrCurlyUnderline to Attrs.
func (s Style) CurlyUnderline() Style {
	panic("not implemented")
}

// DottedUnderline adds AttrDottedUnderline to Attrs.
func (s Style) DottedUnderline() Style {
	panic("not implemented")
}

// DashedUnderline adds AttrDashedUnderline to Attrs.
func (s Style) DashedUnderline() Style {
	panic("not implemented")
}

// Strikethrough adds AttrStrikethrough to Attrs.
func (s Style) Strikethrough() Style {
	panic("not implemented")
}

// Reverse adds AttrReverse to Attrs.
func (s Style) Reverse() Style {
	panic("not implemented")
}

// WithUnderlineColor sets UnderlineColor.
func (s Style) WithUnderlineColor(c Color) Style {
	panic("not implemented")
}

// Gradient sets GradientFrom and GradientTo for horizontal text gradients.
func (s Style) Gradient(from, to Color) Style {
	panic("not implemented")
}

// AlignText sets TextAlign.
func (s Style) AlignText(a TextAlign) Style {
	panic("not implemented")
}

// Dir sets Direction.
func (s Style) Dir(d TextDirection) Style {
	panic("not implemented")
}

// WrapMode sets TextWrap.
func (s Style) WrapMode(w TextWrap) Style {
	panic("not implemented")
}

// Link sets LinkURL for OSC 8 hyperlinks.
func (s Style) Link(url string) Style {
	panic("not implemented")
}

// Decorative sets Ornament so text is excluded from copy selection.
func (s Style) Decorative() Style {
	panic("not implemented")
}

// WithBorder disables Morph and sets Border and optional BorderSides.
func (s Style) WithBorder(b Border, sides ...BorderSides) Style {
	panic("not implemented")
}

// WithBorderColor sets BorderColors using 1, 2, 3, or 4 side colors.
func (s Style) WithBorderColor(c ...Color) Style {
	panic("not implemented")
}

// WithBorderGradient sets BorderGradient stops and phase offset.
func (s Style) WithBorderGradient(offset int, stops ...Color) Style {
	panic("not implemented")
}

// WithBorderTitle sets BorderTitle and optional BorderTitleAlign.
func (s Style) WithBorderTitle(title string, align ...TextAlign) Style {
	panic("not implemented")
}

// Surface enables morphonic surface rendering and clears Border.
func (s Style) Surface() Style {
	panic("not implemented")
}

// Elevation enables surface mode and sets SurfaceElevation.
func (s Style) Elevation(level int) Style {
	panic("not implemented")
}

// Pressed enables recessed surface relief at the optional depth.
func (s Style) Pressed(depth ...int) Style {
	panic("not implemented")
}

// Convex enables dome-lit convex surface shading.
func (s Style) Convex() Style {
	panic("not implemented")
}

// Glass enables frosted-glass surface material.
func (s Style) Glass() Style {
	panic("not implemented")
}

// Filled enables solid accent surface fill.
func (s Style) Filled() Style {
	panic("not implemented")
}

// Opaque enables opaque neutral panel fill.
func (s Style) Opaque() Style {
	panic("not implemented")
}

// Tinted enables semantic role background tinting on surfaces.
func (s Style) Tinted() Style {
	panic("not implemented")
}

// Borderless suppresses the 1px surface rim hairline.
func (s Style) Borderless() Style {
	panic("not implemented")
}

// ShadowHalo enables directional drop shadow halos around surfaces.
func (s Style) ShadowHalo() Style {
	panic("not implemented")
}

// Rounded enables surface mode and sets SurfaceRadius.
func (s Style) Rounded(r ...Radius) Style {
	panic("not implemented")
}

// Role sets SurfaceRole without toggling Morph.
func (s Style) Role(role ColorRole) Style {
	panic("not implemented")
}

// InteractionState sets SurfaceHovered, SurfaceFocused, and SurfaceActive.
func (s Style) InteractionState(hovered, focused, active bool) Style {
	panic("not implemented")
}

// Skeleton enables surface loading skeleton rendering at pulsePhase.
func (s Style) Skeleton(pulsePhase float64) Style {
	panic("not implemented")
}

// Equal reports whether s and o have identical style values.
func (s Style) Equal(o Style) bool {
	panic("not implemented")
}

// Merge overlays non-zero fields of over onto s.
func (s Style) Merge(over Style) Style {
	panic("not implemented")
}
