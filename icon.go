package matrix

import "math"

// IconName identifies a built-in resolution-independent vector icon rendered via
// anti-aliased SDF paths in pixel mode and crisp Unicode glyphs in text mode.
type IconName uint8

// IconName constants enumerate the built-in vector icon set.
const (
	IconNone IconName = iota
	IconPlus
	IconMinus
	IconReset
	IconTheme
	IconClose
	IconCheck
	IconSearch
	IconPlay
	IconPause
	IconChevronLeft
	IconChevronRight
	IconChevronUp
	IconChevronDown
)

// TextGlyph returns the canonical Unicode glyph fallback for name in text mode.
func (n IconName) TextGlyph() rune {
	switch n {
	case IconPlus:
		return '+'
	case IconMinus:
		return '−'
	case IconReset:
		return '↺'
	case IconTheme:
		return '◑'
	case IconClose:
		return '✕'
	case IconCheck:
		return '✓'
	case IconSearch:
		return '⌕'
	case IconPlay:
		return '▶'
	case IconPause:
		return '⏸'
	case IconChevronLeft:
		return '‹'
	case IconChevronRight:
		return '›'
	case IconChevronUp:
		return '⌃'
	case IconChevronDown:
		return '⌄'
	default:
		return ' '
	}
}

type iconGraphic struct {
	Name  IconName
	Color Color
	Role  ColorRole
	Scale float64
	Bold  bool
}

func (g iconGraphic) resolveColor(th *Theme) Color {
	if g.Color.IsSet() && !g.Color.IsDefault() {
		return g.Color
	}
	return th.RoleColor(g.Role)
}

func (g iconGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
	if !fb.valid() || g.Name == IconNone {
		return
	}
	col := okRGB(g.resolveColor(th))
	canvas := okRGB(th.BG)
	alphaOut := caps.KittyGraphics || caps.ITerm2Graphics

	physW, physH := float64(fb.Width), float64(fb.Height)
	cx, cy := physW*0.5, physH*0.5
	scale := g.Scale
	if scale <= 0 {
		scale = 0.65
	}
	sz := min(physW, physH) * clampF(scale, 0.25, 1.0)
	shadeMorphFramebuffer(fb, alphaOut, canvas, func(fx, fy float64, out *morphLayer) {
		if cov := evalIconCoverage(g.Name, fx, fy, cx, cy, sz, g.Bold); cov > 0 {
			out.over(col, cov)
		}
	})
}

func (g iconGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	if buf == nil || r.Empty() || g.Name == IconNone {
		return
	}
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	if !buf.clipRect().Contains(cx, cy) {
		return
	}
	var attrs TextAttr
	if g.Bold {
		attrs = AttrBold
	}
	buf.setCell(cx, cy, Cell{
		Rune:  g.Name.TextGlyph(),
		Width: 1,
		FG:    g.resolveColor(th),
		BG:    buf.At(cx, cy).BG,
		Attrs: attrs,
	})
}

type iconButtonGraphic struct {
	Icon       IconName
	Variant    ButtonVariant
	Rounded    Radius
	Role       ColorRole
	HoverRole  ColorRole
	Borderless bool
	Shadow     bool
	Disabled   bool
	Hovered    bool
	Focused    bool
	Pressed    bool
	CustomFG   Color
	CustomBG   Color
}

func (g iconButtonGraphic) colors(th *Theme) (fill Color, fillAlpha float64, ink Color, border Color, borderAlpha float64) {
	isDark := th.Mode == ModeDark
	accent := th.accentOr(g.Role, th.Primary)
	solid := g.Variant == ButtonSolid
	textVar := g.Variant == ButtonText
	flat := g.Variant == ButtonFlat

	if g.Disabled {
		ink = th.disabledInk()
		if textVar {
			return th.BG, 0, ink, th.BorderDisabled, 0
		}
		return th.BGSecondary, 1, ink, th.BorderDisabled, 0.5
	}

	switch {
	case solid:
		baseFill := accent
		if g.CustomBG.IsSet() {
			baseFill = g.CustomBG
		}
		fill = baseFill
		fillAlpha = 1.0
		if g.Pressed {
			fill = Mix(baseFill, NeoBlack, 0.16)
		} else if g.Hovered {
			if isDark {
				fill = Mix(baseFill, NeoWhite, 0.14)
			} else {
				fill = Mix(baseFill, NeoBlack, 0.10)
			}
		}
		// Derive ink contrast from the resting base fill so press darkening never flips ink polarity.
		if baseFill.Luminance() > 0.36 {
			if isDark {
				ink = Hex("#07131A")
			} else {
				ink = slateInk
			}
		} else {
			ink = NeoWhite
		}
	case textVar:
		fill = th.FG
		fillAlpha = 0
		if g.Pressed {
			fillAlpha = 0.14
			if !isDark {
				fillAlpha = 0.10
			}
		} else if g.Hovered {
			fillAlpha = 0.08
			if !isDark {
				fillAlpha = 0.06
			}
		}
		ink = Mix(th.FG, th.BG, 0.52)
		if g.CustomFG.IsSet() {
			ink = g.CustomFG
		}
		if g.Role != RoleDefault {
			ink = accent
		} else if g.Hovered || g.Focused || g.Pressed {
			ink = th.FG
		}
	case flat:
		// Tactile circular/rounded control fill matching modern web control chips.
		if isDark {
			fill = Mix(th.BG, NeoWhite, 0.075)
		} else {
			fill = Mix(th.BG, NeoBlack, 0.055)
		}
		if g.CustomBG.IsSet() {
			fill = g.CustomBG
		}
		fillAlpha = 1.0
		if g.Pressed {
			if isDark {
				fill = Mix(fill, NeoBlack, 0.22)
			} else {
				fill = Mix(fill, NeoBlack, 0.10)
			}
		} else if g.Hovered {
			if isDark {
				fill = Mix(fill, NeoWhite, 0.07)
			} else {
				fill = Mix(fill, NeoBlack, 0.045)
			}
		}
		ink = th.FG
		if g.Role != RoleDefault {
			ink = accent
		}
	default:
		// ButtonDefault / ButtonRaised / ButtonFilled: crisp surface chip with subtle 1px border.
		if isDark {
			fill = Mix(th.BG, NeoWhite, 0.045)
		} else {
			fill = NeoWhite
		}
		if g.CustomBG.IsSet() {
			fill = g.CustomBG
		}
		fillAlpha = 1.0
		if g.Pressed {
			if isDark {
				fill = Mix(fill, NeoBlack, 0.20)
			} else {
				fill = Mix(fill, NeoBlack, 0.07)
			}
		} else if g.Hovered {
			if isDark {
				fill = Mix(fill, NeoWhite, 0.055)
			} else {
				fill = Mix(fill, NeoBlack, 0.03)
			}
		}
		ink = Mix(th.FG, th.BG, 0.52)
		if g.Role != RoleDefault {
			ink = accent
		} else if g.Hovered || g.Focused || g.Pressed {
			ink = th.FG
		}
		if !g.Borderless {
			if isDark {
				border = NeoWhite
				borderAlpha = 0.08
				if g.Hovered {
					borderAlpha = 0.16
				}
			} else {
				border = slateInk
				borderAlpha = 0.09
				if g.Hovered {
					borderAlpha = 0.18
				}
			}
		}
	}
	if g.HoverRole != RoleDefault && (g.Hovered || g.Focused || g.Pressed) && !solid {
		ink = th.RoleColor(g.HoverRole)
	}
	if g.CustomFG.IsSet() && !solid && !textVar {
		ink = g.CustomFG
	}
	return fill, fillAlpha, ink, border, borderAlpha
}

func (g iconButtonGraphic) paintNative(fb *Framebuffer, th *Theme, caps Capabilities) {
	if !fb.valid() {
		return
	}
	alphaOut := caps.KittyGraphics || caps.ITerm2Graphics
	canvas := okRGB(th.BG)
	fillCol, fillA, inkCol, rimCol, rimA := g.colors(th)
	fill := okRGB(fillCol)
	ink := okRGB(inkCol)
	rim := okRGB(rimCol)
	focusCol := okRGB(th.accentOr(g.Role, th.Primary))
	shdCol := okRGB(NeoBlack)
	shdAlpha := 0.26
	if th.Mode == ModeLight {
		shdAlpha = 0.09
	}

	physW, physH := float64(fb.Width), float64(fb.Height)
	cx, cy := physW*0.5, physH*0.5
	minDim := min(physW, physH)

	// Any RadiusPill vector button that is not a wide horizontal capsule renders as a true circle.
	isCircle := g.Rounded == RadiusPill && physW <= physH*1.35
	var hx, hy, rad float64
	if isCircle {
		margin := 1.0
		if minDim >= 44 {
			margin = 3.0 // 50x60 -> r=22 (exact 44x44 circle with crisp ring-offset room)
		}
		r := max(4.0, minDim*0.5-margin)
		if g.Pressed {
			r *= 0.94
		}
		hx, hy, rad = r, r, r
	} else {
		margin := 2.0
		if minDim < 24 {
			margin = 1.0
		}
		hx = max(4.0, physW*0.5-margin)
		hy = max(4.0, physH*0.5-margin)
		if g.Pressed {
			hx *= 0.95
			hy *= 0.95
		}
		rad = radiusPixels(g.Rounded, min(2*hx, 2*hy), max(16.0, physH))
	}

	// Crisp vector icon size scaled cleanly to button size.
	iconPx := 13.5
	if min(2*hx, 2*hy) >= 36 {
		iconPx = min(2*hx, 2*hy) * 0.44
	}
	if g.Pressed {
		iconPx *= 0.95
	}
	iconBold := g.Variant == ButtonSolid || g.Role != RoleDefault

	shadeMorphFramebuffer(fb, alphaOut, canvas, func(fx, fy float64, out *morphLayer) {
		d := sdRoundedBox(fx, fy, cx, cy, hx, hy, rad)
		cov := clamp01(0.5 - d)

		// Subtle drop shadow for elevated/shadowed circles & solid hover glow.
		if cov < 1.0 && (g.Shadow || (g.Variant == ButtonSolid && g.Hovered)) {
			dShd := sdRoundedBox(fx, fy-1.4, cx, cy, hx, hy, rad)
			if g.Variant == ButtonSolid && g.Hovered {
				if gw := gaussianShadowWeight(d, 3.0) * 0.24; gw > 0.004 {
					out.over(fill, gw)
				}
			} else if sw := gaussianShadowWeight(dShd, 2.2) * shdAlpha; sw > 0.004 {
				out.over(shdCol, sw)
			}
		}

		// Button body fill.
		if cov > 0 && fillA > 0 {
			out.over(fill, cov*fillA)
		}

		// Crisp 1px inner border rim (e.g. 28x28 corner theme chip).
		if cov > 0 && rimA > 0 {
			rimBand := clamp01(0.5-d) - clamp01(0.5-(d+1.0))
			if rimBand > 0 {
				out.over(rim, rimBand*rimA)
			}
		}

		// Keyboard focus ring (ONLY when Focused — never present in resting state).
		if g.Focused {
			// Use an offset ring (ring-offset) when room permits (e.g. 50x60),
			// and a crisp flush ring on tight 28x28 / 20x20 boxes so it never clips.
			var ringBand float64
			if minDim-2*hx >= 5.5 {
				ringBand = clamp01(0.5-(d-2.8)) - clamp01(0.5-(d-1.3))
			} else {
				ringBand = clamp01(0.5-(d-0.8)) - clamp01(0.5-(d+1.2))
			}
			if ringBand > 0 {
				out.over(focusCol, ringBand*0.92)
			}
		}

		// Vector icon glyph centered inside the button.
		if g.Icon != IconNone {
			if ic := evalIconCoverage(g.Icon, fx, fy, cx, cy, iconPx, iconBold); ic > 0 {
				out.over(ink, ic)
			}
		}
	})
}

func (g iconButtonGraphic) paintCells(buf *Buffer, r Rect, th *Theme) {
	if buf == nil || r.Empty() {
		return
	}
	clip := buf.clipRect()
	fillCol, fillA, inkCol, _, _ := g.colors(th)
	accent := th.accentOr(g.Role, th.Primary)
	glyph := g.Icon.TextGlyph()
	var attrs TextAttr
	if g.Variant == ButtonSolid || g.Focused || g.Hovered || g.Pressed || g.Role != RoleDefault {
		attrs = AttrBold
	}

	outerAt := func(x, y int) Color { return buf.bgOr(x, y, th.BG) }

	// Large circular/square icon button (e.g. 5x3 = 40x40 tactile button in text mode).
	if r.W >= 5 && r.H >= 3 && g.Variant != ButtonText {
		mx := r.X + r.W/2
		my := r.Y + r.H/2
		// Keep full 40x40 silhouette across resting, hover, focus, and pressed (no pancake collapse).
		// On keyboard focus, add a subtle accent outer halo around the 4 border sides.
		haloBG := func(x, y int) Color {
			outer := outerAt(x, y)
			if !g.Focused {
				return outer
			}
			mixAmt := 0.28
			if th.Mode == ModeLight {
				mixAmt = 0.20
			}
			return Mix(outer, accent, mixAmt)
		}
		for dx := -2; dx <= 2; dx++ {
			x := mx + dx
			if clip.Contains(x, my-1) {
				ch := '▄'
				if dx == -2 {
					ch = '▗'
				} else if dx == 2 {
					ch = '▖'
				}
				buf.setCell(x, my-1, Cell{Rune: ch, Width: 1, FG: fillCol, BG: haloBG(x, my-1)})
			}
			if clip.Contains(x, my+1) {
				ch := '▀'
				if dx == -2 {
					ch = '▝'
				} else if dx == 2 {
					ch = '▘'
				}
				buf.setCell(x, my+1, Cell{Rune: ch, Width: 1, FG: fillCol, BG: haloBG(x, my+1)})
			}
		}
		if clip.Contains(mx-2, my) {
			buf.setCell(mx-2, my, Cell{Rune: '▐', Width: 1, FG: fillCol, BG: haloBG(mx-2, my)})
		}
		if clip.Contains(mx+2, my) {
			buf.setCell(mx+2, my, Cell{Rune: '▌', Width: 1, FG: fillCol, BG: haloBG(mx+2, my)})
		}
		for dx := -1; dx <= 1; dx++ {
			x := mx + dx
			if !clip.Contains(x, my) {
				continue
			}
			ch := ' '
			if dx == 0 {
				ch = glyph
			}
			buf.setCell(x, my, Cell{Rune: ch, Width: 1, FG: inkCol, BG: fillCol, Attrs: attrs})
		}
		return
	}

	// Compact icon button (2x1, 2x2, 3x2, or 3x3 corner chip / inline reset).
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	if r.H == 2 && g.Variant != ButtonText {
		cy = r.Y
	}
	if !clip.Contains(cx, cy) {
		return
	}
	outer := outerAt(cx, cy)
	bg := outer
	if fillA > 0 {
		bg = fillCol.Alpha(fillA).BlendOver(outer)
	}
	if g.Focused {
		bg = Mix(bg, accent, 0.24)
		inkCol = accent
		if g.Variant == ButtonSolid {
			inkCol = contrastInk(bg)
		}
	}
	if g.Variant != ButtonText && r.W >= 3 {
		if clip.Contains(cx-1, cy) {
			buf.setCell(cx-1, cy, Cell{Rune: '▐', Width: 1, FG: bg, BG: outerAt(cx-1, cy)})
		}
		if clip.Contains(cx+1, cy) {
			buf.setCell(cx+1, cy, Cell{Rune: '▌', Width: 1, FG: bg, BG: outerAt(cx+1, cy)})
		}
		buf.setCell(cx, cy, Cell{Rune: glyph, Width: 1, FG: inkCol, BG: bg, Attrs: attrs})
		return
	}
	buf.setCell(cx, cy, Cell{Rune: glyph, Width: 1, FG: inkCol, BG: bg, Attrs: attrs})
}

// --- Resolution-independent Vector SDF Icon Primitives ---

func sdSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	denom := bax*bax + bay*bay
	if denom < 1e-9 {
		return math.Hypot(pax, pay)
	}
	h := clamp01((pax*bax + pay*bay) / denom)
	return math.Hypot(pax-bax*h, pay-bay*h)
}

// sdArc evaluates the Euclidean distance from (px,py) to a circular arc of radius r
// centered at (0,0) spanning angles [a0, a1] in radians (with a0 <= a1).
func sdArc(px, py, r, a0, a1 float64) float64 {
	ang := math.Atan2(py, px)
	for ang < a0 {
		ang += 2 * math.Pi
	}
	if ang <= a1 {
		return math.Abs(math.Hypot(px, py) - r)
	}
	d0 := math.Hypot(px-r*math.Cos(a0), py-r*math.Sin(a0))
	d1 := math.Hypot(px-r*math.Cos(a1), py-r*math.Sin(a1))
	return min(d0, d1)
}

// evalIconCoverage evaluates anti-aliased pixel coverage in [0, 1] for icon name
// centered at (cx, cy) with logical bounding box size sz (mapped to a 16x16 vector grid).
func evalIconCoverage(name IconName, px, py, cx, cy, sz float64, bold bool) float64 {
	if sz <= 1 || name == IconNone {
		return 0
	}
	inv := 16.0 / sz
	u := (px - cx) * inv
	v := (py - cy) * inv
	// Early out outside 16x16 icon bounds (+margin).
	if math.Abs(u) > 9.5 || math.Abs(v) > 9.5 {
		return 0
	}

	sw := 0.85 // half stroke in 16x16 units (1.7 stroke width)
	if bold {
		sw = 1.02
	}

	var d float64
	switch name {
	case IconMinus:
		d = sdSegment(u, v, -4.5, 0, 4.5, 0) - sw
	case IconPlus:
		d = min(sdSegment(u, v, -4.5, 0, 4.5, 0), sdSegment(u, v, 0, -4.5, 0, 4.5)) - sw
	case IconReset:
		// Crisp SVG-matched counter-clockwise circular arrow (open chevron at 10 o'clock).
		stroke := 0.72
		if bold {
			stroke = 0.85
		}
		dArc := sdArc(u, v, 4.5, -2.356, math.Pi)
		dTail := sdSegment(u, v, -3.18, -3.18, -4.9, -1.6)
		dHeadV := sdSegment(u, v, -4.9, -4.8, -4.9, -1.6)
		dHeadH := sdSegment(u, v, -4.9, -1.6, -1.7, -1.6)
		d = min(min(dArc, dTail), min(dHeadV, dHeadH)) - stroke
	case IconTheme:
		// Crisp SVG-matched circle r=5 stroke + solid right half-disk.
		r := math.Hypot(u, v)
		dRing := math.Abs(r-5.0) - 0.72
		dHalf := max(r-5.0, -u)
		d = min(dRing, dHalf)
	case IconClose:
		d = min(sdSegment(u, v, -4.0, -4.0, 4.0, 4.0), sdSegment(u, v, -4.0, 4.0, 4.0, -4.0)) - sw
	case IconCheck:
		d = min(sdSegment(u, v, -4.6, 0.4, -1.4, 3.6), sdSegment(u, v, -1.4, 3.6, 4.8, -3.4)) - sw
	case IconSearch:
		dLens := math.Abs(math.Hypot(u+1.2, v+1.2)-3.8) - sw
		dHandle := sdSegment(u, v, 1.5, 1.5, 5.2, 5.2) - sw
		d = min(dLens, dHandle)
	case IconPlay:
		// Filled equilateral right-pointing triangle with slightly softened vertices.
		// Vertices: (-3.2, -4.5), (-3.2, 4.5), (4.6, 0)
		d1 := -u - 3.2
		d2 := (4.5*u + 7.8*v - 20.7) / math.Hypot(4.5, 7.8)
		d3 := (4.5*u - 7.8*v - 20.7) / math.Hypot(4.5, 7.8)
		d = max(d1, max(d2, d3)) - 0.55
	case IconPause:
		dL := sdSegment(u, v, -2.5, -4.2, -2.5, 4.2) - 1.25
		dR := sdSegment(u, v, 2.5, -4.2, 2.5, 4.2) - 1.25
		d = min(dL, dR)
	case IconChevronLeft:
		d = min(sdSegment(u, v, 2.2, -4.2, -2.2, 0), sdSegment(u, v, -2.2, 0, 2.2, 4.2)) - sw
	case IconChevronRight:
		d = min(sdSegment(u, v, -2.2, -4.2, 2.2, 0), sdSegment(u, v, 2.2, 0, -2.2, 4.2)) - sw
	case IconChevronUp:
		d = min(sdSegment(u, v, -4.2, 2.2, 0, -2.2), sdSegment(u, v, 0, -2.2, 4.2, 2.2)) - sw
	case IconChevronDown:
		d = min(sdSegment(u, v, -4.2, -2.2, 0, 2.2), sdSegment(u, v, 0, 2.2, 4.2, -2.2)) - sw
	default:
		return 0
	}

	// Convert SDF distance back into pixel units for exact 1px anti-aliasing.
	dPx := d * (sz / 16.0)
	return clamp01(0.5 - dPx)
}
