package theme

import (
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
)

// Alpha of the lines around things, which are drawn in the color of the text.
const (
	lineAlpha         = 0.14 // Of a line on the page: between two regions, around a card, below a heading.
	edgeAlpha         = 0.20 // Of the edge of something with a tone.
	edgeAlphaDisabled = 0.10
	edgeAlphaDark     = 0.30 // Under the mouse, in a dark theme.
	edgeAlphaLight    = 0.40 // Under the mouse, in a light theme.
)

// Shares of a color that a surface takes on.
const (
	tintWash         = 0.12
	invalidWash      = 0.18
	activeWash       = 0.13 // Held down, or with the focus.
	hoverWash        = 0.08 // Under the mouse, with a tone.
	hoverWashNeutral = 0.09 // Under the mouse, without one, of the color of the text.
	maxWash          = 0.45
	lightWash        = 1.6  // How much more of each a panel takes that is lighter than a light page.
	idleWash         = 0.06 // On the page, of the color of the text, for a full tone that takes no input.
)

// Surface is what an element is made of, in the numbers of package style.
type Surface struct {
	Material, Tone uint8
	Elevation      int8
}

// Materials of a surface, numbered as in package style.
const (
	materialPanel uint8 = iota + 2
	materialTint
	materialSolid
	materialGlass
	materialSkeleton
)

// Elevations of a surface, as in package style.
const (
	flat         = -128
	minElevation = -5
	maxElevation = 5
)

// States of a surface that show in its colors, numbered as in package style.
const (
	selected uint16 = 1 << iota
	mixed
	_
	_
	hovered
	_
	_
	focusVisible
	editing
	pressed
	dropTarget
	dragged
	invalid
	busy
	disabled
)

// Groups of states that look the same.
const (
	held   = pressed | dragged
	ringed = focusVisible | editing | dropTarget
)

// Paint returns the colors that s has in a style.State under the theme with the colors in refs: what it is filled with,
// the text on it, and its edge.
func Paint[C ~uint64](refs Refs[C], light bool, s Surface, state uint16) (fill, ink, edge C) {
	colors := refs.load()
	f, i, e := colors.paint(light, s, state)
	return C(f), C(i), C(e)
}

func (c *Colors) paint(light bool, s Surface, state uint16) (fill, ink, edge uint64) {
	p := newPainter(c, light, s, state)
	fill = p.fill()
	ink = p.ink(fill)
	edge = p.edge(fill)
	// What the theme leaves to the terminal stays that way where the surface takes it as it is.
	if fill == p.bg {
		fill = p.color(BG)
	}
	if ink == p.fg {
		ink = p.color(FG)
	}
	return fill, ink, edge
}

// painter is what the colors of a surface are computed from. Its colors are opaque, and those that the theme leaves to
// the terminal have their built-in values.
type painter struct {
	colors  *Colors
	light   bool
	surface Surface
	state   uint16
	toned   bool   // Whether the tone has a color of its own.
	bg, fg  uint64 // Page and text.
	accent  uint64 // uint64 of the tone, or the main accent if none is set.
}

func newPainter(c *Colors, light bool, s Surface, state uint16) painter {
	p := painter{colors: c, light: light, surface: s, state: state, toned: s.Tone > toneNeutral}
	own := builtins(light)
	p.bg = drawnAs(p.color(BG), own.page)
	p.fg = drawnAs(p.color(FG), own.text)
	p.accent = p.tone(max(s.Tone, toneNeutral))
	if s.Tone == toneAuto {
		p.accent = p.tone(tonePrimary)
	}

	// What takes no input does not react to it, and what is busy does not for now.
	switch {
	case p.any(disabled):
		p.state = disabled
	case p.any(busy):
		p.state &^= hovered | held | dropTarget
	}
	return p
}

// color returns the color of the theme at i.
func (p *painter) color(i int) uint64 {
	return p.colors.at(i, p.light)
}

// tone returns the color of a tone to compute with.
func (p *painter) tone(tone uint8) uint64 {
	return drawnAs(p.colors.tone(p.light, tone), p.fg)
}

// any reports whether the surface is in one of the given states.
func (p *painter) any(states uint16) bool {
	return p.state&states != 0
}

// fill returns what the surface is filled with, or 0 if it has no fill.
func (p *painter) fill() uint64 {
	switch p.surface.Material {
	case materialPanel:
		return p.washed(p.panel(), 0)
	case materialTint:
		return p.washed(p.panel(), tintWash)
	case materialSolid:
		return p.solid()
	case materialGlass:
		return p.glass()
	case materialSkeleton:
		return p.skeleton()
	}
	return 0
}

// Shares of the depth of the theme that lie between two levels of a surface.
const (
	upStep   = 0.35 // Above the page, toward the light. A level has to show by its fill alone.
	pastStep = 0.15 // The same on a page that is too light for that, where they get darker.
	downStep = 0.25 // Below the page.
)

// panel returns the neutral color of a surface at its level above the page. The lowest is that of any panel on the
// page, which one without a level has as well, and the others go on from there, away from the page. The highest well is
// that of a text field, and the others are darker.
func (p *painter) panel() uint64 {
	level := int(p.level())
	if p.surface.Elevation == flat {
		return p.bg
	}
	page, lowest := lightness(p.bg), drawnAs(p.color(BGSecondary), p.bg)
	well, fall := drawnAs(p.color(BGInset), p.bg), lightness(drawnAs(p.color(ShadowDark), p.bg))-page
	climb := (lightness(drawnAs(p.color(ShadowLight), p.bg)) - page) * upStep
	if lightness(lowest) < page {
		climb = fall * pastStep
		if below := moved(lowest, maxElevation*climb); lightness(below) < lightness(well) {
			well = below // What is sunk stays darker than all that is raised.
		}
	}
	if level < 0 {
		return moved(well, float64(-level-1)*fall*downStep)
	}
	return moved(lowest, float64(max(level, 1)-1)*climb)
}

func lightness(c uint64) float64 {
	l, _, _, _ := chroma.ToOKLCH(c)
	return l
}

// moved returns c with its lightness moved by dl, and c itself if that is nothing.
func moved(c uint64, dl float64) uint64 {
	if dl == 0 {
		return c
	}
	return chroma.Flat(chroma.DeltaL(c, dl))
}

// level returns the elevation of the surface as it is drawn.
func (p *painter) level() int8 {
	if p.surface.Elevation == flat {
		return 0
	}
	return min(max(p.surface.Elevation, minElevation), maxElevation)
}

// washed returns ground with a share of the accent, and more of it for the states that show in a neutral surface. It
// keeps the alpha of ground.
func (p *painter) washed(ground uint64, share float64) uint64 {
	alpha := float64(pack.Opacity(ground)) / 255
	ground = chroma.Opaque(ground)
	more := 1.0
	if p.light && p.surface.Material != materialGlass && lightness(ground) > lightness(p.bg) {
		more = lightWash // It sets off from the other side of the page, which it has to get away from all the same.
	}
	if p.any(hovered) && !p.any(held|ringed) {
		if p.toned {
			ground = chroma.Mix(ground, p.accent, hoverWash*more)
		} else {
			ground = chroma.Mix(ground, p.fg, hoverWashNeutral*more)
		}
	}
	accent := p.accent
	if p.any(invalid) {
		accent = p.tone(toneDanger)
		share = max(share, invalidWash)
	}
	switch {
	case p.any(selected):
		share += selectedWash(p.light)
	case p.any(mixed):
		share += selectedWash(p.light) / 2
	}
	switch {
	case p.any(ringed) && p.surface.Tone == toneNeutral && !p.any(invalid):
		// What has no tone shows the focus in the main accent all the same, as a field does: that is what the focus
		// looks like, whatever has it.
		ground = chroma.Mix(ground, accent, min(share*more, maxWash))
		accent, share = p.tone(tonePrimary), activeWash
	case p.any(held | ringed):
		share += activeWash
	}
	return chroma.Alpha(chroma.Mix(ground, accent, min(share*more, maxWash)), alpha)
}

// selectedWash returns the share of the main accent that Theme.Selection has.
func selectedWash(light bool) float64 {
	if light {
		return 0.115
	}
	return 0.13
}

// solid returns the tone at full strength. Without a tone it is that of the text.
func (p *painter) solid() uint64 {
	if p.any(disabled) {
		return chroma.Mix(p.bg, p.fg, idleWash)
	}
	tone := p.surface.Tone
	if p.any(invalid) {
		tone = toneDanger
	}
	full := p.tone(tone)
	switch {
	case p.any(held):
		return chroma.Mix(full, p.bg, 0.13)
	case !p.any(hovered | ringed):
		return full
	case full == p.fg:
		return chroma.Mix(full, p.bg, 0.08) // It has no more of the color of the text to take on.
	}
	return chroma.Mix(full, p.fg, 0.16)
}

// glass returns a color that what is behind it shows through.
func (p *painter) glass() uint64 {
	alpha := 0.78
	if p.any(hovered) {
		alpha = 0.84
	}
	var ground uint64
	switch {
	case p.level() < 0:
		ground, alpha = drawnAs(p.color(ShadowDark), p.bg), 0.45
	case p.light:
		ground = chroma.Mix(p.bg, chroma.White, 0.38)
	default:
		ground = chroma.Mix(p.bg, p.fg, 0.04)
	}
	share := 0.0
	if p.surface.Tone != toneAuto {
		share = tintWash
	}
	return p.washed(chroma.Alpha(ground, alpha), share)
}

// skeleton returns the color of a placeholder at the height of its pulse.
func (p *painter) skeleton() uint64 {
	if p.light {
		return chroma.Mix(p.bg, p.fg, 0.60)
	}
	return chroma.Mix(p.bg, p.fg, 0.30)
}

// ink returns the color of text on fill.
func (p *painter) ink(fill uint64) uint64 {
	if p.surface.Material == materialSkeleton {
		return fill // Text in a placeholder only gives it its size.
	}
	ground := chroma.BlendOver(fill, p.bg)
	if p.any(disabled) {
		return chroma.Mix(ground, p.restingInk(), disabledShare(p.light))
	}
	if p.surface.Material == materialSolid {
		return chroma.InkOn(ground)
	}
	return chroma.Legible(p.restingInk(), ground, textContrast)
}

// restingInk returns the color of text before it is made to read on the fill.
func (p *painter) restingInk() uint64 {
	switch {
	case p.toned && p.surface.Material != materialSolid:
		return p.accent
	case p.any(selected):
		return drawnAs(p.color(FGHighlight), p.fg)
	case p.any(held):
		if p.light {
			return chroma.Mix(p.fg, chroma.White, 0.10)
		}
		return chroma.Mix(p.fg, chroma.Black, 0.10)
	case p.any(hovered) && !p.light:
		return chroma.Flat(chroma.DeltaL(p.fg, -0.075))
	case p.any(hovered):
		return chroma.Flat(chroma.DeltaL(p.fg, 0.075))
	}
	return p.fg
}

// edge returns the color of a line around the surface, which may let what is behind it through.
func (p *painter) edge(fill uint64) uint64 {
	material := p.surface.Material
	switch {
	case material == materialSkeleton:
		return fill
	case p.any(disabled):
		return chroma.Alpha(p.fg, edgeAlphaDisabled)
	case p.any(invalid):
		return p.colors.tone(p.light, toneDanger)
	case p.any(ringed) && material == materialSolid:
		return p.color(FGHighlight)
	case p.any(ringed) && p.toned:
		return focusEdge(chroma.Alpha(p.fg, edgeAlpha), p.accent, p.light)
	case p.any(ringed):
		return p.color(BorderFocused)
	case material == materialSolid:
		return fill
	case p.any(selected):
		return chroma.Alpha(p.accent, hoverEdgeAlpha(p.light))
	case material == materialGlass && p.level() >= 0:
		return p.glassEdge()
	case p.toned && p.any(hovered):
		return chroma.Alpha(p.accent, hoverEdgeAlpha(p.light))
	case p.toned:
		return chroma.Alpha(p.accent, edgeAlpha)
	case p.any(hovered):
		return chroma.Alpha(p.fg, hoverEdgeAlpha(p.light))
	}
	return p.color(Border)
}

// glassEdge returns the glint around glass, which is fainter where it is raised and has a shadow to stand out by.
func (p *painter) glassEdge() uint64 {
	lit := p.color(ShadowLight)
	if p.level() > 0 {
		return chroma.Mix(chroma.Alpha(lit, 0.10), p.fg, 0.05)
	}
	share := 0.10
	if p.any(hovered) {
		share = 0.30
	}
	if p.light {
		return chroma.Mix(chroma.Alpha(chroma.Black, 0.08), p.fg, share)
	}
	return chroma.Mix(chroma.Alpha(lit, 0.60), p.fg, share)
}

// focusEdge returns the edge that border turns into with the focus.
func focusEdge(border, accent uint64, light bool) uint64 {
	if light {
		return chroma.Mix(border, accent, 0.50)
	}
	return chroma.Mix(border, accent, 0.40)
}

func hoverEdgeAlpha(light bool) float64 {
	if light {
		return edgeAlphaLight
	}
	return edgeAlphaDark
}

// disabledShare returns how much of itself the text of what takes no input keeps.
func disabledShare(light bool) float64 {
	if light {
		return 0.60
	}
	return 0.40
}
