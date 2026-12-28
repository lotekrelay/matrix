package paint

import (
	"slices"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// shadowAlpha is how much of its color a shadow lays over what is under it, if the color does not say so.
const shadowAlpha = 0.65

// textContrast is the contrast by WCAG that the text on a surface has at the least.
const textContrast = 4.5

// surface is what a node or an [Overlay] is made of, with everything settled that its colors depend on. They are ready,
// see [tones].
type surface struct {
	bounds style.Rect
	style  *style.Style
	theme  *style.Theme
	state  style.State
	clip   style.Rect // What everything around it leaves of the screen.
	dark   bool
	data   *nodeData // Where to keep what takes work to draw, or nil.

	rim    rim
	fill   style.Color // What it is filled with, or none. It may let what is behind through.
	veils  bool        // It has no material: what is behind shows through its fill as it is, and not only in color.
	shadow style.Color // Color of its shadow, or none.

	line  style.Color    // Color of the border,
	lines [4]style.Color // and of its sides, where they differ from that.
	lined bool           // The style has a say in the color of the border.

	ink   style.Color // Text on it,
	outer style.Color // and around it.

	// What only a picture of it shows, see [brush.isPictured].

	pictured bool
	ground   style.Color // What is behind it.
	cast     style.Color // Color that its style gives the shadow, or none.
	level    float64     // Its elevation, in between two of them on its way through a transition.
}

// around is what a node takes from those that it is in.
type around struct {
	fg     style.Color // Color of text, or none for that of the theme.
	ground style.Color // What the fills behind it come to, which is opaque or none.
	onPage bool        // There are none but the page, so that is what counts as ground: see brush.behindOf.
}

// behindOf returns what is behind a node inside of in. A fill that covers all of the screen, such as the veil of a
// dialog, changes that for what is painted later.
func (b *brush) behindOf(in around) style.Color {
	if in.onPage {
		return b.pageNow
	}
	return in.ground
}

// isDark reports whether colors that depend on a scheme are dark under theme.
func isDark(theme *style.Theme) bool { return theme == nil || theme.Scheme != style.Light }

// textColor returns the color of text that is given none, in a node inside of in.
func textColor(in around, theme *style.Theme) style.Color {
	if in.fg == style.NoColor && theme != nil {
		return theme.FG
	}
	return in.fg
}

func hasMaterial(s *style.Style) bool { return s.Material > style.Plain }

// inkOf returns the color of the text on a surface with the colors c, or none if it does not have one of its own.
func (b *brush) inkOf(c *dom.Colors, s *style.Style, state style.State, in around, dark bool) style.Color {
	if c.FG != style.NoColor || c.Ink == style.NoColor {
		return c.FG
	}
	if c.BG == style.NoColor || state.Has(style.Disabled) || s.Material == style.Skeleton {
		return c.Ink
	}
	// The theme has the ink for its own fill. It takes another one to read on this background.
	ground := b.over(b.ground(c.Fill, dark), b.behindOf(in), b.bg)
	ground = b.over(b.ground(c.BG, dark), ground, b.bg)
	if ground == style.NoColor || ground == style.DefaultColor {
		ground = b.bg
	}
	return style.Color(chroma.Legible(uint64(b.ink(c.Ink, dark)), uint64(ground), textContrast))
}

// lineOf returns the color of the border of a box with the colors c.
func lineOf(c *dom.Colors, theme *style.Theme, state style.State) style.Color {
	switch {
	case c.Border != style.NoColor:
		return c.Border
	case c.Edge != style.NoColor:
		return c.Edge
	case theme == nil:
		return style.NoColor
	case state&(style.FocusVisible|style.Editing|style.DropTarget) != 0:
		return theme.BorderFocused
	}
	return theme.Border
}

// paints is what the colors of a surface come from.
type paints struct {
	style *style.Style
	theme *style.Theme
	state style.State

	colors dom.Colors // Where it is going,
	from   dom.Colors // and where it comes from,
	at     float64    // if this is less than 1.
}

// settle puts the colors of p into s, and returns what the content of the surface takes from it.
func (b *brush) settle(s *surface, p *paints, in around) (inside around) {
	st, dark := p.style, isDark(p.theme)
	s.style, s.theme, s.state, s.dark = st, p.theme, p.state, dark
	s.ground = b.behindOf(in)
	s.outer = textColor(in, p.theme)
	s.rim = b.rimOf(&st.Border)
	s.veils = !hasMaterial(st)
	s.lined = st.Border.Color != style.NoColor || st.Border.Colors[0] != style.NoColor

	c := p.colors
	c.FG = b.inkOf(&c, st, p.state, in, dark)
	c.Border = lineOf(&c, p.theme, p.state)
	owns := c.FG != style.NoColor
	if p.at < 1 {
		from := p.from
		from.FG = b.inkOf(&from, st, p.state, in, dark)
		from.Border = lineOf(&from, p.theme, p.state)
		owns = owns || from.FG != style.NoColor
		if from.FG == style.NoColor {
			from.FG = s.outer
		}
		if c.FG == style.NoColor {
			c.FG = s.outer
		}
		for i := range c.Borders { // A side without a color of its own has that of the border.
			if from.Borders[i] == style.NoColor && c.Borders[i] != style.NoColor {
				from.Borders[i] = from.Border
			} else if c.Borders[i] == style.NoColor && from.Borders[i] != style.NoColor {
				c.Borders[i] = c.Border
			}
		}
		if from.Shadow != c.Shadow && p.theme != nil {
			from.Shadow = b.shadowOf(from.Shadow, p.theme, dark)
			c.Shadow = b.shadowOf(c.Shadow, p.theme, dark)
		}
		c = from.Toward(c, p.at)
	}

	s.fill = b.ground(c.BG, dark)
	if fill := b.ground(c.Fill, dark); fill != style.NoColor {
		s.fill = b.over(s.fill, fill, b.bg)
	}
	if opacity(s.fill) == 0 {
		s.fill = style.NoColor
	}
	inside = in
	if owns {
		inside.fg = b.ink(c.FG, dark)
	}
	s.ink = textColor(inside, p.theme)
	s.line, s.lines = c.Border, c.Borders
	if st.Material == style.Skeleton && !isStill(p.theme) {
		s.fill, s.line = faded(s.fill, b.pulse), faded(b.ink(s.line, dark), b.pulse)
	}
	if st.Shadow == style.On && p.theme != nil {
		s.shadow = b.shadowOf(c.Shadow, p.theme, dark)
	}
	if s.fill != style.NoColor {
		inside.ground, inside.onPage = b.over(s.fill, s.ground, b.bg), false
		if s.bounds.Intersect(s.clip).Intersect(b.whole()) == b.whole() {
			b.pageNow = inside.ground
		}
	}
	s.cast = c.Shadow
	s.pictured = b.isPictured(s)
	return inside
}

// shadowOf returns the color that a shadow lays over what is under it: c, or that of the theme if c is none.
//
// The theme has its color for a shadow on the page. As it is, that would brighten what is darker than the page, such as
// what is under the veil of a dialog. So it becomes as much black as comes to the same on the page.
func (b *brush) shadowOf(c style.Color, theme *style.Theme, dark bool) style.Color {
	if c != style.NoColor {
		if c = b.ground(c, dark); isOpaque(c) {
			c = b.ground(c.Alpha(shadowAlpha), dark)
		}
		return c
	}
	page := b.over(b.ground(theme.BG, dark), b.bg, b.bg)
	if page == style.DefaultColor {
		page = b.bg
	}
	shaded := b.over(b.ground(theme.ShadowDark.Alpha(shadowAlpha), dark), page, b.bg)
	alpha := shadowAlpha
	if lit := brightness(page); lit > 0 {
		alpha = min(max(1-brightness(shaded)/lit, 0), 1)
	}
	return style.Black.Alpha(alpha)
}

// drawSurface draws s: the shadow, the fill and the border. In cells, that is all that a surface is in Text Mode. What
// is on it is drawn afterwards.
func (b *brush) drawSurface(s *surface) {
	if s.bounds.Empty() {
		return
	}
	if s.pictured && b.drawPicturedSurface(s) {
		return
	}
	s.pictured = false
	b.drawShadow(s)
	b.drawFill(s)
	b.drawBorder(s)
}

// drawShadow tints a row and a column of cells next to the body of s, on the sides away from the light.
func (b *brush) drawShadow(s *surface) {
	body := s.rim.body(s.bounds)
	if s.shadow == style.NoColor || body.Empty() {
		return
	}
	light := s.theme.Light
	if light == 0 {
		light = style.Top | style.Left
	}
	away := func(near, far style.Side) int {
		switch {
		case light.Has(near) == light.Has(far):
			return 0
		case light.Has(near):
			return 1
		}
		return -1
	}
	dx, dy := away(style.Left, style.Right), away(style.Top, style.Bottom)
	if dx != 0 {
		column := body.Add(style.Point{Y: dy})
		column.W = 1
		if column.X = body.Right(); dx < 0 {
			column.X = body.X - 1
		}
		b.veil(column, s.shadow)
	}
	if dy != 0 {
		row := body.Add(style.Point{X: dx}).Intersect(style.Rect{
			Point: style.Point{X: body.X, Y: body.Y}, Size: body.Size,
		})
		row.H = 1
		if row.Y = body.Bottom(); dy < 0 {
			row.Y = body.Y - 1
		}
		b.veil(row, s.shadow)
	}
}

// drawFill fills s, but for those cells of the rim that show what is behind it.
func (b *brush) drawFill(s *surface) {
	if s.fill == style.NoColor || s.bounds.Intersect(b.clip).Empty() {
		return
	}
	lay := b.cover
	if s.veils {
		lay = b.veil
	}
	r, rim := s.bounds, &s.rim
	if !slices.Contains(rim.behind[:], true) {
		lay(r, s.fill)
		return
	}
	cells := func(x, y, w, h int) {
		if w > 0 && h > 0 && !rim.behind[rim.at(r, x, y)] {
			lay(style.Rect{Point: style.Point{X: x, Y: y}, Size: style.Size{W: w, H: h}}, s.fill)
		}
	}
	// The corners, the sides between them, and the middle are alike in all of their cells.
	xs := [...][2]int{{r.X, 1}, {r.X + 1, r.W - 2}, {r.Right() - 1, min(r.W-1, 1)}}
	ys := [...][2]int{{r.Y, 1}, {r.Y + 1, r.H - 2}, {r.Bottom() - 1, min(r.H-1, 1)}}
	for _, y := range ys {
		for _, x := range xs {
			cells(x[0], y[0], x[1], y[1])
		}
	}
}
