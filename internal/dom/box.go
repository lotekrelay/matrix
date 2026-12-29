package dom

import (
	"math"
	"slices"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// axis is what a style says about the width or the height of its box, and about its place along that.
type axis struct {
	size, min, max style.Dimension
	before, after  int // Margins.
	start, end     style.Dimension
}

// margins returns the cells of both margins.
func (a *axis) margins() int { return a.before + a.after }

func (a *axis) isRelative() bool {
	return isRelative(a.size) || isRelative(a.min) || isRelative(a.max)
}

// indefinite returns a without what depends on a parent whose length is not known yet.
func (a axis) indefinite() axis {
	a.size, a.min, a.max = indefinite(a.size), indefinite(a.min), indefinite(a.max)
	return a
}

// bounds returns the range that the length is kept in. The minimum wins over the maximum, and both over the bounds of a
// [style.Clamp] around [style.Auto].
func (a *axis) bounds(parent int) (lo, hi float64) {
	lo, hi = openBounds(a.size, parent)
	least, _ := exact(a.min, parent)
	most, ok := exact(a.max, parent)
	if !ok {
		most = math.Inf(1)
	}
	return within(lo, least, most), within(hi, least, most)
}

func (a *axis) clamp(length, parent int) int {
	lo, hi := a.bounds(parent)
	return roundCells(within(float64(length), lo, hi))
}

// sides is a number of cells on each side of a box.
type sides struct{ top, right, bottom, left int }

func (s sides) across() int { return s.left + s.right }
func (s sides) down() int   { return s.top + s.bottom }

// box is what the layout reads of a style again and again, taken apart.
type box struct {
	x, y    axis
	basis   style.Dimension
	grow    float64
	shrinks bool

	display style.Display // Never [style.DisplayAuto].
	row     bool          // The main axis is the horizontal one,
	reverse bool          // and its start is on the right or at the bottom.
	wrap    bool
	clips   bool // What does not fit is cut off,
	scrolls bool // and can be scrolled to.

	absolute bool
	sticky   bool

	border  sides
	padding sides
}

// newBox returns the box of s inside a parent that offers room.
func newBox(s *style.Style, room style.Size) box {
	direction := s.FlexDirection
	b := box{
		x: axis{
			size: s.Width, min: s.MinWidth, max: s.MaxWidth, start: s.Left, end: s.Right,
			before: signed(s.Margin.Left, room.W), after: signed(s.Margin.Right, room.W),
		},
		y: axis{
			size: s.Height, min: s.MinHeight, max: s.MaxHeight, start: s.Top, end: s.Bottom,
			before: signed(s.Margin.Top, room.H), after: signed(s.Margin.Bottom, room.H),
		},
		basis:   s.FlexBasis,
		grow:    max(s.FlexGrow, 0),
		shrinks: s.FlexShrink != style.Off,

		display: s.Display,
		row:     direction == style.Row || direction == style.RowReverse,
		reverse: direction == style.RowReverse || direction == style.ColumnReverse,
		wrap:    s.FlexWrap == style.On,
		clips:   s.Overflow == style.OverflowHidden || s.Overflow == style.OverflowScroll,
		scrolls: s.Overflow == style.OverflowScroll,

		absolute: s.Position == style.PositionAbsolute,
		sticky:   s.Position == style.PositionSticky,

		border: borderOf(&s.Border),
		padding: sides{
			top: max(signed(s.Padding.Top, room.H), 0), right: max(signed(s.Padding.Right, room.W), 0),
			bottom: max(signed(s.Padding.Bottom, room.H), 0), left: max(signed(s.Padding.Left, room.W), 0),
		},
	}
	if b.display == style.DisplayAuto {
		b.display = style.DisplayFlex
	}
	return b
}

// borderOf returns the cells that b takes up on each side.
func borderOf(b *style.Border) (cells sides) {
	if b.Frame == "" || b.Frame == style.FrameNone {
		return cells
	}
	has := func(side style.Side) int {
		if b.Sides == 0 || b.Sides.Has(side) {
			return 1
		}
		return 0
	}
	return sides{top: has(style.Top), right: has(style.Right), bottom: has(style.Bottom), left: has(style.Left)}
}

// axis returns the horizontal or the vertical axis.
func (b *box) axis(horizontal bool) *axis {
	if horizontal {
		return &b.x
	}
	return &b.y
}

// insets returns the cells that border and padding take off the width and the height.
func (b *box) insets() (w, h int) {
	return b.border.across() + b.padding.across(), b.border.down() + b.padding.down()
}

func (b *box) shrink() float64 {
	if b.shrinks {
		return 1
	}
	return 0
}

// hasRelativeSpace reports whether the margins or the padding of s depend on the room that the parent offers.
func hasRelativeSpace(s *style.Style) bool {
	for _, e := range [...]*style.Edges{&s.Margin, &s.Padding} {
		if isRelative(e.Top) || isRelative(e.Right) || isRelative(e.Bottom) || isRelative(e.Left) {
			return true
		}
	}
	return false
}

// change is what a new style costs, as a set of flags.
type change uint8

const (
	changesSize  change = 1 << iota // The node, or what is around it, may take up another size.
	changesPlace                    // It only moves.
	changesPaint                    // It looks different.
	changesReach                    // It paints further out, or less far, or is no longer on its way to its place.
)

// compare returns what it costs to go from the style a to b. Between them, the functions that it calls look at every
// field of a style except When, whose outcome a and b are, Transition, and what is only looked up: PointerEvents,
// MouseShape, TextAlign and TextDirection.
func compare(a, b *style.Style) (c change) {
	if a == b {
		return 0
	}
	if !sameSize(a, b) {
		c |= changesSize
	}
	if !samePlace(a, b) {
		c |= changesPlace
	}
	if !samePaint(a, b) {
		c |= changesPaint
	}
	if (a.Shadow == style.On) != (b.Shadow == style.On) || a.Pixel.Ripple != b.Pixel.Ripple {
		c |= changesReach
	}
	return c
}

// sameSize reports whether a and b lead to the same sizes, of the node itself, of its siblings and of its children.
func sameSize(a, b *style.Style) bool {
	return a.Width == b.Width && a.Height == b.Height &&
		a.MinWidth == b.MinWidth && a.MaxWidth == b.MaxWidth &&
		a.MinHeight == b.MinHeight && a.MaxHeight == b.MaxHeight &&
		a.Display == b.Display && a.FlexDirection == b.FlexDirection && a.FlexWrap == b.FlexWrap &&
		a.JustifyContent == b.JustifyContent && a.AlignItems == b.AlignItems && a.JustifyItems == b.JustifyItems &&
		a.Gap == b.Gap && a.RowGap == b.RowGap && a.ColumnGap == b.ColumnGap &&
		slices.Equal(a.GridTemplateColumns, b.GridTemplateColumns) &&
		slices.Equal(a.GridTemplateRows, b.GridTemplateRows) &&
		a.GridAutoColumns == b.GridAutoColumns && a.GridAutoRows == b.GridAutoRows &&
		a.GridAutoFlow == b.GridAutoFlow && a.GridDense == b.GridDense &&
		a.FlexGrow == b.FlexGrow && a.FlexShrink == b.FlexShrink && a.FlexBasis == b.FlexBasis &&
		a.AlignSelf == b.AlignSelf && a.JustifySelf == b.JustifySelf &&
		a.GridColumn == b.GridColumn && a.GridRow == b.GridRow &&
		a.ColumnSpan == b.ColumnSpan && a.RowSpan == b.RowSpan &&
		a.Padding == b.Padding && a.Margin == b.Margin &&
		a.Position == b.Position && a.Overflow == b.Overflow && a.TextWrap == b.TextWrap &&
		borderOf(&a.Border) == borderOf(&b.Border)
}

// samePlace reports whether a and b, which lead to the same sizes, lead to the same place as well.
func samePlace(a, b *style.Style) bool {
	return a.Top == b.Top && a.Right == b.Right && a.Bottom == b.Bottom && a.Left == b.Left &&
		a.Translate == b.Translate
}

// samePaint reports whether a and b look the same in the same place.
func samePaint(a, b *style.Style) bool {
	return a.ZIndex == b.ZIndex && a.Layer == b.Layer &&
		(a.Position == style.PositionSticky) == (b.Position == style.PositionSticky) && // It stacks above the others.
		a.Border.Frame == b.Border.Frame && a.Border.Sides == b.Border.Sides &&
		a.Border.Color == b.Border.Color && a.Border.Colors == b.Border.Colors &&
		slices.Equal(a.Border.Gradient, b.Border.Gradient) && a.Border.GradientOffset == b.Border.GradientOffset &&
		a.Border.Title == b.Border.Title && a.Border.TitleAlign == b.Border.TitleAlign &&
		a.Border.TitleInset == b.Border.TitleInset &&
		a.Surface == b.Surface && a.Ink == b.Ink && slices.Equal(a.Gradient, b.Gradient) &&
		a.Ornament == b.Ornament && a.Caret == b.Caret && a.Pixel == b.Pixel
}

// sameStyle reports whether a and b say the same, conditions included.
func sameStyle(a, b *style.Style) bool {
	if a == b {
		return true
	}
	if compare(a, b) != 0 || a.PointerEvents != b.PointerEvents || a.MouseShape != b.MouseShape ||
		a.TextAlign != b.TextAlign || a.TextDirection != b.TextDirection || a.Transition != b.Transition ||
		len(a.When) != len(b.When) {
		return false
	}
	// Laid over another style, a list that is empty takes that one's away, and one that is not set does not.
	for _, lists := range [...][2][]style.Color{{a.Gradient, b.Gradient}, {a.Border.Gradient, b.Border.Gradient}} {
		if (lists[0] == nil) != (lists[1] == nil) {
			return false
		}
	}
	if (a.GridTemplateColumns == nil) != (b.GridTemplateColumns == nil) ||
		(a.GridTemplateRows == nil) != (b.GridTemplateRows == nil) {
		return false
	}
	for condition, under := range a.When {
		if other, ok := b.When[condition]; !ok || !sameStyle(&under, &other) {
			return false
		}
	}
	return true
}

// lengthIn returns a gap in cells inside a box of the given length.
func lengthIn(gap, fallback style.Dimension, length int) int {
	if gap == style.Auto {
		gap = fallback
	}
	if gap == style.Auto {
		return 0
	}
	cells, _ := pack.CellsOf(int64(gap), length)
	return max(cells, 0)
}

// gaps returns the cells between columns and between rows inside a content box of w by h.
func gaps(s *style.Style, w, h int) (columns, rows int) {
	return lengthIn(s.ColumnGap, s.Gap, w), lengthIn(s.RowGap, s.Gap, h)
}
