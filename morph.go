package matrix

import (
	"hash/maphash"
	"math"
	"sync"
	"time"
)

// Canonical Neo elevation bounds and defaults.
const (
	MinElevation        = -5
	MaxElevation        = 5
	MinShallowElevation = -3
	MaxShallowElevation = 3
	DefaultElevation    = 3
)

// coerceElevation clamps elevation v into [minV, maxV] (defaulting to [-5, +5] if bounds are zero).
func coerceElevation(v, minV, maxV int) int {
	if minV == 0 && maxV == 0 {
		minV, maxV = MinElevation, MaxElevation
	}
	if minV > maxV {
		minV, maxV = maxV, minV
	}
	return clamp(v, minV, maxV)
}

// resolveElevation computes the effective elevation given base, hover delta, active override,
// and live hovered / active states, clamped to [-5, +5].
func resolveElevation(base, hoverDelta, active int, hovered, activeState bool) int {
	eff := coerceElevation(base, MinElevation, MaxElevation)
	if activeState && active != 0 {
		return coerceElevation(active, MinElevation, MaxElevation)
	}
	if hovered && hoverDelta != 0 {
		eff = coerceElevation(eff+hoverDelta, MinElevation, MaxElevation)
	}
	return eff
}

var slateInk = Hex("#0F172A")

// surfaceProps holds the comparable morphonic material/state properties shared by
// [morphVisual] and [surfaceVisualKey].
type surfaceProps struct {
	Elevation  int
	Pressed    bool
	Convex     bool
	Glass      bool
	Filled     bool
	Opaque     bool
	Tinted     bool
	Borderless bool
	Shadow     bool
	Rounded    Radius
	Role       ColorRole
	Hovered    bool
	Focused    bool
	Active     bool
	Skeleton   bool
	CustomBG   Color
	AsymRight  bool
}

// morphVisual captures the resolved morphonic surface parameters for painting and caching.
type morphVisual struct {
	surfaceProps
	PulsePhase   float64
	Wave         float64
	WaveElev     int
	WaveCoalesce bool
	Floats       bool
	RenderMode   SurfaceRenderMode
	CustomFG     Color
	Tween        surfaceTweenFrom
	TweenT       float64
}

func morphVisualFromStyle(s Style, th *Theme) morphVisual {
	return morphVisual{
		surfaceProps: surfaceProps{
			Elevation:  coerceElevation(s.SurfaceElevation, MinElevation, MaxElevation),
			Pressed:    s.SurfacePressed,
			Convex:     s.SurfaceConvex,
			Glass:      s.SurfaceGlass,
			Filled:     s.SurfaceFilled,
			Opaque:     s.SurfaceOpaque,
			Tinted:     s.SurfaceTinted,
			Borderless: s.SurfaceBorderless,
			Shadow:     s.SurfaceShadow,
			Rounded:    s.SurfaceRadius,
			Role:       s.SurfaceRole,
			Hovered:    s.SurfaceHovered,
			Focused:    s.SurfaceFocused,
			Active:     s.SurfaceActive,
			Skeleton:   s.SurfaceSkeleton,
			CustomBG:   s.BG,
		},
		PulsePhase:   s.surfacePulsePhase,
		Wave:         s.surfaceWave,
		WaveElev:     s.surfaceWaveElev,
		WaveCoalesce: s.surfaceWaveCoalesce,
		Floats:       s.surfaceFloats,
		RenderMode:   th.RenderMode,
		CustomFG:     s.FG,
		Tween:        s.surfaceTween,
		TweenT:       s.surfaceTweenT,
	}
}

func (v morphVisual) fromVisual() (morphVisual, bool) {
	if !v.Tween.Set || v.TweenT <= 0 || v.TweenT >= 1 {
		return morphVisual{}, false
	}
	cp := v
	cp.Elevation = coerceElevation(v.Tween.Elevation, MinElevation, MaxElevation)
	cp.Pressed = v.Tween.Pressed
	cp.Hovered = v.Tween.Hovered
	cp.Focused = v.Tween.Focused
	cp.Active = v.Tween.Active
	cp.Tween = surfaceTweenFrom{}
	cp.TweenT = 0
	return cp, true
}

const (
	surfaceTweenInterval  = 50 * time.Millisecond
	surfaceTweenSteps     = 5
	surfaceTweenStepsFast = 3
)

type surfaceTween struct {
	init        bool
	from, to    surfaceTweenFrom
	step, steps int
	lastTick    int
}

func surfaceTweenEase(t float64) float64 { return cubicBezierEase(t, 0, 0, 0.58, 1) }

func (st *surfaceTween) advance(target surfaceTweenFrom, tick int, animate bool) (surfaceTweenFrom, float64, bool) {
	target.Set = true
	if !st.init || !animate {
		*st = surfaceTween{init: true, to: target, lastTick: tick}
		return surfaceTweenFrom{}, 0, false
	}
	if tick != st.lastTick {
		st.step = min(st.steps, st.step+max(0, tick-st.lastTick))
		st.lastTick = tick
	}
	if st.to != target {
		steps := surfaceTweenSteps
		if target.Active {
			steps = surfaceTweenStepsFast
		}
		running := st.step < st.steps
		switch {
		case running && st.from == target:
			st.from, st.step = st.to, st.steps-st.step
		case running && st.step*2 < st.steps:
			st.step, st.steps = 1, steps
		default:
			st.from, st.step, st.steps = st.to, 1, steps
		}
	}
	st.to = target
	if st.step >= st.steps {
		return surfaceTweenFrom{}, 0, false
	}
	return st.from, float64(st.step) / float64(st.steps), true
}

func cubicBezierEase(t, x1, y1, x2, y2 float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	lo, hi := 0.0, 1.0
	for range 24 {
		m := 0.5 * (lo + hi)
		x := 3*(1-m)*(1-m)*m*x1 + 3*(1-m)*m*m*x2 + m*m*m
		if x < t {
			lo = m
		} else {
			hi = m
		}
	}
	m := 0.5 * (lo + hi)
	return 3*(1-m)*(1-m)*m*y1 + 3*(1-m)*m*m*y2 + m*m*m
}

func skeletonPulseOpacity(phase float64) float64 {
	p := phase - math.Floor(phase)
	const step = 0.5
	switch {
	case p <= 0 || p >= 0.8:
		return 1
	case p < 0.4:
		return 1 - step*cubicBezierEase(p/0.4, 0.4, 0, 0.6, 1)
	default:
		return 1 - step + step*cubicBezierEase((p-0.4)/0.4, 0.4, 0, 0.6, 1)
	}
}

func surfaceHasRelief(cfg morphVisual) bool {
	return hasRelief(cfg.Elevation, cfg.Tween)
}

func surfaceHasRecess(cfg morphVisual) bool {
	return cfg.Elevation < 0 || (cfg.Tween.Set && cfg.Tween.Elevation < 0)
}

func surfaceIsPlain(vis morphVisual) bool {
	return !vis.Filled && !vis.Tinted && !vis.Glass && !vis.Skeleton && !vis.Opaque && !vis.CustomBG.IsSet()
}

func surfaceInteriorBG(vis morphVisual, th *Theme) Color {
	if vis.CustomBG.IsSet() {
		return vis.CustomBG
	}
	if vis.Skeleton {
		sk := th.Skeleton
		if vis.Glass {
			sk = th.GlassSkeleton
		}
		return sk.Alpha(sk.floatAlpha() * skeletonPulseOpacity(vis.PulsePhase)).BlendOver(th.BG)
	}
	accent := th.RoleColor(vis.Role)
	pressed := vis.Active || vis.Pressed
	if vis.Filled {
		if pressed {
			return Mix(accent, th.BG, .13)
		}
		if vis.Hovered {
			return Mix(accent, th.FG, .16)
		}
		return accent
	}
	if vis.Glass {
		glass := th.GlassBG
		if vis.Hovered {
			glass = th.GlassBGHover
		}
		if vis.Tinted {
			a := th.GlassBGTinted.floatAlpha()
			if vis.Hovered {
				a = th.GlassBGTintedHover.floatAlpha()
			}
			glass = accent.Alpha(a)
		}
		if vis.Elevation < 0 {
			return th.ShadowDark.Alpha(.45)
		}
		return glass
	}
	bg := th.BG
	switch {
	case vis.Elevation < 0:
		bg = Mix(th.BGInset, th.ShadowDark, .14*float64(-vis.Elevation))
	case vis.Elevation > 0:
		bg = Mix(bg, th.ShadowLight, .10*float64(vis.Elevation))
	}
	if vis.Hovered && !vis.Focused && !pressed {
		// The hovered surface keeps the lightness its elevation gives or takes.
		groundL, _, _, _ := th.BG.ToOKLCH()
		restL, _, _, _ := bg.ToOKLCH()
		bg = th.hoverBG(vis.Role, vis.Tinted).DeltaL(restL - groundL)
	}
	if vis.Role == RoleDefault {
		accent = th.Primary
	}
	if vis.Tinted {
		bg = Mix(bg, accent, .12)
	}
	if pressed || vis.Focused {
		return Mix(bg, accent, .13)
	}
	return bg
}

// Select ink using the luminance of the actual fill, including custom colors.
func contrastInk(bg Color) Color {
	if bg.Luminance() > .179 {
		return NeoBlack
	}
	return NeoWhite
}

func surfaceTextColor(vis morphVisual, th *Theme) Color {
	if vis.CustomFG.IsSet() {
		return vis.CustomFG
	}
	if vis.Skeleton {
		return surfaceInteriorBG(vis, th)
	}
	if vis.Filled {
		return contrastInk(surfaceInteriorBG(vis, th))
	}
	var col Color
	switch {
	case vis.Role != RoleDefault:
		col = th.RoleColor(vis.Role)
	case vis.Hovered && vis.Active:
		col = th.FGHoverActive
	case vis.Hovered:
		col = th.FGHover
	case vis.Active:
		col = th.FGActive
	default:
		col = th.FG
	}
	return readableInk(col, surfaceInteriorBG(vis, th).BlendOver(th.BG))
}

// readableInk returns ink as the color of text on the opaque bg: where it has less than 4.5:1 contrast
// there, with as much black or white in it as it takes.
func readableInk(ink, bg Color) Color {
	out := ink
	for a := .38; a < 1.06 && contrastRatio(out.BlendOver(bg), bg) < 4.5; a += .06 {
		out = Mix(ink, contrastInk(bg), min(a, 1))
	}
	return out
}

// insetLineInk returns ink as the color of a [borderInset] on the opaque bg. Terminals such as VS Code raise the
// contrast of text to 4.5:1, corners included, but not that of the straight lines between them. So the ink
// has that much from the start, for all of the frame to stay in one color.
func insetLineInk(ink, bg Color) Color {
	out := ink
	for a := .04; a < 1.02 && contrastRatio(out, bg) < 4.6; a += .04 {
		out = Mix(ink, contrastInk(bg), min(a, 1))
	}
	return out
}

// roleInk returns the accent of role as the color of text in the [Surface] around c.
func roleInk(c *Ctx, th *Theme, role ColorRole) Color {
	var around morphVisual
	around.Elevation = Use(c, surfaceDepthContext)
	return readableInk(th.accentOr(role, th.Primary), surfaceInteriorBG(around, th))
}

type morphLighting struct {
	bodyOK, lightPeak, darkPeak Color
	lx, ly                      float64
}

func lightDirVec(src LightSource) (lx, ly float64) {
	switch src {
	case LightTopRight:
		return 1, -1
	case LightBottomRight:
		return 1, 1
	case LightBottomLeft:
		return -1, 1
	default:
		return -1, -1
	}
}

func resolveMorphLighting(elev int, bgOK Color, th *Theme, src LightSource) morphLighting {
	absE := absInt(elev)
	elevNorm := float64(absE) / float64(MaxElevation)
	lx, ly := lightDirVec(src)

	var lightPeak, darkPeak Color
	if th.Mode == ModeDark {
		lightPeak = th.ShadowLight.DeltaL(0.035 + 0.055*elevNorm)
		darkPeak = th.ShadowDark.DeltaL(-0.045 - 0.055*elevNorm)
	} else {
		lightPeak = th.ShadowLight.DeltaL(0.025 + 0.035*elevNorm)
		darkPeak = th.ShadowDark.DeltaL(-0.040 - 0.065*elevNorm)
		dl, dc, _, _ := darkPeak.ToOKLCH()
		_, bgC, bgH, _ := th.BG.ToOKLCH()
		if dc < bgC+0.004 {
			darkPeak = OKLCHA(dl, bgC+0.004, bgH, 1.0)
		}
	}

	return morphLighting{bodyOK: bgOK, lightPeak: lightPeak, darkPeak: darkPeak, lx: lx, ly: ly}
}

func isCompactCapsule(rect, body Rect) bool {
	return body.H == 3 && body.X == rect.X && body.W >= 3
}

func sdRoundedBox(px, py, cx, cy, hx, hy, r float64) float64 {
	return sdCorner(math.Abs(px-cx)-(hx-r), math.Abs(py-cy)-(hy-r), r)
}

// sdCorner is the distance to a corner of radius r from a point qx and qy beyond its center.
func sdCorner(qx, qy, r float64) float64 {
	return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r
}

func sdRoundedBoxNormal(px, py, cx, cy, hx, hy, r float64) (nx, ny float64) {
	const eps = 0.25
	dx := sdRoundedBox(px+eps, py, cx, cy, hx, hy, r) - sdRoundedBox(px-eps, py, cx, cy, hx, hy, r)
	dy := sdRoundedBox(px, py+eps, cx, cy, hx, hy, r) - sdRoundedBox(px, py-eps, cx, cy, hx, hy, r)
	l := math.Hypot(dx, dy)
	if l < 1e-6 {
		return 0, 0
	}
	return dx / l, dy / l
}

// gaussianShadowWeight evaluates closed-form Gaussian falloff in [0, 1] via a <1e-7 rational erfc polynomial.
func gaussianShadowWeight(d, sigma float64) float64 {
	if sigma <= 0.001 {
		if d <= 0 {
			return 1
		}
		return 0
	}
	x := d / (sigma * math.Sqrt2)
	if x >= 2.8 {
		return 0
	}
	if x <= -2.8 {
		return 1
	}
	ax := math.Abs(x)
	t := 1.0 / (1.0 + 0.3275911*ax)
	poly := t * (0.254829592 + t*(-0.284496736+t*(1.421413741+t*(-1.453152027+t*1.061405429))))
	halfErfc := 0.5 * poly * math.Exp(-ax*ax)
	if x < 0 {
		return 1.0 - halfErfc
	}
	return halfErfc
}

func smoothstep01(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func radiusPixels(r Radius, minDim, cellH float64) float64 {
	scale := cellH / 16.0
	var px float64
	switch r {
	case RadiusNone:
		px = 0
	case RadiusSM:
		px = 6.0 * scale
	case RadiusLG:
		px = 16.0 * scale
	case RadiusXL:
		px = 19.2 * scale
	case RadiusPill:
		px = 32.0 * scale
	default: // RadiusMD
		px = 10.0 * scale
	}
	return min(px, max(1.0, minDim*0.49))
}

var (
	refRaisedShadow = [MaxElevation + 1][4]float64{
		{},
		{1.28, 3.2, 1.28, 1.6},
		{1.6, 4.8, 1.6, 3.2},
		{4.8, 4.8, 3.2, 3.2},
		{8.0, 9.6, 5.6, 6.4},
		{11.2, 11.2, 8.8, 11.2},
	}
	refGlassRaisedShadow = [MaxElevation + 1][2]float64{
		{},
		{1.28, 6.4},
		{1.6, 6.4},
		{4.8, 8.0},
		{8.0, 9.6},
		{12.8, 11.2},
	}
)

const (
	refGlassNearOffset = 0.32
	refConvexSpread    = 1.6
)

type shadowLayer struct {
	off, sigma, spread float64
	r, g, b, a         float64
}

type morphShadows [4]shadowLayer

func resolveMorphShadows(elev int, pressed, convex, glass, topLeft bool, th *Theme, scale, cellW, cellH float64) morphShadows {
	var s morphShadows
	absE := min(absInt(elev), MaxElevation)
	if absE == 0 {
		return s
	}
	set := func(slot int, off, blur, spread float64, c Color) {
		r, g, b, a := c.toSRGB()
		s[slot] = shadowLayer{off: off * scale, sigma: blur * 0.5 * scale, spread: spread * scale, r: r, g: g, b: b, a: a}
	}
	light, dark := th.ShadowLight, th.ShadowDark
	if glass {
		light, dark = th.GlassShadowLight, th.GlassShadowDark
	}
	raisedOuter := func() {
		if glass {
			gr := refGlassRaisedShadow[absE]
			set(0, refGlassNearOffset, gr[1], 0, dark)
			set(1, gr[0], gr[1], 0, dark)
			return
		}
		rr := refRaisedShadow[absE]
		set(0, rr[2], rr[3], 0, light)
		set(1, rr[0], rr[1], 0, dark)
	}
	switch {
	case elev > 0 && convex:
		rr := refRaisedShadow[absE]
		spread := 0.0
		if topLeft && !glass {
			spread = refConvexSpread
		}
		set(2, rr[2], rr[3], spread, dark)
		set(3, rr[0], rr[1], spread, light)
	case elev > 0:
		raisedOuter()
	default:
		depth := float64(absE-1) / float64(MaxElevation-1)
		lip, well := light, dark
		if !glass {
			if th.Mode == ModeDark {
				lip = lip.DeltaL(0.09 * depth)
				well = well.DeltaL(-0.10 * depth)
			} else {
				well = well.DeltaL(-0.105 * depth)
			}
		}
		sigma := min(cellW*0.24, cellH*0.14)
		amp := 0.84 + 0.14*float64(absE)/float64(MaxElevation)
		setInset := func(slot int, c Color, a float64) {
			r, g, b, ca := c.toSRGB()
			s[slot] = shadowLayer{off: sigma * 1.15, sigma: sigma, r: r, g: g, b: b, a: ca * a}
		}
		setInset(2, lip, amp*0.88)
		setInset(3, well, amp)
		if pressed {
			raisedOuter()
		}
	}
	return s
}

type morphPixelGeometry struct {
	pixW, pixH       float64
	cx, cy           float64
	hx, hy           float64
	radius           float64
	scale            float64
	cw, ch           float64
	padX, padY       float64
	innerX0, innerX1 float64
	innerY0, innerY1 float64
	inRoom           float64
	borderW          float64
	alpha            bool
}

func surfaceWidenSides(cfg morphVisual, rect, body Rect, cellW int, proto GraphicsMode) bool {
	halo := body.X - rect.X
	return proto == GraphicsKitty && cfg.Opaque && cfg.CustomBG.IsSet() && cfg.Shadow &&
		halo >= 1 && rect.W >= 2*(halo+2)+1 && rect.W*cellW >= 120
}

func computeMorphPixelGeometry(rect, body Rect, cfg morphVisual, cellW, cellH int, proto GraphicsMode) morphPixelGeometry {
	fcw, fch := float64(cellW), float64(cellH)
	pixW, pixH := float64(rect.W)*fcw, float64(rect.H)*fch
	halo := body.X - rect.X
	ringX := float64(halo+1) * fcw
	ringY := float64(halo+1) * fch

	tucked := proto == GraphicsKitty && cfg.Elevation < 0 && !cfg.Pressed && cfg.Wave == 0 && surfaceIsPlain(cfg)
	if f, ok := cfg.fromVisual(); ok && f.Elevation > 0 {
		tucked = false
	}

	g := morphPixelGeometry{
		pixW:    pixW,
		pixH:    pixH,
		cx:      pixW * 0.5,
		cy:      pixH * 0.5,
		scale:   fch / 16.0,
		cw:      fcw,
		ch:      fch,
		innerX0: ringX,
		innerX1: pixW - ringX,
		innerY0: ringY,
		innerY1: pixH - ringY,
		alpha:   proto == GraphicsKitty,
	}
	g.borderW = max(1.0, math.Round(g.scale))

	var bw, bh float64
	if isCompactCapsule(rect, body) {
		g.padX = math.Round(fcw * 0.25)
		g.padY = math.Round(fch * 0.54)
		if tucked {
			g.padX = math.Round(fcw * 0.30)
			g.padY = math.Round(fch * 0.58)
		}
		bw = max(4.0, pixW-2*g.padX)
		bh = max(4.0, pixH-2*g.padY)
	} else {
		g.padX = math.Round((float64(halo) + 0.5) * fcw)
		g.padY = math.Round((float64(halo) + 0.5) * fch)
		// Elevated Opaque+CustomBG cards inset horizontally to ringX so even-width
		// centered cards hit exact target dimensions (e.g. 36 cols -> 320px) with
		// drop-shadow room and zero corner clipping (paintNativePixelPerimeter widens side strips).
		if surfaceWidenSides(cfg, rect, body, cellW, proto) {
			g.padX = ringX
		}
		if g.padX*2 >= pixW-2 {
			g.padX = max(0, math.Floor((pixW-2)*0.25))
		}
		if g.padY*2 >= pixH-2 {
			g.padY = max(0, math.Floor((pixH-2)*0.25))
		}
		bw = pixW - 2*g.padX
		bh = pixH - 2*g.padY
	}
	g.hx = bw * 0.5
	g.hy = bh * 0.5
	g.radius = radiusPixels(cfg.Rounded, min(bw, bh), fch)
	g.inRoom = max(1.0, min(ringX-g.padX, ringY-g.padY))
	return g
}

const (
	rimNone uint8 = iota
	rimAll
	rimLit
)

type morphColorTable struct {
	bR, bG, bB, bodyA              float64
	lx, ly                         float64
	layers                         morphShadows
	vx, vy, tw                     [2]float64 // For the inner shadows, layers 2 and 3.
	hasOuter, hasInner             bool
	outer                          [2]fittedShadow
	nWaves                         int
	waveHX, waveHY, waveR          [2]float64
	wave                           [2][2]fittedShadow
	rimMode                        uint8
	rimR, rimG, rimB, rimA         float64
	focusR, focusG, focusB, focusA float64
	maxReach                       float64
}

func newMorphColorTable(cfg morphVisual, bgOK Color, th *Theme, g *morphPixelGeometry) morphColorTable {
	bR, bG, bB, bodyA := premultipliedSRGB(bgOK)
	lx, ly := lightDirVec(th.Light)
	ct := morphColorTable{bR: bR, bG: bG, bB: bB, bodyA: bodyA, lx: lx, ly: ly}

	topLeft := lx < 0 && ly < 0
	ct.layers = surfaceShadows(cfg, topLeft, th, g.scale, g.cw, g.ch)
	canvasR, canvasG, canvasB, _ := th.BG.toSRGB()
	canvas := [3]float64{canvasR, canvasG, canvasB}
	outerStrength := stackedShadowStrength(ct.layers[0], ct.layers[1], canvas)
	for i := range ct.layers {
		l := &ct.layers[i]
		if l.a <= 0 {
			continue
		}
		dir := 1.0
		if i%2 == 0 {
			dir = -1.0
		}
		if i < 2 {
			ct.hasOuter = true
			ct.outer[i] = fitShadow(*l, g.hx, g.hy, g.radius, l.off, l.sigma, dir, lx, ly, g.padX, g.padY, outerStrength[i], shadowEdgeLevels, shadowNearEdgeLevels, shadowSoftSigma*g.scale)
		} else {
			ct.hasInner = true
			ct.vx[i-2] = -lx * l.off * dir
			ct.vy[i-2] = -ly * l.off * dir
			ct.tw[i-2] = clamp(1.7*l.sigma, 1.5, g.inRoom)
		}
		ct.maxReach = max(ct.maxReach, l.off+3.2*l.sigma+l.spread)
	}

	if cfg.Wave > 0 && !cfg.Skeleton {
		restElev := cfg.WaveElev
		if restElev == 0 {
			restElev = cfg.Elevation
		}
		if restElev > 0 {
			rest := resolveMorphShadows(restElev, false, false, cfg.Glass, topLeft, th, g.scale, g.cw, g.ch)
			phase := quantizeWave(cfg.Wave)
			var grows, alphas [2]float64
			alphaSum := 0.0
			for k := range 2 {
				p := phase + 0.5*float64(k)
				p -= math.Floor(p)
				grow, alpha := wavePulse(p)
				if cfg.WaveCoalesce {
					grow, alpha = waveCoalesce(p)
				}
				if alpha <= 0.004 {
					continue
				}
				grows[ct.nWaves], alphas[ct.nWaves] = grow, alpha
				alphaSum += alpha
				ct.nWaves++
			}
			travelX := max(0, g.padX-waveEdgeClearPx)
			travelY := max(0, g.padY-waveEdgeClearPx)
			strength := stackedShadowStrength(rest[0], rest[1], canvas)
			for k := range ct.nWaves {
				gx, gy := grows[k]*travelX, grows[k]*travelY
				ct.waveHX[k], ct.waveHY[k] = g.hx+gx, g.hy+gy
				ct.waveR[k] = g.radius + min(gx, gy)
				sc := 1 + grows[k]
				for i := range 2 {
					l := rest[i]
					if l.a <= 0 {
						continue
					}
					dir := 1.0
					if i == 0 {
						dir = -1.0
					}
					f := fitShadow(l, ct.waveHX[k], ct.waveHY[k], ct.waveR[k], l.off*sc, l.sigma*sc, dir, lx, ly, g.padX-gx, g.padY-gy, strength[i]*alphaSum, waveEdgeLevels, waveNearEdgeLevels, shadowSoftSigma*g.scale)
					f.a *= alphas[k]
					ct.wave[k][i] = f
					ct.hasOuter = true
				}
			}
			if ct.nWaves > 0 {
				ct.maxReach = max(ct.maxReach, max(travelX, travelY)+2*(rest[1].off+3.2*rest[1].sigma))
			}
		}
	}

	mode, rim := resolveSurfaceRim(cfg, th)
	focus := Transparent
	if cfg.Focused && !cfg.Skeleton {
		focus = th.BorderFocused
	}
	if from, ok := cfg.fromVisual(); ok {
		e := surfaceTweenEase(cfg.TweenT)
		fromMode, fromRim := resolveSurfaceRim(from, th)
		switch {
		case fromMode == mode:
			rim = Mix(fromRim, rim, e)
		case mode == rimNone:
			mode, rim = fromMode, fromRim.Alpha(fromRim.floatAlpha()*(1-e))
		default:
			rim = rim.Alpha(rim.floatAlpha() * e)
		}
		if from.Focused != cfg.Focused {
			if cfg.Focused {
				focus = focus.Alpha(focus.floatAlpha() * e)
			} else {
				focus = th.BorderFocused.Alpha(th.BorderFocused.floatAlpha() * (1 - e))
			}
		}
	}
	if mode != rimNone && rim.A > 0 {
		ct.rimMode = mode
		ct.rimR, ct.rimG, ct.rimB, ct.rimA = premultipliedSRGB(rim)
	}
	if focus.A > 0 {
		ct.focusR, ct.focusG, ct.focusB, ct.focusA = premultipliedSRGB(focus)
	}
	return ct
}

func resolveSurfaceRim(cfg morphVisual, th *Theme) (uint8, Color) {
	if cfg.Borderless || cfg.Skeleton {
		return rimNone, Transparent
	}
	if cfg.Focused {
		return rimAll, th.BorderFocused
	}
	switch {
	case cfg.Glass && cfg.Elevation == 0:
		if cfg.Hovered {
			return rimAll, th.GlassBorderFlatHighlight
		}
		return rimAll, th.GlassBorderFlat
	case cfg.Glass && cfg.Elevation > 0 && !cfg.Convex:
		return rimLit, th.GlassBorder
	case cfg.Opaque && cfg.CustomBG.IsSet() && cfg.Elevation > 0 && !cfg.Convex:
		if th.Mode == ModeDark {
			return rimAll, NeoWhite.Alpha(0.065)
		}
		return rimAll, slateInk.Alpha(0.075)
	case cfg.Opaque && cfg.Elevation > 0 && !cfg.Convex:
		return rimLit, th.ShadowLight
	case cfg.Elevation == 0 || (cfg.Elevation > 0 && !cfg.Shadow && !cfg.Convex && !cfg.Filled):
		cur := th.FG
		if cfg.Role != RoleDefault && !cfg.Filled {
			cur = th.RoleColor(cfg.Role)
		}
		a := th.Border.floatAlpha()
		if cfg.Hovered {
			a = th.BorderHighlight.floatAlpha()
		}
		return rimAll, cur.Alpha(a)
	}
	return rimNone, Transparent
}

func surfaceShadows(cfg morphVisual, topLeft bool, th *Theme, scale, cellW, cellH float64) morphShadows {
	if cfg.Skeleton {
		return morphShadows{}
	}
	resolve := func(v morphVisual) morphShadows {
		if v.Opaque && v.CustomBG.IsSet() && v.Elevation > 0 && !v.Convex && !v.Glass {
			if !v.Shadow {
				return morphShadows{}
			}
			// Flat-elevated card with distinct CustomBG: cast a dark ambient
			// drop shadow instead of a bright top-left neumorphic outer glow.
			var s morphShadows
			shd := NeoBlack.Alpha(0.50)
			if th.Mode == ModeLight {
				shd = slateInk.Alpha(0.11)
			}
			r, g, b, a := shd.toSRGB()
			absE := float64(min(v.Elevation, MaxElevation))
			s[1] = shadowLayer{
				off:   (2.0 + 1.4*absE) * scale,
				sigma: (3.2 + 1.5*absE) * scale,
				r:     r, g: g, b: b, a: a,
			}
			return s
		}
		if v.Elevation > 0 && !v.Convex && !v.Shadow {
			return morphShadows{}
		}
		elev := v.Elevation
		if elev == 0 && v.Shadow {
			elev = 1
		}
		return resolveMorphShadows(elev, v.Pressed, v.Convex, v.Glass, topLeft, th, scale, cellW, cellH)
	}
	to := resolve(cfg)
	from, ok := cfg.fromVisual()
	if !ok {
		return to
	}
	a := resolve(from)
	return lerpMorphShadows(a, to, surfaceTweenEase(cfg.TweenT))
}

func lerpMorphShadows(a, b morphShadows, t float64) morphShadows {
	var out morphShadows
	for i := range out {
		x, y := a[i], b[i]
		l := shadowLayer{
			off:    x.off + (y.off-x.off)*t,
			sigma:  x.sigma + (y.sigma-x.sigma)*t,
			spread: x.spread + (y.spread-x.spread)*t,
			a:      x.a + (y.a-x.a)*t,
		}
		if l.a > 1e-6 {
			wx, wy := x.a*(1-t), y.a*t
			l.r = (x.r*wx + y.r*wy) / l.a
			l.g = (x.g*wx + y.g*wy) / l.a
			l.b = (x.b*wx + y.b*wy) / l.a
		} else {
			l.a = 0
		}
		out[i] = l
	}
	return out
}

func quantizeWave(p float64) float64 {
	if p <= 0 {
		return 0
	}
	p -= math.Floor(p)
	q := math.Round(p*240.0) / 240.0
	if q <= 0 {
		q = 1
	}
	return q
}

func wavePulse(p float64) (grow, alpha float64) {
	if p < 0.25 {
		return p, p / 0.25
	}
	return p, (1 - p) / 0.75
}

func waveCoalesce(p float64) (grow, alpha float64) {
	grow = 1 - surfaceTweenEase(p)
	if p < 0.75 {
		return grow, surfaceTweenEase(p / 0.75)
	}
	return grow, 1 - surfaceTweenEase((p-0.75)/0.25)
}

func litSideWeight(nx, ny, lx, ly float64) float64 {
	horiz := 0.0
	if nx*lx > 0 {
		horiz = 1
	}
	vert := 0.0
	if ny*ly > 0 {
		vert = 1
	}
	if horiz == vert {
		return horiz
	}
	t := smoothstep01(-0.12, 0.12, math.Abs(ny)-math.Abs(nx))
	return horiz + (vert-horiz)*t
}

const (
	shadowEdgeLevels     = 2.0
	shadowNearEdgeLevels = 8.0
	waveEdgeLevels       = 0.7
	waveNearEdgeLevels   = 2.5
	edgeGuardPx          = 2.0
	shadowSoftSigma      = 1.6
	waveEdgeClearPx      = 2.5
)

type fittedShadow struct {
	hx, hy, rad float64
	vx, vy      float64
	sx, sy      float64
	r, g, b, a  float64
}

func fitShadow(l shadowLayer, hx, hy, rad, off, sigma, dir, lx, ly, roomX, roomY, strength, edge, nearEdge, soft float64) fittedShadow {
	z0, z1 := 0.0, 0.0
	if strength > 0 {
		z0, z1 = normalTail(edge/strength), normalTail(nearEdge/strength)
	}
	ox, sx, ix := fitShadowAxis(off, sigma, roomX, z0, z1, soft)
	oy, sy, iy := fitShadowAxis(off, sigma, roomY, z0, z1, soft)
	f := fittedShadow{
		hx: max(0.5, hx-ix), hy: max(0.5, hy-iy),
		vx: -lx * ox * dir, vy: -ly * oy * dir, sx: sx, sy: sy,
		r: l.r, g: l.g, b: l.b, a: l.a,
	}
	f.rad = min(rad, f.hx, f.hy)
	return f
}

func fitShadowAxis(off, sigma, room, z0, z1, soft float64) (o, s, inset float64) {
	k := 1.0
	if e := off + z0*sigma; e > room-0.5 {
		k = min(k, (room-0.5)/e)
	}
	if e := off + z1*sigma; e > room-1.5 {
		k = min(k, (room-1.5)/e)
	}
	k = max(k, 0)
	o, s = off*k, sigma*k
	if floor := min(sigma, soft); s < floor {
		s = floor
		if lim := min(room-0.5-z0*s, room-1.5-z1*s); lim >= 0 {
			o = min(o, lim)
		} else {
			o, inset = 0, -lim
		}
	}
	return o, s, inset
}

func normalTail(t float64) float64 {
	if t >= 0.5 {
		return 0
	}
	lo, hi := 0.0, 3.96
	for range 30 {
		m := 0.5 * (lo + hi)
		if gaussianShadowWeight(m, 1) > t {
			lo = m
		} else {
			hi = m
		}
	}
	return hi
}

func stackedShadowStrength(a, b shadowLayer, canvas [3]float64) [2]float64 {
	one := func(l shadowLayer) (strength, sign float64) {
		if l.a <= 0 {
			return 0, 0
		}
		sum := 0.0
		for k, c := range [3]float64{l.r, l.g, l.b} {
			d := c - canvas[k]
			strength = max(strength, math.Abs(d))
			sum += d
		}
		if sum < 0 {
			sign = -1
		} else {
			sign = 1
		}
		return strength * l.a * 255, sign
	}
	sa, ga := one(a)
	sb, gb := one(b)
	if ga*gb > 0 {
		return [2]float64{sa + sb, sa + sb}
	}
	return [2]float64{sa, sb}
}

func fittedShadowWeight(px, py, cx, cy, hx, hy, r, sx, sy float64) float64 {
	if sx == sy {
		return gaussianShadowWeight(sdRoundedBox(px, py, cx, cy, hx, hy, r), sx)
	}
	qx := math.Abs(px-cx) - (hx - r)
	qy := math.Abs(py-cy) - (hy - r)
	w := gaussianShadowWeight(qx-r, sx)
	if w <= 0 {
		return 0
	}
	w = min(w, gaussianShadowWeight(qy-r, sy))
	if w > 0 && qx > 0 && qy > 0 {
		l := math.Hypot(qx, qy)
		w = min(w, gaussianShadowWeight(l-r, math.Sqrt(sx*sx*qx*qx+sy*sy*qy*qy)/l))
	}
	return w
}

func evalMorphPixel(px, py float64, g *morphPixelGeometry, ct *morphColorTable, canvasRGB [3]float64) (uint8, uint8, uint8, uint8) {
	d := sdRoundedBox(px, py, g.cx, g.cy, g.hx, g.hy, g.radius)
	cov := clamp01(0.5 - d)

	var oR, oG, oB float64
	oT := 1.0
	if cov < 1.0 && ct.hasOuter {
		ex := min(px, g.pixW-px) - 0.5
		ey := min(py, g.pixH-py) - 0.5
		if ex > 0 && ey > 0 {
			guard := 1.0
			if ex < edgeGuardPx || ey < edgeGuardPx {
				guard = smoothstep01(0, edgeGuardPx, ex) * smoothstep01(0, edgeGuardPx, ey)
			}
			for k := range ct.nWaves {
				ring := clamp01(sdRoundedBox(px, py, g.cx, g.cy, ct.waveHX[k], ct.waveHY[k], ct.waveR[k])+0.5) * guard
				if ring <= 0 {
					continue
				}
				for i := range 2 {
					f := &ct.wave[k][i]
					if f.a <= 0 {
						continue
					}
					w := fittedShadowWeight(px-f.vx, py-f.vy, g.cx, g.cy, f.hx, f.hy, f.rad, f.sx, f.sy) * f.a * ring
					k1 := 1 - w
					oR, oG, oB, oT = oR*k1+f.r*w, oG*k1+f.g*w, oB*k1+f.b*w, oT*k1
				}
			}
			for i := range 2 {
				f := &ct.outer[i]
				if f.a <= 0 {
					continue
				}
				w := fittedShadowWeight(px-f.vx, py-f.vy, g.cx, g.cy, f.hx, f.hy, f.rad, f.sx, f.sy) * f.a * guard
				k1 := 1 - w
				oR, oG, oB, oT = oR*k1+f.r*w, oG*k1+f.g*w, oB*k1+f.b*w, oT*k1
			}
		}
	}

	var iR, iG, iB float64
	iT := 1.0
	if cov > 0.0 {
		iR, iG, iB, iT = ct.bR, ct.bG, ct.bB, 1-ct.bodyA

		if ct.hasInner {
			dxIn := max(0.0, max(g.innerX0-px, px-g.innerX1))
			dyIn := max(0.0, max(g.innerY0-py, py-g.innerY1))
			band := min(g.inRoom+d, max(dxIn, dyIn))
			if band > 0 {
				for i := range 2 {
					l := &ct.layers[i+2]
					if l.a <= 0 {
						continue
					}
					dl := sdRoundedBox(px-ct.vx[i], py-ct.vy[i], g.cx, g.cy, g.hx, g.hy, g.radius) + l.spread
					w := gaussianShadowWeight(-dl, l.sigma) * l.a * smoothstep01(0, ct.tw[i], band)
					k1 := 1 - w
					iR, iG, iB, iT = iR*k1+l.r*w, iG*k1+l.g*w, iB*k1+l.b*w, iT*k1
				}
			}
		}

		if ct.rimMode != rimNone || ct.focusA > 0 {
			band := clamp01(0.5-d) - clamp01(0.5-(d+g.borderW))
			if band > 0 {
				if ct.rimMode != rimNone {
					w := band * ct.rimA
					if ct.rimMode == rimLit {
						nx, ny := sdRoundedBoxNormal(px, py, g.cx, g.cy, g.hx, g.hy, g.radius)
						w *= litSideWeight(nx, ny, ct.lx, ct.ly)
					}
					k1, c := 1-w, w/ct.rimA
					iR, iG, iB, iT = iR*k1+ct.rimR*c, iG*k1+ct.rimG*c, iB*k1+ct.rimB*c, iT*k1
				}
				if ct.focusA > 0 {
					k1 := 1 - band*ct.focusA
					iR, iG, iB, iT = iR*k1+ct.focusR*band, iG*k1+ct.focusG*band, iB*k1+ct.focusB*band, iT*k1
				}
			}
		}
	}

	r := oR + (iR-oR)*cov
	gr := oG + (iG-oG)*cov
	b := oB + (iB-oB)*cov
	t := oT + (iT-oT)*cov
	return resolveMorphRGBA(r, gr, b, t, g.alpha, canvasRGB)
}

func resolveMorphRGBA(r, g, b, t float64, alpha bool, canvasRGB [3]float64) (uint8, uint8, uint8, uint8) {
	if !alpha {
		return srgbFloatToByte(r + t*canvasRGB[0]), srgbFloatToByte(g + t*canvasRGB[1]), srgbFloatToByte(b + t*canvasRGB[2]), 255
	}
	a := min(1, max(1-t, r, g, b))
	if a < 1.0/510.0 {
		return 0, 0, 0, 0
	}
	if a >= 1 {
		return srgbFloatToByte(r), srgbFloatToByte(g), srgbFloatToByte(b), 255
	}
	return srgbFloatToByte(r / a), srgbFloatToByte(g / a), srgbFloatToByte(b / a), srgbFloatToByte(a)
}

func resolveSurfacePixelProto(req SurfaceRenderMode, caps Capabilities) GraphicsMode {
	switch req {
	case RenderText:
		return GraphicsHalfBlock
	default:
		if caps.KittyGraphics {
			return GraphicsKitty
		}
		if caps.Sixel && caps.CellHeightPx > 0 && caps.CellHeightPx%6 == 0 {
			return GraphicsSixel
		}
		return GraphicsHalfBlock
	}
}

func isNativePixelProto(rm SurfaceRenderMode, caps Capabilities) (GraphicsMode, bool) {
	proto := resolveSurfacePixelProto(rm, caps)
	return proto, proto == GraphicsKitty || proto == GraphicsSixel
}

func surfaceStripID(rect Rect, stripIdx uint32) uint32 {
	h := fnv32Offset
	for _, v := range [5]uint32{uint32(rect.X), uint32(rect.Y), uint32(rect.W), uint32(rect.H), stripIdx + 17} {
		h = fnv32Step(h, v)
	}
	return sanitizePlacementID(h)
}

func surfaceDrawsPerimeter(body Rect, cfg morphVisual) bool {
	if !cfg.Borderless {
		return true
	}
	switch {
	case body.H == 1:
		return !surfaceIsPlain(cfg) || surfaceHasRecess(cfg)
	case body.H == 2:
		return false
	default:
		return surfaceHasRelief(cfg) || cfg.Wave != 0
	}
}

func surfacePixelInterior(rect, body Rect, cfg morphVisual) (inner Rect, ok bool) {
	if rect.Empty() || body.Empty() || !surfaceDrawsPerimeter(body, cfg) {
		return body, false
	}
	if body.H == 1 {
		if body.W < 2 {
			return body, false
		}
		return Rect{X: body.X + 1, Y: body.Y, W: body.W - 2, H: 1}, true
	}
	edge := body.X - rect.X + 1
	if 2*edge > rect.H || 2*edge > rect.W {
		return body, false
	}
	return Rect{X: body.X + 1, Y: body.Y + 1, W: body.W - 2, H: body.H - 2}, true
}

func surfacePaintRect(body Rect, cfg morphVisual, native bool) Rect {
	if !native || !cfg.Shadow || cfg.Skeleton || body.W < 3 || body.H < 3 {
		return body
	}
	return Rect{
		X: body.X - 1,
		Y: body.Y - 1,
		W: body.W + 2,
		H: body.H + 2,
	}
}

// morphSurface is the surface of a node resolved for painting.
type morphSurface struct {
	cfg         morphVisual
	proto       GraphicsMode
	native      bool  // Its perimeter is drawn as images of proto.
	body, rect  Rect  // The node's rect, and the one its perimeter covers with the halo.
	inner, fill Rect  // The inside of the perimeter, and the part of it that is filled.
	edged       bool  // It has a perimeter; otherwise inner is body.
	bg          Color // What fill is painted with.
}

// resolveMorphSurface resolves the surface of a node of style st laid out at body. It reports false
// for one that paints nothing.
func resolveMorphSurface(body Rect, st Style, th *Theme, caps Capabilities) (s morphSurface, ok bool) {
	s.cfg, s.body = morphVisualFromStyle(st, th), body
	cfg := &s.cfg
	s.proto, s.native = isNativePixelProto(cfg.RenderMode, caps)
	if !s.native || cfg.TweenT <= 0 || cfg.TweenT >= 1 {
		cfg.Tween, cfg.TweenT = surfaceTweenFrom{}, 0
	}
	if surfaceIsPlain(*cfg) && !surfaceDrawsPerimeter(body, *cfg) {
		return s, false
	}
	s.rect = surfacePaintRect(body, *cfg, s.native)
	s.inner, s.edged = surfacePixelInterior(s.rect, body, *cfg)
	s.fill = s.inner
	// The vertical rim and corner curves of a widened surface extend into the outermost columns of
	// inner, which its side strips then cover from beneath the text and children.
	if cellW, _ := cellPixels(caps); s.edged && surfaceWidenSides(*cfg, s.rect, body, cellW, s.proto) {
		s.fill = s.inner.Inset(Edges{Left: 1, Right: 1})
	}
	s.bg = surfaceInteriorBG(*cfg, th)
	if from, ok := cfg.fromVisual(); ok {
		s.bg = Mix(surfaceInteriorBG(from, th), s.bg, surfaceTweenEase(cfg.TweenT))
	}
	return s, true
}

// morphOcclusionRect returns the Kitty placement cut-out interior of a floating morphonic surface
// along with the sub-rect opaqueFill guaranteed to be overwritten by an opaque interior fillRect.
func morphOcclusionRect(buf *Buffer, rect Rect, st Style, th *Theme) (inner, opaqueFill Rect) {
	s, ok := resolveMorphSurface(rect, st, th, buf.Caps)
	switch {
	case s.proto != GraphicsKitty:
		return rect, Rect{}
	case !ok:
		return Rect{}, Rect{}
	case s.cfg.Glass || s.cfg.Skeleton || !s.bg.IsOpaque():
		return s.inner, Rect{}
	}
	return s.inner, s.fill
}

// paintMorphSurface paints the surface of a node laid out at rect, of which visible is the part its
// ancestors do not clip away.
func paintMorphSurface(buf *Buffer, rect, visible Rect, st Style, th *Theme, asymRight bool) {
	s, ok := resolveMorphSurface(rect, st, th, buf.Caps)
	if !ok || rect.Empty() {
		return
	}
	s.cfg.AsymRight = asymRight
	cfg, fill, bg := &s.cfg, s.fill, s.bg
	if s.edged && s.native && cfg.Glass && rect.H >= 3 {
		clearEdgeGlyphs(buf, rect, BorderAll)
	}
	if fill != s.inner {
		clearEdgeGlyphs(buf, s.inner, BorderLeft|BorderRight)
	}
	glass := cfg.Glass && !cfg.Skeleton
	if glass {
		// Ahead of the perimeter: the blur takes in the cells under it.
		paintGlassInterior(buf, fill, visible, bg, rect.H > 1)
	}
	switch {
	case !s.edged:
	case s.native:
		paintNativePixelPerimeter(buf, &s, visible, th)
	default:
		paintCellPerimeter(buf, rect, visible, *cfg, bg, th)
	}
	if glass || fill.Empty() {
		return
	}
	if !s.native && cfg.Convex && cfg.Elevation > 0 && !cfg.Skeleton {
		area := fill.Intersect(buf.clipRect())
		if area.Empty() {
			return
		}
		ml := resolveMorphLighting(cfg.Elevation, bg, th, th.Light)
		strength := float64(cfg.Elevation) / float64(MaxElevation)
		denomX := float64(max(1, rect.W))
		denomY := float64(max(1, rect.H))
		for y := area.Y; y < area.Y+area.H; y++ {
			ny := (float64(y-rect.Y) + 0.5) / denomY
			for x := area.X; x < area.X+area.W; x++ {
				nx := (float64(x-rect.X) + 0.5) / denomX
				dist := 0.5 - 0.5*((nx-0.5)*ml.lx+(ny-0.5)*ml.ly)
				cellBG := bg
				if dist < 0.5 {
					cellBG = Mix(bg, ml.lightPeak, (0.5-dist)*0.42*strength)
				} else if dist > 0.5 {
					cellBG = Mix(bg, ml.darkPeak, (dist-0.5)*0.36*strength)
				}
				buf.setCell(x, y, Cell{Rune: ' ', Width: 1, FG: DefaultColor, BG: cellBG})
			}
		}
		return
	}

	buf.fillRect(fill, bg, ' ')
}

type glassBlurScratch struct {
	src [][3]uint16
	tmp [][3]uint16
}

var glassBlurPool = sync.Pool{
	New: func() any { return &glassBlurScratch{} },
}

// clearEdgeGlyphs blanks the cells on the given sides of r that show anything but their background,
// so that no sharp glyph pokes through a translucent rim drawn over them.
func clearEdgeGlyphs(buf *Buffer, r Rect, sides BorderSides) {
	eachEdge(r, buf.clipRect(), func(x, y int, side BorderSides) {
		cur := buf.At(x, y)
		if (sides == BorderAll || side&sides != 0) && (cur.Rune != ' ' || cur.Grapheme != "" || cur.Width != 1 || cur.Attrs != 0) {
			buf.setCell(x, y, blankCell(cur.BG))
		}
	})
}

const glassBlurRadius = 2

// paintGlassInterior blurs underlying cell backgrounds (2-pass separable box blur)
// before blending the frosted glass veil, preventing sharp single-cell background
// rectangles from bleeding through foreground text while keeping ambient color tint.
// The blur takes in the cells around fill as well. Without rows it stays within each
// row, so a one-row pill keeps the tone of its end caps.
func paintGlassInterior(buf *Buffer, fill, visible Rect, veil Color, rows bool) {
	radY := 0
	if rows {
		radY = glassBlurRadius
	}
	reach := func(r Rect) Rect {
		if r.Empty() {
			return r
		}
		return Rect{X: r.X - glassBlurRadius, Y: r.Y - radY, W: r.W + 2*glassBlurRadius, H: r.H + 2*radY}.Intersect(Rect{W: buf.Width, H: buf.Height})
	}
	blurred := reach(fill.Intersect(visible))
	buf.noteBacked(blurred, blurred)
	area := fill.Intersect(buf.clipRect())
	if area.Empty() {
		return
	}
	from := reach(area)
	backdrop := buf.Caps.defaultBackdrop()
	sc := glassBlurPool.Get().(*glassBlurScratch)
	defer func() {
		if cap(sc.src) <= 16384 {
			glassBlurPool.Put(sc)
		}
	}()
	need := from.W * from.H
	if cap(sc.src) < need {
		sc.src = make([][3]uint16, need)
		sc.tmp = make([][3]uint16, need)
	}
	src := sc.src[:need]
	tmp := sc.tmp[:need]

	uniform := true
	first := concreteRGB(buf.Cells[from.Y*buf.Width+from.X].BG, backdrop)
	for y := range from.H {
		rowOff := (from.Y+y)*buf.Width + from.X
		for x := range from.W {
			bg := concreteRGB(buf.Cells[rowOff+x].BG, backdrop)
			uniform = uniform && bg == first
			src[y*from.W+x] = [3]uint16{uint16(bg.R), uint16(bg.G), uint16(bg.B)}
		}
	}
	if uniform {
		buf.fillRect(area, veil.BlendOver(first), ' ')
		return
	}
	// mean averages the n colors of c that are stride apart.
	mean := func(c [][3]uint16, n, stride int) [3]uint16 {
		var r, g, b uint32
		for i := range n {
			v := &c[i*stride]
			r += uint32(v[0])
			g += uint32(v[1])
			b += uint32(v[2])
		}
		d := uint32(n)
		return [3]uint16{uint16((r + d/2) / d), uint16((g + d/2) / d), uint16((b + d/2) / d)}
	}
	for y := range from.H {
		for x := area.X - from.X; x < area.X-from.X+area.W; x++ {
			x0, x1 := max(0, x-glassBlurRadius), min(from.W-1, x+glassBlurRadius)
			tmp[y*from.W+x] = mean(src[y*from.W+x0:], x1-x0+1, 1)
		}
	}
	for y := area.Y - from.Y; y < area.Y-from.Y+area.H; y++ {
		y0, y1 := max(0, y-radY), min(from.H-1, y+radY)
		for x := area.X - from.X; x < area.X-from.X+area.W; x++ {
			c := mean(tmp[y0*from.W+x:], y1-y0+1, from.W)
			outBG := RGB(
				over8(veil.R, uint8(c[0]), veil.A),
				over8(veil.G, uint8(c[1]), veil.A),
				over8(veil.B, uint8(c[2]), veil.A),
			)
			buf.setCell(from.X+x, from.Y+y, Cell{Rune: ' ', Width: 1, FG: DefaultColor, BG: outBG})
		}
	}
}

// paintNativePixelPerimeter draws the perimeter of s as images, of which the part in visible shows.
func paintNativePixelPerimeter(buf *Buffer, s *morphSurface, visible Rect, th *Theme) {
	cellW, cellH := cellPixels(buf.Caps)
	sb := stripBuilder{s: s, th: th, uniform: true, cellW: cellW, cellH: cellH}
	key := surfaceStripCacheKey{
		rectW: s.rect.W, rectH: s.rect.H,
		bodyW: s.body.W, bodyH: s.body.H,
		halo:  s.body.X - s.rect.X,
		vis:   makeSurfaceVisualKey(s.cfg),
		pal:   themeCacheKeyOf(th),
		proto: s.proto,
		cellW: cellW, cellH: cellH,
	}
	if s.proto != GraphicsKitty {
		sb.snapshot = capturePerimeterSnapshot(buf, s.rect, s.body)
		key.bgRGB, sb.uniformRGB, sb.uniform = isUniformPerimeterBG(s.rect, s.body, &sb.snapshot, th.BG)
		if !sb.uniform {
			key.bgHash = hashPerimeterBG(s.rect, s.body, &sb.snapshot, th.BG)
		}
	}
	key.uniform = sb.uniform

	strips := frameStrips(s.rect, s.fill)
	cache, firstID := &surfaceStripCache, uint32(0)
	if !sb.uniform {
		cache = &variedStripCache
	}
	if s.body.H == 1 {
		firstID = 8
	}
	set := cache.getOrBuild(key, func() (set surfaceStripSet) {
		build := sb.buildCap
		if s.body.H > 1 {
			geom := computeMorphPixelGeometry(s.rect, s.body, s.cfg, cellW, cellH, s.proto)
			ct := newMorphColorTable(s.cfg, s.bg, th, &geom)
			sb.geom, sb.ct = &geom, &ct
			build = sb.build
		}
		for i, strip := range strips {
			if !strip.Empty() {
				set.strips[i] = newCachedPixelStrip(build(strip))
			}
		}
		return set
	})
	for i, strip := range set.strips {
		if shown := strips[i].Intersect(visible); s.proto != GraphicsKitty && !shown.Empty() && shown != strips[i] {
			buf.noteBacked(strips[i], shown) // The image is drawn over the cells of its hidden part too.
		}
		underlay := i >= 2 && s.fill != s.inner
		buf.drawImage(surfaceStripID(s.rect, firstID+uint32(i)), strips[i], strip.pb, strip.hash, strip.opaque, s.proto, underlay)
	}
}

// stripBuilder rasterizes the strips around the interior of a surface. Unless its output has an
// alpha channel, it draws them over the backgrounds in snapshot, or uniformRGB if all are that.
type stripBuilder struct {
	s            *morphSurface
	th           *Theme
	geom         *morphPixelGeometry
	ct           *morphColorTable
	snapshot     bgSnapshot
	uniform      bool
	uniformRGB   [3]float64
	cellW, cellH int
}

// canvasAt returns the color that the cell at (x, y) shows beneath a strip.
func (sb *stripBuilder) canvasAt(x, y int) [3]float64 {
	if sb.uniform {
		return sb.uniformRGB
	}
	r, g, b := snapshotCellSRGB(&sb.snapshot, x, y, sb.th.BG)
	return [3]float64{r, g, b}
}

// flatSpan returns the middle of an edge, where every line of pixels from ref up to end is the same.
// The strip has n of the edge's total lines, from line start on, and is depth pixels deep.
func (sb *stripBuilder) flatSpan(pad, depth, cell float64, total, start, n int) (ref, end int) {
	margin := int(math.Ceil(pad + sb.geom.radius + depth + sb.ct.maxReach + cell + 4.0))
	ref, end = max(0, margin-start), min(n, total-margin-start)
	if !sb.uniform || end <= ref+4 {
		return n - 1, n
	}
	return ref, end
}

func (sb *stripBuilder) build(strip Rect) *Framebuffer {
	geom, rect := sb.geom, sb.s.rect
	pb := NewFramebuffer(strip.W*sb.cellW, strip.H*sb.cellH)
	x0, y0 := (strip.X-rect.X)*sb.cellW, (strip.Y-rect.Y)*sb.cellH
	refX, endX := pb.Width-1, pb.Width
	refY, endY := pb.Height-1, pb.Height
	if strip.W == rect.W {
		refX, endX = sb.flatSpan(geom.padX, float64(strip.H)*geom.ch, geom.cw, pb.Width, 0, pb.Width)
	} else {
		refY, endY = sb.flatSpan(geom.padY, float64(strip.W)*geom.cw, geom.ch, rect.H*sb.cellH, y0, pb.Height)
	}
	stride := pb.Width * 4
	for y := range pb.Height {
		row := pb.Pix[y*stride : (y+1)*stride]
		if y > refY && y < endY {
			copy(row, pb.Pix[refY*stride:])
			continue
		}
		raster := func(from, to int) {
			for x := from; x < to; x++ {
				p := row[x*4 : x*4+4]
				p[0], p[1], p[2], p[3] = evalMorphPixel(float64(x0+x)+0.5, float64(y0+y)+0.5, geom, sb.ct,
					sb.canvasAt(strip.X+x/sb.cellW, strip.Y+y/sb.cellH))
			}
		}
		raster(0, refX+1)
		for x := refX + 1; x < endX; x++ {
			copy(row[x*4:], row[refX*4:refX*4+4])
		}
		raster(endX, pb.Width)
	}
	return pb
}

// buildCap draws the rounded end of a one-row surface that is in the cell at strip.
func (sb *stripBuilder) buildCap(strip Rect) *Framebuffer {
	cfg, body := &sb.s.cfg, sb.s.body
	pb := NewFramebuffer(sb.cellW, sb.cellH)
	fcw, fch := float64(sb.cellW), float64(sb.cellH)
	isRight := strip.X != body.X
	rad := fch * 0.5
	insetFrac := 0.90
	if cfg.Rounded == RadiusSM && body.W <= 3 {
		// Compact 1:1 rounded-square geometry (~21x20px) for single-glyph icon buttons.
		insetFrac = 0.55
	} else if cfg.AsymRight {
		if isRight {
			// Pull right cap gently inward so odd-parity text centers without pinching the curve.
			insetFrac = 0.62
		} else {
			insetFrac = 0.98
		}
	}
	kx := rad / max(1.0, fcw*insetFrac)
	canvas := sb.canvasAt(strip.X, strip.Y)
	bR, bG, bB, bodyA := premultipliedSRGB(sb.s.bg)
	bT := 1 - bodyA

	sd := func(x, y float64) float64 {
		switch cfg.Rounded {
		case RadiusNone:
			return -1
		case RadiusSM:
			// Crisp rounded-square end cap for compact icon buttons instead of a stretched pill.
			cr := fch * 0.26
			qx := fcw*(1.0-insetFrac) + cr - x
			if isRight {
				qx = x - (fcw*insetFrac - cr)
			}
			return sdCorner(qx, math.Abs(y-rad)-(rad-cr), cr)
		}
		if !isRight {
			x = fcw - x
		}
		return math.Hypot(x*kx, y-rad) - rad
	}

	for sy := range sb.cellH {
		for sx := range sb.cellW {
			// Keep 1-row pill end caps color-continuous with the flat cell interior so
			// there is never a bruised crescent or vertical seam at the cap boundary.
			cov := clamp01(0.5 - sd(float64(sx)+0.5, float64(sy)+0.5))
			p := pb.Pix[(sy*sb.cellW+sx)*4:]
			p[0], p[1], p[2], p[3] =
				resolveMorphRGBA(bR*cov, bG*cov, bB*cov, 1+(bT-1)*cov, sb.s.proto == GraphicsKitty, canvas)
		}
	}
	return pb
}

// colorsNearEqual reports whether two opaque colors resolve to nearly identical sRGB values.
func colorsNearEqual(a, b Color) bool {
	return absInt(int(a.R)-int(b.R)) <= 2 &&
		absInt(int(a.G)-int(b.G)) <= 2 &&
		absInt(int(a.B)-int(b.B)) <= 2
}

// paintCellPerimeter renders continuous elevated half-block surfaces with directional
// flush drop shadows, focus accents, curved outlines for flat cards, and
// parent-blended pill end-caps for text rendering across terminals. visible is the
// part of body its ancestors do not clip away.
func paintCellPerimeter(buf *Buffer, body, visible Rect, cfg morphVisual, bg Color, th *Theme) {
	x0, y0, x1 := body.X, body.Y, body.Right()-1
	clip := buf.clipRect()
	// A repaint confined to the interior has no edge to draw.
	if body.H > 1 && clip.Intersect(body.InsetAll(1)) == clip {
		return
	}

	outerBGAt := func(x, y int) Color { return buf.bgOr(x, y, th.BG) }
	fillAt := func(outer Color) Color {
		if cfg.Glass {
			return bg.BlendOver(outer)
		}
		return bg
	}
	accent := th.accentOr(cfg.Role, th.Primary)

	if body.H == 1 {
		outerL := outerBGAt(x0, y0)
		outerR := outerBGAt(x1, y0)
		fgL := fillAt(outerL)
		fgR := fillAt(outerR)
		if cfg.RenderMode == RenderText {
			if cfg.Elevation < 0 && !cfg.Filled {
				rail := th.BorderHighlight.BlendOver(outerL)
				if cfg.Focused {
					rail = accent
				}
				buf.setCell(x0, y0, Cell{Rune: '▎', Width: 1, FG: rail, BG: fgL})
				buf.fillRect(Rect{x1, y0, 1, 1}, fgR, ' ')
				return
			}
			buf.fillRect(Rect{x0, y0, 1, 1}, fgL, ' ')
			buf.fillRect(Rect{x1, y0, 1, 1}, fgR, ' ')
			if cfg.Focused && !cfg.Filled && !cfg.Borderless && !cfg.Skeleton {
				buf.setCell(x0, y0, Cell{Rune: '▎', Width: 1, FG: accent, BG: fgL})
			}
			return
		}
		if cfg.Rounded == RadiusNone {
			buf.fillRect(Rect{x0, y0, 1, 1}, fgL, ' ')
			buf.fillRect(Rect{x1, y0, 1, 1}, fgR, ' ')
			return
		}
		if cfg.Rounded == RadiusSM {
			// Compact 1:1 icon square (5px + 10px + 5px = 20x20px for 3-cell single-glyph buttons).
			buf.setCell(x0, y0, Cell{Rune: '▐', Width: 1, FG: fgL, BG: outerL})
			buf.setCell(x1, y0, Cell{Rune: '▌', Width: 1, FG: fgR, BG: outerR})
			return
		}
		if buf.Caps.RoundedCaps {
			buf.setCell(x0, y0, Cell{Rune: '\uE0B6', Width: 1, FG: fgL, BG: outerL})
			buf.setCell(x1, y0, Cell{Rune: '\uE0B4', Width: 1, FG: fgR, BG: outerR})
			return
		}
		if cfg.Elevation < 0 && !cfg.Filled {
			// Recessed 1-row inputs/selects use a subtle left accent rail in legacy terminals
			// so they read as form fields instead of flat button bricks.
			rail := th.Border.BlendOver(outerL)
			if cfg.Focused {
				rail = accent
			}
			buf.setCell(x0, y0, Cell{Rune: '▎', Width: 1, FG: rail, BG: fgL})
			buf.fillRect(Rect{x1, y0, 1, 1}, fgR, ' ')
			return
		}
		buf.setCell(x0, y0, Cell{Rune: '▐', Width: 1, FG: fgL, BG: outerL})
		buf.setCell(x1, y0, Cell{Rune: '▌', Width: 1, FG: fgR, BG: outerR})
		return
	}

	if cfg.Filled && !cfg.Glass && (cfg.Rounded == RadiusNone || cfg.RenderMode == RenderText) {
		for _, edge := range frameStrips(body, body.InsetAll(1)) {
			buf.fillRect(edge, bg, ' ')
		}
		return
	}

	// The backdrop a flat card is compared with is that of its first visible cell: one that is
	// clipped away shows whatever lies beyond the scrollport.
	var outerSample Color
	isFlatOutline := !cfg.Glass && !cfg.Filled && !cfg.Shadow && !cfg.Borderless && !cfg.Skeleton && cfg.Elevation == 0
	if isFlatOutline {
		sample := Rect{X: max(x0, visible.X), Y: max(y0, visible.Y), W: 1, H: 1}
		buf.noteBacked(sample, visible)
		outerSample = outerBGAt(sample.X, sample.Y)
		isFlatOutline = colorsNearEqual(bg, outerSample)
	}
	outline := BorderRounded
	if cfg.Rounded == RadiusNone {
		outline = BorderSingle
	}

	if cfg.RenderMode == RenderText {
		if cfg.Borderless || cfg.Skeleton {
			eachEdge(body, clip, func(x, y int, _ BorderSides) {
				buf.setCell(x, y, Cell{Rune: ' ', Width: 1, BG: fillAt(outerBGAt(x, y))})
			})
			return
		}
		edgeCol := th.Border.BlendOver(bg)
		if cfg.Elevation >= 3 || cfg.Shadow || cfg.Hovered {
			edgeCol = th.BorderHighlight.BlendOver(bg)
		}
		if cfg.Role != RoleDefault && (cfg.Tinted || cfg.Elevation >= 3) {
			edgeCol = Mix(edgeCol, accent, .42)
		}
		if cfg.Focused {
			edgeCol = Mix(th.BorderHighlight.BlendOver(bg), accent, .78)
		}
		if isFlatOutline {
			buf.drawBorder(body, outline, BorderAll, th.BG, func(int, int, BorderSides) Color { return edgeCol })
			return
		}
		// Filled, elevated, and recessed surfaces in RenderText mode use flush 1/8th-cell
		// hairlines (▁ top, ▔ bottom on outer BG; ▏ left, ▕ right on surface BG) so the
		// frame meets the surface at exact 90° pixel corners with zero outer background halo
		// and zero inner crack.
		leftGlyph := '▏'
		leftCol := edgeCol
		if (cfg.Focused && !cfg.Filled) || (cfg.Role != RoleDefault && cfg.Elevation >= 3) {
			leftGlyph = '▎'
			leftCol = accent
		}
		if cfg.Floats {
			for _, edge := range frameStrips(body, body.InsetAll(1)) {
				buf.fillRect(edge, bg, ' ')
			}
			lineCol := insetLineInk(edgeCol, bg.BlendOver(th.BG))
			buf.drawBorder(body, borderInset, BorderAll, th.BG, func(int, int, BorderSides) Color { return lineCol })
			return
		}
		eachEdge(body, clip, func(x, y int, side BorderSides) {
			outer := outerBGAt(x, y)
			c := Cell{Rune: '▁', Width: 1, FG: edgeCol, BG: outer}
			switch {
			case side&BorderTop != 0:
			case side&BorderBottom != 0:
				c.Rune = '▔'
			case side&BorderLeft != 0:
				c.Rune, c.FG, c.BG = leftGlyph, leftCol, fillAt(outer)
			default:
				c.Rune, c.BG = '▕', fillAt(outer)
			}
			buf.setCell(x, y, c)
		})
		return
	}

	litSides := BorderTop | BorderLeft
	switch th.Light {
	case LightTopRight:
		litSides = BorderTop | BorderRight
	case LightBottomRight:
		litSides = BorderBottom | BorderRight
	case LightBottomLeft:
		litSides = BorderBottom | BorderLeft
	}
	shadowSides := litSides ^ (BorderTop | BorderRight | BorderBottom | BorderLeft)

	// Flat outlined cards (where interior matches the backdrop) use a curved 1px outline
	// with zero floating gap; every elevated, recessed, shadowed, glass, filled, tinted,
	// or focused surface renders as a continuous half-block surface contour with flush shadow.
	if !isFlatOutline {
		shadowAlpha := 0.0
		if cfg.Shadow && cfg.Elevation >= 0 && !cfg.Skeleton {
			elevNorm := clamp01(float64(max(1, cfg.Elevation)) / float64(MaxElevation))
			if th.Mode == ModeLight {
				shadowAlpha = 0.34 + 0.24*elevNorm
			} else {
				shadowAlpha = 0.54 + 0.26*elevNorm
			}
			if th.ShadowIntensity > 0 {
				scale := min(1.6, th.ShadowIntensity/DefaultShadowIntensity)
				shadowAlpha = clamp01(shadowAlpha * scale)
			}
		}

		focusRail := cfg.Focused && !cfg.Filled && !cfg.Skeleton
		wave := 0.0
		if cfg.Wave > 0 {
			_, wave = wavePulse(cfg.Wave)
		}
		glyphs := BorderInnerHalfBlock.glyphs()
		eachEdge(body, clip, func(x, y int, side BorderSides) {
			glyph := glyphs[side]
			if cfg.Floats && !focusRail {
				// Only its shadow takes part of a cell.
				filled := uint8(15)
				if shadowAlpha > 0 {
					switch side & shadowSides & (BorderTop | BorderBottom) {
					case BorderTop:
						filled &^= 1 | 2
					case BorderBottom:
						filled &^= 4 | 8
					}
					switch side & shadowSides & (BorderLeft | BorderRight) {
					case BorderLeft:
						filled &^= 1 | 4
					case BorderRight:
						filled &^= 2 | 8
					}
				}
				glyph = blockGlyph(filled)
			}
			outer := buf.besideBlock(x, y, glyph, th.BG)
			fg, cellBG := fillAt(outer), outer
			if focusRail && side&BorderLeft != 0 {
				fg = accent
			} else if wave > 0 {
				fg = Mix(fg, th.Primary, wave*0.45)
			}
			if side&shadowSides == side && shadowAlpha > 0 {
				cellBG = Mix(outer, th.ShadowDark, shadowAlpha)
				// The shadow is one color across all that lies beneath, unless a backdrop darkens that.
				if even := Mix(th.BG, th.ShadowDark, shadowAlpha); cfg.Floats && outer.Luminance() >= even.Luminance() {
					cellBG = even
				}
			}
			if glyph == '█' {
				glyph, cellBG = ' ', fg
			}
			buf.setCell(x, y, Cell{Rune: glyph, Width: 1, FG: fg, BG: cellBG})
		})
		return
	}

	// Curved directional OKLCH outline for flat cards where interior == outer backdrop.
	baseBorder := th.Border.BlendOver(outerSample)
	lit, dark := baseBorder, baseBorder
	if cfg.Hovered {
		lit = th.BorderHighlight.BlendOver(outerSample)
		dark = lit
	}
	if cfg.Tinted || cfg.Role != RoleDefault {
		lit = Mix(lit, accent, .38)
		dark = Mix(dark, accent, .28)
	}
	if cfg.Focused {
		lit = Mix(lit, accent, .72)
		dark = Mix(dark, accent, .62)
	}
	if cfg.Wave > 0 {
		_, alpha := wavePulse(cfg.Wave)
		lit = Mix(lit, th.Primary, alpha)
		dark = Mix(dark, th.Primary, alpha)
	}
	mid := Mix(lit, dark, .5)
	const rows, cols = BorderTop | BorderBottom, BorderLeft | BorderRight
	buf.drawBorder(body, outline, BorderAll, th.BG, func(x, y int, side BorderSides) Color {
		if side&rows != 0 && side&cols != 0 {
			switch side & litSides {
			case side:
				return lit
			case 0:
				return dark
			}
			return mid
		}
		// An edge brightens toward its end on the lit side.
		near, start := float64(x-x0)/float64(max(1, body.W-1)), BorderLeft
		if side&cols != 0 {
			near, start = float64(y-y0)/float64(max(1, body.H-1)), BorderTop
		}
		if litSides&start != 0 {
			near = 1.0 - near
		}
		if side&litSides != 0 {
			return Mix(mid, lit, .20+.80*near)
		}
		return Mix(mid, dark, .20+.80*(1.0-near))
	})
}

// --- Bounded Morphonic Strip & Backdrop Snapshot Cache ---

type cachedPixelStrip struct {
	pb     *Framebuffer
	hash   uint64
	opaque bool
}

func newCachedPixelStrip(pb *Framebuffer) cachedPixelStrip {
	if pb == nil {
		return cachedPixelStrip{}
	}
	hash, opaque := pb.contentHashAndOpacity()
	return cachedPixelStrip{pb: pb, hash: hash, opaque: opaque}
}

type surfaceStripSet struct {
	strips [4]cachedPixelStrip
}

func (s surfaceStripSet) byteSize() int {
	n := 0
	for _, st := range s.strips {
		if st.pb != nil {
			n += len(st.pb.Pix)
		}
	}
	return n
}

type surfaceVisualKey struct {
	surfaceProps
	pulsePhase   float64
	wave         float64
	waveCoalesce bool
	waveElev     int
	tween        surfaceTweenFrom
	tweenT       float64
}

func makeSurfaceVisualKey(cfg morphVisual) surfaceVisualKey {
	k := surfaceVisualKey{surfaceProps: cfg.surfaceProps}
	if k.Rounded == RadiusAuto {
		k.Rounded = RadiusMD
	}
	if cfg.Skeleton {
		k.pulsePhase = normZero(cfg.PulsePhase)
	}
	if cfg.Wave > 0 && !cfg.Skeleton {
		k.wave = quantizeWave(cfg.Wave)
		k.waveCoalesce = cfg.WaveCoalesce
		k.waveElev = cfg.WaveElev
	}
	if cfg.Tween.Set {
		k.tween = cfg.Tween
		k.tweenT = normZero(cfg.TweenT)
	}
	return k
}

type themeCacheKey struct {
	h1, h2 uint64
}

var (
	themeHashSeed1 = maphash.MakeSeed()
	themeHashSeed2 = maphash.MakeSeed()
)

var recentThemeKeys struct {
	mu     sync.RWMutex
	themes [4]*Theme
	keys   [4]themeCacheKey
	used   int
	next   int
}

// themeCacheKeyOf hashes th, the theme of a node, which is never written to.
func themeCacheKeyOf(th *Theme) themeCacheKey {
	r := &recentThemeKeys
	r.mu.RLock()
	for i := range r.used {
		if sameTheme(r.themes[i], th) {
			k := r.keys[i]
			r.mu.RUnlock()
			return k
		}
	}
	r.mu.RUnlock()

	k := themeCacheKey{
		h1: maphash.Comparable(themeHashSeed1, *th),
		h2: maphash.Comparable(themeHashSeed2, *th),
	}
	r.mu.Lock()
	r.themes[r.next], r.keys[r.next] = th, k
	r.next = (r.next + 1) % len(r.themes)
	r.used = min(r.used+1, len(r.themes))
	r.mu.Unlock()
	return k
}

type surfaceStripCacheKey struct {
	rectW, rectH int
	bodyW, bodyH int
	halo         int
	vis          surfaceVisualKey
	pal          themeCacheKey
	proto        GraphicsMode
	cellW, cellH int
	uniform      bool
	bgRGB        [3]uint8
	bgHash       uint64
}

// Strips over a uniform background are likely to be needed again; the others keep a cache of their own.
var (
	surfaceStripCache = pixelCache[surfaceStripCacheKey, surfaceStripSet]{maxEntries: 512, maxBytes: 64 << 20}
	variedStripCache  = pixelCache[surfaceStripCacheKey, surfaceStripSet]{maxEntries: 128, maxBytes: 24 << 20}
)

type bgSnapshot struct {
	inlineN int
	inlineX [2]int
	inlineY [2]int
	inlineC [2]Color
	rect    Rect
	ring    int
	full    bool
	cells   []Color
}

func (s *bgSnapshot) addInline(x, y int, c Color) {
	if !c.IsSet() {
		return
	}
	s.inlineX[s.inlineN] = x
	s.inlineY[s.inlineN] = y
	s.inlineC[s.inlineN] = c
	s.inlineN++
}

func (s *bgSnapshot) ringIndex(cx, cy int) int {
	rx, ry := cx-s.rect.X, cy-s.rect.Y
	w, h := s.rect.W, s.rect.H
	if rx < 0 || rx >= w || ry < 0 || ry >= h {
		return -1
	}
	if s.full {
		return ry*w + rx
	}
	k := s.ring
	if ry < k {
		return ry*w + rx
	}
	if ry >= h-k {
		return k*w + (ry-(h-k))*w + rx
	}
	base := 2*k*w + (ry-k)*(2*k)
	if rx < k {
		return base + rx
	}
	if rx >= w-k {
		return base + k + (rx - (w - k))
	}
	return -1
}

func (s *bgSnapshot) at(cx, cy int) Color {
	if s == nil {
		return NoColor
	}
	for i := range s.inlineN {
		if s.inlineX[i] == cx && s.inlineY[i] == cy {
			return s.inlineC[i]
		}
	}
	if len(s.cells) == 0 {
		return NoColor
	}
	if idx := s.ringIndex(cx, cy); idx >= 0 && idx < len(s.cells) {
		return s.cells[idx]
	}
	return NoColor
}

func capturePerimeterSnapshot(buf *Buffer, rect, body Rect) bgSnapshot {
	if body.H == 1 {
		var snap bgSnapshot
		eachPerimeterCell(rect, body, func(x, y int) { snap.addInline(x, y, buf.At(x, y).BG) })
		return snap
	}
	ring := body.X - rect.X + 1
	inner := rect.InsetAll(ring)
	snap := bgSnapshot{rect: rect, ring: ring, full: inner.Empty(), cells: make([]Color, rect.W*rect.H-inner.W*inner.H)}
	eachPerimeterCell(rect, body, func(x, y int) { snap.cells[snap.ringIndex(x, y)] = buf.At(x, y).BG })
	return snap
}

// eachPerimeterCell calls fn for the cells under the perimeter of a surface: its halo and the
// edge of its body, or both ends of one that is a single row.
func eachPerimeterCell(rect, body Rect, fn func(x, y int)) {
	if body.H == 1 {
		fn(body.X, body.Y)
		fn(body.X+body.W-1, body.Y)
		return
	}
	for i := range body.X - rect.X + 1 {
		eachEdge(rect.InsetAll(i), rect, func(x, y int, _ BorderSides) { fn(x, y) })
	}
}

func snapshotCellBG(snapshotBG *bgSnapshot, cx, cy int, fallback Color) Color {
	if c := snapshotBG.at(cx, cy); c.IsSet() && !c.IsDefault() {
		return c
	}
	return fallback
}

func snapshotCellSRGB(snapshotBG *bgSnapshot, cx, cy int, fallback Color) (float64, float64, float64) {
	r, g, b, _ := snapshotCellBG(snapshotBG, cx, cy, fallback).toSRGB()
	return r, g, b
}

func resolveSnapshotRGBBytes(snapshotBG *bgSnapshot, cx, cy int, fb [3]uint8) [3]uint8 {
	if c := snapshotBG.at(cx, cy); c.IsSet() && !c.IsDefault() {
		return [3]uint8{c.R, c.G, c.B}
	}
	return fb
}

func fallbackRGBBytes(fallback Color) [3]uint8 {
	return [3]uint8{fallback.R, fallback.G, fallback.B}
}

func hashPerimeterBG(rect, body Rect, snapshotBG *bgSnapshot, fallback Color) uint64 {
	fb := fallbackRGBBytes(fallback)
	h := fnv64Offset
	eachPerimeterCell(rect, body, func(x, y int) {
		for _, v := range resolveSnapshotRGBBytes(snapshotBG, x, y, fb) {
			h = fnv64Step(h, v)
		}
	})
	return h
}

func isUniformPerimeterBG(rect, body Rect, snapshotBG *bgSnapshot, fallback Color) ([3]uint8, [3]float64, bool) {
	fb := fallbackRGBBytes(fallback)
	first := resolveSnapshotRGBBytes(snapshotBG, rect.X, rect.Y, fb)
	uniform := true
	eachPerimeterCell(rect, body, func(x, y int) {
		uniform = uniform && resolveSnapshotRGBBytes(snapshotBG, x, y, fb) == first
	})
	if !uniform {
		return fb, [3]float64{}, false
	}
	return first, [3]float64{float64(first[0]) / 255.0, float64(first[1]) / 255.0, float64(first[2]) / 255.0}, true
}

// --- Shared SDF Helpers for Tactile Controls ---

type rgbF [3]float64

func okRGB(c Color) rgbF {
	r, g, b, _ := c.toSRGB()
	return rgbF{r, g, b}
}

func mixRGB(a, b rgbF, t float64) rgbF {
	return rgbF{lerpF(a[0], b[0], t), lerpF(a[1], b[1], t), lerpF(a[2], b[2], t)}
}

func lightSpec(nx, ny float64, ml morphLighting) float64 {
	return clamp01(0.5 - 0.5*(nx*ml.lx+ny*ml.ly))
}

func insetWell(dDark, dLit, sigma float64, body, dark, lit rgbF, wd, wl float64) rgbF {
	wDark := gaussianShadowWeight(-dDark, sigma) * wd
	wLit := gaussianShadowWeight(-dLit, sigma) * wl
	return mixRGB(mixRGB(body, dark, wDark), lit, wLit)
}

func raisedKnob(nx, ny float64, ml morphLighting, base, dark, lit rgbF) rgbF {
	spec := lightSpec(nx, ny, ml)
	return mixRGB(mixRGB(base, dark, 0.18*(1-spec)), lit, 0.30*spec)
}

// morphLayer accumulates premultiplied straight-sRGB layers with transmittance t (1 = transparent).
type morphLayer struct {
	r, g, b, t float64
}

func (l *morphLayer) over(c rgbF, a float64) {
	if a <= 0 {
		return
	}
	a = clamp01(a)
	k := 1.0 - a
	l.r = l.r*k + c[0]*a
	l.g = l.g*k + c[1]*a
	l.b = l.b*k + c[2]*a
	l.t *= k
}

func shadeFramebuffer(fb *Framebuffer, shade func(fx, fy float64) (float64, float64, float64)) {
	if !fb.valid() {
		return
	}
	pix := fb.Pix
	w, h := fb.Width, fb.Height
	for y := range h {
		fy := float64(y) + 0.5
		rowOff := y * w * 4
		for x := range w {
			fx := float64(x) + 0.5
			r, g, b := shade(fx, fy)
			off := rowOff + x*4
			pix[off+0] = srgbFloatToByte(r)
			pix[off+1] = srgbFloatToByte(g)
			pix[off+2] = srgbFloatToByte(b)
			pix[off+3] = 255
		}
	}
}

func shadeMorphFramebuffer(fb *Framebuffer, alphaOut bool, canvas rgbF, shade func(fx, fy float64, out *morphLayer)) {
	if !fb.valid() {
		return
	}
	pix := fb.Pix
	w, h := fb.Width, fb.Height
	for y := range h {
		fy := float64(y) + 0.5
		rowOff := y * w * 4
		for x := range w {
			fx := float64(x) + 0.5
			layer := morphLayer{t: 1.0}
			shade(fx, fy, &layer)
			off := rowOff + x*4
			pix[off+0], pix[off+1], pix[off+2], pix[off+3] = resolveMorphRGBA(layer.r, layer.g, layer.b, layer.t, alphaOut, canvas)
		}
	}
}
