package style

import "github.com/lotekrelay/matrix/internal/overlay"

// Style describes an element's layout and visual appearance. Components accept Style fields directly in their props.
type Style struct {
	Width     Dimension // Outer width including border and padding.
	Height    Dimension // Outer height including border and padding.
	MinWidth  Dimension // Minimum outer width.
	MaxWidth  Dimension // Maximum outer width.
	MinHeight Dimension // Minimum outer height.
	MaxHeight Dimension // Maximum outer height.

	// Container layout.

	Display             Display     // Child layout algorithm.
	FlexDirection       Direction   // Main flex axis, or orientation for directional components.
	FlexWrap            Switch      // Whether flex children wrap onto additional lines.
	JustifyContent      Align       // Child alignment along the main axis.
	AlignItems          Align       // Child alignment along the cross axis.
	JustifyItems        Align       // Child alignment within grid columns.
	Gap                 Dimension   // Spacing between children along both axes.
	RowGap              Dimension   // Spacing between rows, overriding Gap.
	ColumnGap           Dimension   // Spacing between columns, overriding Gap.
	GridTemplateColumns []Dimension // Explicit grid column track definitions.
	GridTemplateRows    []Dimension // Explicit grid row track definitions.
	GridAutoColumns     Dimension   // Implicit column track size beyond the template.
	GridAutoRows        Dimension   // Implicit row track size beyond the template.
	GridAutoFlow        Direction   // Auto-placement axis for grid children; defaults to Row.
	GridDense           Switch      // Whether auto-placement backfills earlier grid holes.

	// Item placement.

	FlexGrow    float64   // Flex growth factor for remaining space; negative disables growing.
	FlexShrink  Switch    // Whether the item shrinks when space is tight; enabled unless Off.
	FlexBasis   Dimension // Initial main-axis length before flex growing or shrinking.
	AlignSelf   Align     // Cross-axis alignment overriding the parent's AlignItems.
	JustifySelf Align     // Grid column alignment overriding the parent's JustifyItems.
	GridColumn  int       // 1-based starting grid column.
	GridRow     int       // 1-based starting grid row.
	ColumnSpan  int       // Number of grid columns spanned.
	RowSpan     int       // Number of grid rows spanned.

	// Box model and positioning.

	Padding       Edges         // Inner spacing inside the border.
	Margin        Edges         // Outer spacing outside the border.
	Position      Position      // Positioning scheme for Top, Right, Bottom, and Left.
	Top           Dimension     // Top offset; use [Zero] for an explicit 0-cell offset.
	Right         Dimension     // Right offset.
	Bottom        Dimension     // Bottom offset.
	Left          Dimension     // Left offset.
	ZIndex        int           // Stacking order relative to siblings.
	Translate     Point         // Visual translation offset ignored by layout.
	Overflow      Overflow      // Handling for content overflowing the box.
	PointerEvents PointerEvents // Whether the element receives mouse hit tests.
	MouseShape    MouseShape    // Mouse cursor shape when hovered.
	Layer         Switch        // Whether to cache painted output until descendant content changes.

	// Painting and typography.

	Border Border // Border around the element.
	Surface
	Ink
	Gradient      []Color       // Horizontal text color gradient, overriding FG.
	TextAlign     Align         // Horizontal alignment of text lines.
	TextWrap      TextWrap      // Wrapping or truncation behavior for overflowing text.
	TextDirection TextDirection // Base direction for bidirectional text.
	Ornament      Switch        // Excludes text from user selection and clipboard copy.
	Caret         Caret         // Text cursor appearance inside editable elements.
	Pixel         Pixel         // Pixel Mode visual refinements.

	Transition Motion // Transition motion for animating color, size, and position changes.
	When       When   // Conditional style overrides.
}

// Merge overlays styles in order so non-zero fields from later styles override earlier ones. [Edges], [Border],
// [Caret], and [Pixel] merge field by field, [Attr] flags accumulate (unless reset by [Regular]), and [When] maps
// merge per condition.
func Merge(styles ...Style) Style {
	return overlay.Fold(styles, func(merged, s *Style) {
		overlay.Set(&merged.Width, s.Width)
		overlay.Set(&merged.Height, s.Height)
		overlay.Set(&merged.MinWidth, s.MinWidth)
		overlay.Set(&merged.MaxWidth, s.MaxWidth)
		overlay.Set(&merged.MinHeight, s.MinHeight)
		overlay.Set(&merged.MaxHeight, s.MaxHeight)
		overlay.Set(&merged.Display, s.Display)
		overlay.Set(&merged.FlexDirection, s.FlexDirection)
		overlay.Set(&merged.FlexWrap, s.FlexWrap)
		overlay.Set(&merged.JustifyContent, s.JustifyContent)
		overlay.Set(&merged.AlignItems, s.AlignItems)
		overlay.Set(&merged.JustifyItems, s.JustifyItems)
		overlay.Set(&merged.Gap, s.Gap)
		overlay.Set(&merged.RowGap, s.RowGap)
		overlay.Set(&merged.ColumnGap, s.ColumnGap)
		overlay.Slice(&merged.GridTemplateColumns, s.GridTemplateColumns)
		overlay.Slice(&merged.GridTemplateRows, s.GridTemplateRows)
		overlay.Set(&merged.GridAutoColumns, s.GridAutoColumns)
		overlay.Set(&merged.GridAutoRows, s.GridAutoRows)
		overlay.Set(&merged.GridAutoFlow, s.GridAutoFlow)
		overlay.Set(&merged.GridDense, s.GridDense)
		overlay.Set(&merged.FlexGrow, s.FlexGrow)
		overlay.Set(&merged.FlexShrink, s.FlexShrink)
		overlay.Set(&merged.FlexBasis, s.FlexBasis)
		overlay.Set(&merged.AlignSelf, s.AlignSelf)
		overlay.Set(&merged.JustifySelf, s.JustifySelf)
		overlay.Set(&merged.GridColumn, s.GridColumn)
		overlay.Set(&merged.GridRow, s.GridRow)
		overlay.Set(&merged.ColumnSpan, s.ColumnSpan)
		overlay.Set(&merged.RowSpan, s.RowSpan)
		overlay.Set(&merged.Padding.Top, s.Padding.Top)
		overlay.Set(&merged.Padding.Right, s.Padding.Right)
		overlay.Set(&merged.Padding.Bottom, s.Padding.Bottom)
		overlay.Set(&merged.Padding.Left, s.Padding.Left)
		overlay.Set(&merged.Margin.Top, s.Margin.Top)
		overlay.Set(&merged.Margin.Right, s.Margin.Right)
		overlay.Set(&merged.Margin.Bottom, s.Margin.Bottom)
		overlay.Set(&merged.Margin.Left, s.Margin.Left)
		overlay.Set(&merged.Position, s.Position)
		overlay.Set(&merged.Top, s.Top)
		overlay.Set(&merged.Right, s.Right)
		overlay.Set(&merged.Bottom, s.Bottom)
		overlay.Set(&merged.Left, s.Left)
		overlay.Set(&merged.ZIndex, s.ZIndex)
		overlay.Set(&merged.Translate, s.Translate)
		overlay.Set(&merged.Overflow, s.Overflow)
		overlay.Set(&merged.PointerEvents, s.PointerEvents)
		overlay.Set(&merged.MouseShape, s.MouseShape)
		overlay.Set(&merged.Layer, s.Layer)
		overlay.Set(&merged.Border.Frame, s.Border.Frame)
		overlay.Set(&merged.Border.Sides, s.Border.Sides)
		overlay.Set(&merged.Border.Color, s.Border.Color)
		overlay.Each(&merged.Border.Colors, s.Border.Colors)
		overlay.Slice(&merged.Border.Gradient, s.Border.Gradient)
		overlay.Set(&merged.Border.GradientOffset, s.Border.GradientOffset)
		overlay.Set(&merged.Border.Title, s.Border.Title)
		overlay.Set(&merged.Border.TitleAlign, s.Border.TitleAlign)
		overlay.Set(&merged.Border.TitleInset, s.Border.TitleInset)
		overlay.Set(&merged.Material, s.Material)
		overlay.Set(&merged.Tone, s.Tone)
		overlay.Set(&merged.Elevation, s.Elevation)
		overlay.Set(&merged.Shadow, s.Shadow)
		overlay.Set(&merged.ShadowColor, s.ShadowColor)
		overlay.Set(&merged.FG, s.FG)
		overlay.Set(&merged.BG, s.BG)
		overlay.Flags(&merged.Attrs, s.Attrs, Regular)
		overlay.Set(&merged.Underline, s.Underline)
		overlay.Set(&merged.UnderlineColor, s.UnderlineColor)
		overlay.Set(&merged.Link, s.Link)
		overlay.Slice(&merged.Gradient, s.Gradient)
		overlay.Set(&merged.TextAlign, s.TextAlign)
		overlay.Set(&merged.TextWrap, s.TextWrap)
		overlay.Set(&merged.TextDirection, s.TextDirection)
		overlay.Set(&merged.Ornament, s.Ornament)
		overlay.Set(&merged.Caret.Shape, s.Caret.Shape)
		overlay.Set(&merged.Caret.Blink, s.Caret.Blink)
		overlay.Set(&merged.Caret.Color, s.Caret.Color)
		overlay.Set(&merged.Pixel.Radius, s.Pixel.Radius)
		overlay.Set(&merged.Pixel.Relief, s.Pixel.Relief)
		overlay.Set(&merged.Pixel.Rim, s.Pixel.Rim)
		overlay.Set(&merged.Pixel.Ripple, s.Pixel.Ripple)
		overlay.Set(&merged.Transition, s.Transition)
		overlay.Map(&merged.When, s.When, Merge)
	})
}
