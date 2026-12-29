package theme

import (
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
)

// Border opacity levels applied to foreground or tone colors.
const (
	lineAlpha         = 0.14 // Dividers, card outlines, and section rules.
	edgeAlpha         = 0.20 // Resting border on toned surfaces.
	edgeAlphaDisabled = 0.10
	edgeAlphaDark     = 0.30 // Hovered or selected border in dark mode.
	edgeAlphaLight    = 0.40 // Hovered or selected border in light mode.
)

// Blend weights used to wash accent or foreground colors into surface fills.
const (
	tintWash         = 0.12
	invalidWash      = 0.18
	activeWash       = 0.13 // Pressed, dragged, or focused state.
	hoverWash        = 0.08 // Hovered state on toned surfaces.
	hoverWashNeutral = 0.09 // Hovered state on neutral surfaces (mixed toward FG).
	maxWash          = 0.45
	lightWash        = 1.6  // Multiplier on panels lighter than a light-mode page.
	idleWash         = 0.06 // Disabled solid fill mixed from page toward FG.
)

// Surface identifies an element's material, tone, and elevation using the
// numeric enum values defined in package style.
type Surface struct {
	Material, Tone uint8
	Elevation      int8
}

// Surface materials matching the numeric values of style.Material.
const (
	materialPanel uint8 = iota + 2
	materialTint
	materialSolid
	materialGlass
	materialSkeleton
)

// Surface elevation bounds matching package style.
const (
	flat         = -128
	minElevation = -5
	maxElevation = 5
)

// Interactive state bitflags matching style.State.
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

// Composite state masks that share visual treatment.
const (
	held   = pressed | dragged
	ringed = focusVisible | editing | dropTarget
)

// Paint computes the fill, text (ink), and border (edge) colors for surface s
// in the given style.State bitmask under the theme palette in refs.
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
	// Preserve terminal-default or transparent theme tokens when the surface did not modify them.
	if fill == p.bg {
		fill = p.color(BG)
	}
	if ink == p.fg {
		ink = p.color(FG)
	}
	return fill, ink, edge
}

// painter resolves surface colors using concrete opaque RGB colors, substituting
// built-in defaults where the theme defers to the terminal.
type painter struct {
	colors  *Colors
	light   bool
	surface Surface
	state   uint16
	toned   bool   // True when surface.Tone specifies a non-neutral accent tone.
	bg, fg  uint64 // Resolved page and text colors.
	accent  uint64 // Resolved tone color, defaulting to Primary when Tone is Auto.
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

	// Disabled surfaces ignore all other states; busy surfaces ignore pointer interaction.
	switch {
	case p.any(disabled):
		p.state = disabled
	case p.any(busy):
		p.state &^= hovered | held | dropTarget
	}
	return p
}

func (p *painter) color(i int) uint64 {
	return p.colors.at(i, p.light)
}

func (p *painter) tone(tone uint8) uint64 {
	return drawnAs(p.colors.tone(p.light, tone), p.fg)
}

func (p *painter) any(states uint16) bool {
	return p.state&states != 0
}

// fill computes the surface background color, or 0 for unfilled materials.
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

// Fractions of theme depth applied per elevation step.
const (
	upStep   = 0.35 // Raised levels lightening above the page.
	pastStep = 0.15 // Raised levels darkening on near-white pages.
	downStep = 0.25 // Recessed levels below the page.
)

// panel returns the neutral fill color for p.surface's elevation. Level 0 and 1
// start at BGSecondary and step outward; negative levels start at BGInset and
// darken further.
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
			well = below // Keep recessed wells darker than the highest raised panel.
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

// moved shifts c's lightness by dl and flattens it to sRGB, or returns c if dl is 0.
func moved(c uint64, dl float64) uint64 {
	if dl == 0 {
		return c
	}
	return chroma.Flat(chroma.DeltaL(c, dl))
}

// level returns p.surface.Elevation clamped to [minElevation, maxElevation], mapping flat to 0.
func (p *painter) level() int8 {
	if p.surface.Elevation == flat {
		return 0
	}
	return min(max(p.surface.Elevation, minElevation), maxElevation)
}

// washed blends accent and state washes into ground while preserving ground's alpha.
func (p *painter) washed(ground uint64, share float64) uint64 {
	alpha := float64(pack.Opacity(ground)) / 255
	ground = chroma.Opaque(ground)
	more := 1.0
	if p.light && p.surface.Material != materialGlass && lightness(ground) > lightness(p.bg) {
		more = lightWash // Stronger wash needed to stay distinct on panels lighter than a light page.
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
		// Focused neutral surfaces always use the primary accent for consistent focus indication.
		ground = chroma.Mix(ground, accent, min(share*more, maxWash))
		accent, share = p.tone(tonePrimary), activeWash
	case p.any(held | ringed):
		share += activeWash
	}
	return chroma.Alpha(chroma.Mix(ground, accent, min(share*more, maxWash)), alpha)
}

// selectedWash returns the accent blend weight used for selected fills.
func selectedWash(light bool) float64 {
	if light {
		return 0.115
	}
	return 0.13
}

// solid returns the full-strength tone fill, defaulting to p.fg when neutral.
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
		return chroma.Mix(full, p.bg, 0.08) // Mixing p.fg toward p.fg is a no-op, so shift toward p.bg instead.
	}
	return chroma.Mix(full, p.fg, 0.16)
}

// glass returns a translucent fill for glass surfaces.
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

// skeleton returns the peak pulse fill color for a skeleton placeholder.
func (p *painter) skeleton() uint64 {
	if p.light {
		return chroma.Mix(p.bg, p.fg, 0.60)
	}
	return chroma.Mix(p.bg, p.fg, 0.30)
}

// ink returns the foreground text color over fill.
func (p *painter) ink(fill uint64) uint64 {
	if p.surface.Material == materialSkeleton {
		return fill // Hide placeholder text; it exists only to establish layout size.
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

// restingInk returns the base text color before contrast adjustment against fill.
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

// edge returns the border color for the surface, which may be translucent.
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

// glassEdge returns the rim highlight for glass surfaces, softened when raised
// because outer shadows already define the boundary.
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

// focusEdge blends accent into border for focused outlines.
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

// disabledShare returns the blend factor keeping disabled text muted against its background.
func disabledShare(light bool) float64 {
	if light {
		return 0.60
	}
	return 0.40
}
