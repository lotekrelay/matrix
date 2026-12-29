package paint

import (
	"slices"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// shadowAlpha is the default opacity applied to opaque shadow colors.
const shadowAlpha = 0.65

// textContrast is the minimum WCAG contrast ratio enforced for text on custom backgrounds.
const textContrast = 4.5

// surface holds the resolved colors and geometry for painting a node or [Overlay].
// All color fields are resolved via [tones].
type surface struct {
	bounds style.Rect
	style  *style.Style
	theme  *style.Theme
	state  style.State
	clip   style.Rect // Ancestor clip bounds on screen.
	dark   bool
	data   *nodeData // Per-node cache storage, or nil for overlays.

	rim   rim
	fill  style.Color // Resolved surface fill color, or [style.NoColor]; may be translucent.
	veils bool        // True for plain surfaces whose translucent fill tints underlying content directly.

	line  style.Color    // Base border color.
	lines [4]style.Color // Per-side border color overrides.
	lined bool           // True when the style explicitly specifies a border color.

	ink   style.Color // Foreground color inside the surface.
	outer style.Color // Inherited foreground color outside the surface.

	// Pixel Mode fields; see [brush.isPictured].
	pictured bool
	ground   style.Color // Resolved backdrop color behind the surface.
	cast     style.Color // Style shadow color override, or [style.NoColor].
	level    float64     // Interpolated elevation during transitions.
}

// around holds inherited foreground and backdrop colors from ancestor nodes.
type around struct {
	fg     style.Color // Inherited text color, or [style.NoColor] to use the theme default.
	ground style.Color // Composited opaque backdrop from ancestor fills, or [style.NoColor].
	onPage bool        // True when no ancestor has a fill, deferring to brush.pageNow via [brush.behindOf].
}

// behindOf returns the effective backdrop color for in. Full-screen fills such
// as dialog backdrops update brush.pageNow for subsequent elements.
func (b *brush) behindOf(in around) style.Color {
	if in.onPage {
		return b.pageNow
	}
	return in.ground
}

// isDark reports whether theme resolves scheme-adaptive colors in dark mode.
func isDark(theme *style.Theme) bool { return theme == nil || theme.Scheme != style.Light }

// textColor returns the default text foreground color for in under theme.
func textColor(in around, theme *style.Theme) style.Color {
	if in.fg == style.NoColor && theme != nil {
		return theme.FG
	}
	return in.fg
}

func hasMaterial(s *style.Style) bool { return s.Material > style.Plain }

// inkOf resolves the text foreground color for a surface, adjusting theme ink for
// contrast when a custom background overrides the surface fill.
func (b *brush) inkOf(c *dom.Colors, s *style.Style, state style.State, in around, dark bool) style.Color {
	if c.FG != style.NoColor || c.Ink == style.NoColor {
		return c.FG
	}
	if c.BG == style.NoColor || state.Has(style.Disabled) || s.Material == style.Skeleton {
		return c.Ink
	}
	// Theme ink targets the theme fill; adjust it for legibility over a custom background.
	ground := b.over(b.ground(c.Fill, dark), b.behindOf(in), b.bg)
	ground = b.over(b.ground(c.BG, dark), ground, b.bg)
	if ground == style.NoColor || ground == style.DefaultColor {
		ground = b.bg
	}
	return style.Color(chroma.Legible(uint64(b.ink(c.Ink, dark)), uint64(ground), textContrast))
}

// lineOf resolves the border color from c, theme, and interaction state.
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

// paints holds the input style and color transition endpoints for resolving a [surface].
type paints struct {
	style *style.Style
	theme *style.Theme
	state style.State

	colors dom.Colors // Target colors.
	from   dom.Colors // Starting colors when at < 1.
	at     float64    // Transition progress in [0, 1].
}

// settle populates s from p and in, returning the inherited [around] context for descendants.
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
		for i := range c.Borders { // Fill missing per-side endpoints with the base border color before interpolating.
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

// shadowOf resolves the translucent shadow color from c or theme.
//
// Theme shadows are converted to an equivalent alpha of black that produces the
// same darkening on the page background, preventing shadows from brightening
// darker underlying surfaces (such as dimmed dialog backdrops).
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

// drawSurface renders s's fill and border, delegating to Pixel Mode images when
// enabled. In Text Mode, surfaces render only fill and border without shadows.
func (b *brush) drawSurface(s *surface) {
	if s.bounds.Empty() {
		return
	}
	if s.pictured && b.drawPicturedSurface(s) {
		return
	}
	s.pictured = false
	b.drawFill(s)
	b.drawBorder(s)
}

// drawFill paints s's fill, skipping border cells whose exterior reveals the backdrop.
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
	// Partition into a 3x3 grid (corners, edges, interior) where each patch shares one rim state.
	xs := [...][2]int{{r.X, 1}, {r.X + 1, r.W - 2}, {r.Right() - 1, min(r.W-1, 1)}}
	ys := [...][2]int{{r.Y, 1}, {r.Y + 1, r.H - 2}, {r.Bottom() - 1, min(r.H-1, 1)}}
	for _, y := range ys {
		for _, x := range xs {
			cells(x[0], y[0], x[1], y[1])
		}
	}
}
