package style

import "github.com/lotekrelay/matrix/internal/overlay"

// Style is how an element is laid out and drawn. Every component takes these fields directly among its props.
type Style struct {
	Width     Dimension // Width with border and padding.
	Height    Dimension // Height with border and padding.
	MinWidth  Dimension // Width it does not go below.
	MaxWidth  Dimension // Width it does not go above.
	MinHeight Dimension // Height it does not go below.
	MaxHeight Dimension // Height it does not go above.

	// How children are laid out.

	Display             Display     // Layout algorithm.
	FlexDirection       Direction   // Main axis, and the orientation of components that have one.
	FlexWrap            Switch      // Starts another line when one is full.
	JustifyContent      Align       // Children along the main axis.
	AlignItems          Align       // Children across the main axis.
	JustifyItems        Align       // Children inside their grid columns.
	Gap                 Dimension   // Space between children.
	RowGap              Dimension   // Space between rows, in place of Gap.
	ColumnGap           Dimension   // Space between columns, in place of Gap.
	GridTemplateColumns []Dimension // Columns of a grid.
	GridTemplateRows    []Dimension // Rows of a grid.
	GridAutoColumns     Dimension   // Columns past the template.
	GridAutoRows        Dimension   // Rows past the template.
	GridAutoFlow        Direction   // Axis along which children without a place fill the grid; not set, it is Row.
	GridDense           Switch      // Lets later children fill gaps that earlier ones left.

	// The element among its siblings.

	FlexGrow    float64   // Share of the space left over that it takes; negative is none.
	FlexShrink  Switch    // Gives up space when there is too little; it does unless this is Off.
	FlexBasis   Dimension // Length along the main axis before it grows or shrinks.
	AlignSelf   Align     // Its own place across the main axis.
	JustifySelf Align     // Its own place inside its grid column.
	GridColumn  int       // Grid column it starts in, from 1.
	GridRow     int       // Grid row it starts in, from 1.
	ColumnSpan  int       // Grid columns it covers.
	RowSpan     int       // Grid rows it covers.

	// The box.

	Padding       Edges         // Space inside the border.
	Margin        Edges         // Space outside the border.
	Position      Position      // What the offsets below are measured from.
	Top           Dimension     // Distance from the top. As with every length, no distance is the constant Zero.
	Right         Dimension     // Distance from the right.
	Bottom        Dimension     // Distance from the bottom.
	Left          Dimension     // Distance from the left.
	ZIndex        int           // Place in front of or behind its siblings.
	Translate     Point         // Shift that the layout does not see.
	Overflow      Overflow      // What becomes of content that does not fit.
	PointerEvents PointerEvents // Whether the mouse can hit it.
	MouseShape    MouseShape    // Shape of the mouse pointer over it.
	Layer         Switch        // Caches what is painted inside until something in it changes.

	// Paint.

	Border Border // Frame around the element.
	Surface
	Ink
	Gradient      []Color       // Colors its text runs through from left to right, in place of FG.
	TextAlign     Align         // Lines of text inside the element.
	TextWrap      TextWrap      // What becomes of lines that do not fit.
	TextDirection TextDirection // Base direction of its text.
	Ornament      Switch        // Leaves its text out of what is selected and copied.
	Caret         Caret         // Look of the text caret in it.
	Pixel         Pixel         // Refinements that only Pixel Mode draws.

	Transition Motion // How it moves to new colors, a new size and a new place, instead of jumping.
	When       When   // Styles that apply under a condition.
}

// Merge returns styles laid over each other: a field that a later one sets wins. Edges, Border, Caret and Pixel merge
// field by field as well, attributes add up, and so do the conditions of When.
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
