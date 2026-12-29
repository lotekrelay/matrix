package paint

import (
	"slices"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Overlay describes a standalone box painted above the DOM tree, such as a tooltip.
type Overlay struct {
	Bounds style.Rect    // Outer box including border and padding; shadows extend outside it.
	Style  *style.Style  // Surface, border, padding, and ink style; must not be mutated after passing to Paint.
	Theme  *style.Theme  // Active theme; must not be nil.
	Lines  [][]text.Span // Styled text lines in visual order; must not be mutated after passing to Paint.
}

func (o *Overlay) equal(p *Overlay) bool {
	return o.Bounds == p.Bounds && o.Style == p.Style && o.Theme == p.Theme &&
		slices.EqualFunc(o.Lines, p.Lines, slices.Equal[[]text.Span])
}

// pulses reports whether o has an active animated skeleton pulse or ripple.
func (o Overlay) pulses() bool {
	ripples := isRippling(o.Style.Pixel.Ripple) && o.Theme.Render == style.PixelMode
	return (o.Style.Material == style.Skeleton || ripples) && !isStill(o.Theme)
}

// extent returns o's painted bounds, expanded by 1 cell on each side when shadowed.
func (o *Overlay) extent() style.Rect {
	r := o.Bounds
	if o.Style.Shadow != style.On || r.Empty() {
		return r
	}
	return style.Rect{
		Point: style.Point{X: r.X - 1, Y: r.Y - 1}, Size: style.Size{W: r.W + 2, H: r.H + 2},
	}
}

// content returns o's interior bounds after subtracting border and padding.
func (o *Overlay) content(r *rim) style.Rect {
	edge := func(side style.Side) style.Dimension {
		if r.sides&side == 0 {
			return style.Auto
		}
		return style.Cells(1)
	}
	inner := o.Bounds.Inset(style.Edges{
		Top: edge(style.Top), Right: edge(style.Right), Bottom: edge(style.Bottom), Left: edge(style.Left),
	})
	return inner.Inset(o.Style.Padding)
}

func (b *brush) paintOverlay(o *Overlay, in around) {
	b.clipTo(b.whole())
	if o.extent().Intersect(b.clip).Empty() {
		return
	}
	p := paints{style: o.Style, theme: o.Theme, at: 1, colors: dom.Colors{
		FG: o.Style.FG, BG: o.Style.BG, Shadow: o.Style.ShadowColor,
		Border: o.Style.Border.Color, Borders: o.Style.Border.Colors,
	}}
	if hasMaterial(o.Style) {
		p.colors.Fill, p.colors.Ink, p.colors.Edge = o.Theme.Paint(o.Style.Surface, 0)
	}
	s := surface{bounds: o.Bounds, clip: b.whole()}
	inside := b.settle(&s, &p, in)
	if o.Style.Elevation != style.Flat {
		s.level = float64(o.Style.Elevation)
	}
	b.drawSurface(&s)

	box := o.content(&s.rim)
	b.clipTo(box)
	base := o.Style.Ink
	base.BG = style.NoColor // Surface fill already painted the background.
	base.FG = b.ink(textColor(inside, o.Theme), s.dark)
	base.UnderlineColor = b.ink(base.UnderlineColor, s.dark)
	for i := range min(len(o.Lines), box.H) {
		b.drawSpans(box.X, box.Y+i, o.Lines[i], &base, s.dark, nil, 0)
	}
}
