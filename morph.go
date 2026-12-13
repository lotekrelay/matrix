package matrix

import (
	"hash/maphash"
	"math"
	"sync"
	"time"
)

// Canonical Neo elevation bounds and defaults.
const (
	MinElevation            = -5
	MaxElevation            = 5
	MinShallowElevation     = -3
	MaxShallowElevation     = 3
	DefaultElevation        = 3
	DefaultHoverElevation   = -1
	DefaultActiveElevation  = -2
	DefaultPressedElevation = -2
)

// CoerceElevation clamps elevation v into [minV, maxV] (defaulting to [-5, +5] if bounds are zero).
func CoerceElevation(v, minV, maxV int) int {
	if minV == 0 && maxV == 0 {
		minV, maxV = MinElevation, MaxElevation
	}
	if minV > maxV {
		minV, maxV = maxV, minV
	}
	return min(maxV, max(minV, v))
}

// ResolveElevation computes the effective elevation given base, hover delta, active override,
// and live hovered / active states, clamped to [-5, +5].
func ResolveElevation(base, hoverDelta, active int, hovered, activeState bool) int {
	eff := CoerceElevation(base, MinElevation, MaxElevation)
	if activeState && active != 0 {
		return CoerceElevation(active, MinElevation, MaxElevation)
	}
	if hovered && hoverDelta != 0 {
		eff = CoerceElevation(eff+hoverDelta, MinElevation, MaxElevation)
	}
	return eff
}

// morphVisual captures the resolved morphonic surface parameters for painting and caching.
type morphVisual struct {
	Elevation    int
	Pressed      bool
	Convex       bool
	Glass        bool
	Filled       bool
	Opaque       bool
	Tinted       bool
	Borderless   bool
	Shadow       bool
	Rounded      Radius
	Role         ColorRole
	Hovered      bool
	Focused      bool
	Active       bool
	Skeleton     bool
	PulsePhase   float64
	Wave         float64
	WaveElev     int
	WaveCoalesce bool
	RenderMode   SurfaceRenderMode
	CustomBG     Color
	CustomFG     Color
	Tween        SurfaceTweenFrom
	TweenT       float64
}

func morphVisualFromStyle(s Style, th Theme) morphVisual {
	return morphVisual{
		Elevation:    CoerceElevation(s.SurfaceElevation, MinElevation, MaxElevation),
		Pressed:      s.SurfacePressed,
		Convex:       s.SurfaceConvex,
		Glass:        s.SurfaceGlass,
		Filled:       s.SurfaceFilled,
		Opaque:       s.SurfaceOpaque,
		Tinted:       s.SurfaceTinted,
		Borderless:   s.SurfaceBorderless,
		Shadow:       s.SurfaceShadow,
		Rounded:      s.SurfaceRadius,
		Role:         s.SurfaceRole,
		Hovered:      s.SurfaceHovered,
		Focused:      s.SurfaceFocused,
		Active:       s.SurfaceActive,
		Skeleton:     s.SurfaceSkeleton,
		PulsePhase:   s.SurfacePulsePhase,
		Wave:         s.SurfaceWave,
		WaveElev:     s.SurfaceWaveElev,
		WaveCoalesce: s.SurfaceWaveCoalesce,
		RenderMode:   th.Render,
		CustomBG:     s.BG,
		CustomFG:     s.FG,
		Tween:        s.SurfaceTween,
		TweenT:       s.SurfaceTweenT,
	}
}

func (v morphVisual) fromVisual() (morphVisual, bool) {
	if !v.Tween.Set || v.TweenT <= 0 || v.TweenT >= 1 {
		return morphVisual{}, false
	}
	cp := v
	cp.Elevation = CoerceElevation(v.Tween.Elevation, MinElevation, MaxElevation)
	cp.Pressed = v.Tween.Pressed
	cp.Hovered = v.Tween.Hovered
	cp.Focused = v.Tween.Focused
	cp.Active = v.Tween.Active
	cp.Tween = SurfaceTweenFrom{}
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
	from, to    SurfaceTweenFrom
	step, steps int
	lastTick    int
}

func surfaceTweenEase(t float64) float64 { return cubicBezierEase(t, 0, 0, 0.58, 1) }

func (st *surfaceTween) advance(target SurfaceTweenFrom, tick int, animate bool) (SurfaceTweenFrom, float64, bool) {
	target.Set = true
	if !st.init || !animate {
		*st = surfaceTween{init: true, to: target, lastTick: tick}
		return SurfaceTweenFrom{}, 0, false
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
		return SurfaceTweenFrom{}, 0, false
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
	return cfg.Elevation != 0 || (cfg.Tween.Set && cfg.Tween.Elevation != 0)
}

func surfaceHasRecess(cfg morphVisual) bool {
	return cfg.Elevation < 0 || (cfg.Tween.Set && cfg.Tween.Elevation < 0)
}

func surfaceIsPlain(vis morphVisual) bool {
	return !vis.Filled && !vis.Tinted && !vis.Glass && !vis.Skeleton && !vis.Opaque && !vis.CustomBG.IsSet()
}

func surfaceWellTone(elev int, th *Theme) Color {
	per := 0.14
	if th.Mode == ModeDark {
		per = 0.21
	}
	return Mix(th.BG, th.ShadowDark, min(0.70, per*float64(absInt(elev))))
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
		sk = sk.Alpha(sk.FloatAlpha() * skeletonPulseOpacity(vis.PulsePhase))
		return sk.BlendOver(th.BG)
	}

	roleCol := th.RoleColor(vis.Role)
	if vis.Filled {
		bg := th.FG
		if vis.Role != RoleDefault {
			bg = roleCol
		}
		if vis.Hovered {
			if th.Mode == ModeDark {
				bg = bg.DeltaL(-0.04)
			} else {
				bg = bg.DeltaL(0.04)
			}
		}
		if vis.Active || vis.Pressed {
			bg = bg.DeltaL(-0.06)
		}
		return bg
	}

	tint := th.FG
	if vis.Role != RoleDefault {
		tint = roleCol
	}
	recessedHover := (vis.Hovered || vis.Active) && vis.Elevation < 0

	if vis.Glass {
		a := th.GlassBG.FloatAlpha()
		switch {
		case vis.Tinted && recessedHover:
			a = th.GlassBGTintedHover.FloatAlpha()
		case vis.Tinted:
			a = th.GlassBGTinted.FloatAlpha()
		case recessedHover:
			a = th.GlassBGHover.FloatAlpha()
		}
		return tint.Alpha(a)
	}

	bg := th.BG
	if recessedHover {
		bg = th.BGHover
	}
	if vis.Tinted {
		amt := 0.02
		if recessedHover {
			amt = 0.03
		}
		bg = Mix(th.BG, tint, amt)
	}
	return bg
}

func surfaceTextColor(vis morphVisual, th *Theme) Color {
	if vis.CustomFG.IsSet() {
		return vis.CustomFG
	}
	if vis.Skeleton {
		return surfaceInteriorBG(vis, th)
	}
	if vis.Filled {
		bg := surfaceInteriorBG(vis, th)
		l, _, _, _ := bg.ToOKLCH()
		if l < 0.62 {
			return NeoWhiteSoft
		}
		return NeoGrey
	}
	activeMix := func(c Color) Color {
		if th.Mode == ModeDark {
			return Mix(c, NeoBlack, 0.10)
		}
		return Mix(c, NeoWhite, 0.10)
	}
	if vis.Role != RoleDefault {
		col := th.RoleColor(vis.Role)
		if vis.Active {
			return activeMix(col)
		}
		if vis.Hovered {
			if th.Mode == ModeDark {
				col = col.DeltaL(-0.075)
			} else {
				col = col.DeltaL(0.075)
			}
		}
		return col
	}
	if vis.Active {
		return th.FGActive
	}
	if vis.Hovered {
		return th.FGHover
	}
	return th.FG
}

type morphLighting struct {
	canvasOK  Color
	bodyOK    Color
	lightPeak Color
	darkPeak  Color
	rimLit    Color
	rimDark   Color
	rimMid    Color
	lx, ly    float64
	elevNorm  float64
	isInset   bool
	isRaised  bool
	isFlat    bool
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

func resolveMorphLighting(cfg morphVisual, bgOK Color, th *Theme, src LightSource) morphLighting {
	absE := absInt(cfg.Elevation)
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

	ml := morphLighting{
		canvasOK:  th.BG,
		bodyOK:    bgOK,
		lightPeak: lightPeak,
		darkPeak:  darkPeak,
		lx:        lx,
		ly:        ly,
		elevNorm:  elevNorm,
		isInset:   cfg.Elevation < 0 && !cfg.Pressed,
		isRaised:  cfg.Elevation > 0,
		isFlat:    cfg.Elevation == 0,
	}

	roleCol := th.RoleColor(cfg.Role)
	bgL, _, _, _ := bgOK.ToOKLCH()

	switch {
	case cfg.Filled:
		ml.rimLit = bgOK.DeltaL(0.14 + 0.08*elevNorm)
		ml.rimDark = bgOK.DeltaL(-0.14 - 0.08*elevNorm)
		if bgL > 0.84 {
			ml.rimLit = NeoWhite
		}
		if cfg.Focused {
			ml.rimLit = Mix(ml.rimLit, NeoWhite, 0.35)
		}
		ml.rimMid = bgOK
	case cfg.Pressed && cfg.Elevation < 0:
		ml.rimLit = Mix(bgOK, lightPeak, 0.72)
		ml.rimDark = Mix(bgOK, darkPeak, 0.85)
		ml.rimMid = Mix(ml.rimLit, ml.rimDark, 0.5)
	case ml.isInset:
		depthStr := 0.62 + 0.38*elevNorm
		ml.rimDark = Mix(bgOK, darkPeak, clamp01(depthStr))
		ml.rimLit = Mix(bgOK, lightPeak, clamp01(depthStr*0.95))
		ml.rimMid = Mix(ml.rimLit, ml.rimDark, 0.5)
	default:
		rimStr := 0.32 + 0.30*elevNorm
		ml.rimLit = Mix(bgOK, lightPeak, clamp01(rimStr))
		ml.rimDark = Mix(bgOK, darkPeak, clamp01(rimStr*0.88))
		ml.rimMid = bgOK
	}

	if cfg.Role != RoleDefault && !cfg.Filled && !cfg.Glass {
		ml.rimLit = Mix(ml.rimLit, roleCol, 0.22)
		ml.rimDark = Mix(ml.rimDark, roleCol, 0.22)
		ml.rimMid = Mix(ml.rimMid, roleCol, 0.16)
	}
	if cfg.Focused && !cfg.Filled && !cfg.Glass {
		ml.rimLit = Mix(ml.rimLit, th.Primary, 0.58)
		ml.rimDark = Mix(ml.rimDark, th.Primary, 0.58)
		ml.rimMid = Mix(ml.rimMid, th.Primary, 0.58)
	}

	return ml
}

func isCompactCapsule(rect, body Rect) bool {
	return body.H == 3 && body.X == rect.X && body.W >= 3
}

func sdRoundedBox(px, py, cx, cy, hx, hy, r float64) float64 {
	qx := math.Abs(px-cx) - (hx - r)
	qy := math.Abs(py-cy) - (hy - r)
	outside := math.Hypot(max(qx, 0), max(qy, 0))
	inside := min(max(qx, qy), 0)
	return outside + inside - r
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
		px = 1.5 * scale
	case RadiusSM:
		px = 6.0 * scale
	case RadiusLG:
		px = 16.0 * scale
	case RadiusPill:
		px = 32.0 * scale
	default: // RadiusMD
		px = 8.0 * scale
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
		r, g, b, a := c.ToSRGB()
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
			r, g, b, ca := c.ToSRGB()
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

func physicalCellPixels(caps Capabilities) (int, int) {
	cw, ch := caps.CellWidthPx, caps.CellHeightPx
	if cw <= 0 {
		cw = 10
	}
	if ch <= 0 {
		ch = 20
	}
	return cw, ch
}

func computeMorphPixelGeometry(rect, body Rect, cfg morphVisual, physCW, physCH int, proto GraphicsMode) morphPixelGeometry {
	fcw, fch := float64(physCW), float64(physCH)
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
	vx, vy                         [4]float64
	tw                             [4]float64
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

func clampF(v, lo, hi float64) float64 {
	if hi < lo {
		hi = lo
	}
	return min(hi, max(lo, v))
}

func newMorphColorTable(cfg morphVisual, ml morphLighting, th *Theme, g *morphPixelGeometry) morphColorTable {
	bR, bG, bB, bodyA := ml.bodyOK.ToSRGB()
	ct := morphColorTable{bR: bR, bG: bG, bB: bB, bodyA: bodyA, lx: ml.lx, ly: ml.ly}

	topLeft := ml.lx < 0 && ml.ly < 0
	ct.layers = surfaceShadows(cfg, topLeft, th, g.scale, g.cw, g.ch)
	canvasR, canvasG, canvasB, _ := th.BG.ToSRGB()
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
			ct.outer[i] = fitShadow(*l, g.hx, g.hy, g.radius, l.off, l.sigma, dir, ml.lx, ml.ly, g.padX, g.padY, outerStrength[i], shadowEdgeLevels, shadowNearEdgeLevels, shadowSoftSigma*g.scale)
		} else {
			ct.hasInner = true
			ct.vx[i] = -ml.lx * l.off * dir
			ct.vy[i] = -ml.ly * l.off * dir
			ct.tw[i] = clampF(1.7*l.sigma, 1.5, g.inRoom)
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
					f := fitShadow(l, ct.waveHX[k], ct.waveHY[k], ct.waveR[k], l.off*sc, l.sigma*sc, dir, ml.lx, ml.ly, g.padX-gx, g.padY-gy, strength[i]*alphaSum, waveEdgeLevels, waveNearEdgeLevels, shadowSoftSigma*g.scale)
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
			mode, rim = fromMode, fromRim.Alpha(fromRim.FloatAlpha()*(1-e))
		default:
			rim = rim.Alpha(rim.FloatAlpha() * e)
		}
		if from.Focused != cfg.Focused {
			if cfg.Focused {
				focus = focus.Alpha(focus.FloatAlpha() * e)
			} else {
				focus = th.BorderFocused.Alpha(th.BorderFocused.FloatAlpha() * (1 - e))
			}
		}
	}
	if mode != rimNone && rim.FloatAlpha() > 0 {
		ct.rimMode = mode
		ct.rimR, ct.rimG, ct.rimB, ct.rimA = premultipliedSRGB(rim)
	}
	if focus.FloatAlpha() > 0 {
		ct.focusR, ct.focusG, ct.focusB, ct.focusA = premultipliedSRGB(focus)
	}
	return ct
}

func premultipliedSRGB(c Color) (r, g, b, a float64) {
	r, g, b, a = c.toSRGBRaw()
	return clamp01(r * a), clamp01(g * a), clamp01(b * a), a
}

func resolveSurfaceRim(cfg morphVisual, th *Theme) (uint8, Color) {
	if cfg.Borderless || cfg.Skeleton {
		return rimNone, Transparent
	}
	switch {
	case cfg.Glass && cfg.Elevation == 0:
		if cfg.Hovered {
			return rimAll, th.GlassBorderFlatHighlight
		}
		return rimAll, th.GlassBorderFlat
	case cfg.Glass && cfg.Elevation > 0 && !cfg.Convex:
		return rimLit, th.GlassBorder
	case cfg.Opaque && cfg.Elevation > 0 && !cfg.Convex:
		return rimLit, th.FilledBorder
	case cfg.Elevation == 0:
		cur := th.FG
		if cfg.Role != RoleDefault && !cfg.Filled {
			cur = th.RoleColor(cfg.Role)
		}
		a := th.Border.FloatAlpha()
		if cfg.Hovered {
			a = th.BorderHighlight.FloatAlpha()
		}
		return rimAll, cur.Alpha(a)
	}
	return rimNone, Transparent
}

func surfaceShadows(cfg morphVisual, topLeft bool, th *Theme, scale, cellW, cellH float64) morphShadows {
	if cfg.Skeleton {
		return morphShadows{}
	}
	to := resolveMorphShadows(cfg.Elevation, cfg.Pressed, cfg.Convex, cfg.Glass, topLeft, th, scale, cellW, cellH)
	from, ok := cfg.fromVisual()
	if !ok {
		return to
	}
	a := resolveMorphShadows(from.Elevation, from.Pressed, from.Convex, from.Glass, topLeft, th, scale, cellW, cellH)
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
	grow = 1 - cubicBezierEase(p, 0, 0, 0.58, 1)
	if p < 0.75 {
		return grow, cubicBezierEase(p/0.75, 0, 0, 0.58, 1)
	}
	return grow, 1 - cubicBezierEase((p-0.75)/0.25, 0, 0, 0.58, 1)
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
	qx := math.Abs(px-cx) - (hx - r)
	qy := math.Abs(py-cy) - (hy - r)
	if sx == sy {
		return gaussianShadowWeight(math.Hypot(max(qx, 0), max(qy, 0))+min(max(qx, qy), 0)-r, sx)
	}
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
		iR, iG, iB, iT = ct.bR*ct.bodyA, ct.bG*ct.bodyA, ct.bB*ct.bodyA, 1-ct.bodyA

		if ct.hasInner {
			dxIn := max(0.0, max(g.innerX0-px, px-g.innerX1))
			dyIn := max(0.0, max(g.innerY0-py, py-g.innerY1))
			band := min(g.inRoom+d, max(dxIn, dyIn))
			if band > 0 {
				for i := 2; i < 4; i++ {
					l := &ct.layers[i]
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

func lerpF(a, b, t float64) float64 {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return a + (b-a)*t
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
	h := uint32(2166136261)
	for _, v := range [5]uint32{uint32(rect.X), uint32(rect.Y), uint32(rect.W), uint32(rect.H), stripIdx + 17} {
		h ^= v
		h *= 16777619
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

func surfaceBodyRect(rect Rect, cfg morphVisual) Rect {
	halo := 0
	minDim := 5
	if cfg.Borderless {
		minDim = 3
	}
	if cfg.Shadow && rect.W >= minDim && rect.H >= minDim {
		halo = 1
	}
	return Rect{
		X: rect.X + halo,
		Y: rect.Y + halo,
		W: rect.W - 2*halo,
		H: rect.H - 2*halo,
	}
}

func surfaceBodyColor(cfg morphVisual, body Rect, th *Theme) Color {
	if body.H == 1 && cfg.Borderless && cfg.Elevation < 0 && surfaceIsPlain(cfg) {
		return surfaceWellTone(cfg.Elevation, th)
	}
	return surfaceInteriorBG(cfg, th)
}

// morphOcclusionRect returns the opaque terminal cell interior of a floating morphonic surface
// so lower Kitty/Sixel placements are split cleanly around crisp text while straight-alpha
// Kitty perimeter shadow strips blend translucently over whatever lies behind them.
func morphOcclusionRect(buf *Buffer, rect Rect, st Style, th Theme) Rect {
	if buf == nil || rect.Empty() || !st.Morph {
		return rect
	}
	cfg := morphVisualFromStyle(st, th)
	proto, native := isNativePixelProto(cfg.RenderMode, buf.Caps)
	if !native || proto != GraphicsKitty {
		return rect
	}
	body := surfaceBodyRect(rect, cfg)
	if body.Empty() {
		return Rect{}
	}
	if cfg.Borderless && surfaceIsPlain(cfg) {
		switch {
		case !surfaceHasRelief(cfg), body.H == 2:
			return Rect{}
		case body.H == 1 && !surfaceHasRecess(cfg):
			return Rect{}
		}
	}
	inner, _ := surfacePixelInterior(rect, body, cfg)
	return inner
}

func paintMorphSurface(buf *Buffer, rect Rect, st Style, th Theme) {
	if buf == nil || rect.Empty() {
		return
	}
	cfg := morphVisualFromStyle(st, th)
	body := surfaceBodyRect(rect, cfg)
	if body.Empty() {
		return
	}
	if _, native := isNativePixelProto(cfg.RenderMode, buf.Caps); !native || cfg.TweenT <= 0 || cfg.TweenT >= 1 {
		cfg.Tween = SurfaceTweenFrom{}
		cfg.TweenT = 0
	}

	snap := capturePerimeterSnapshot(buf, rect, body, cfg)
	bgOK := surfaceBodyColor(cfg, body, &th)
	if from, ok := cfg.fromVisual(); ok {
		bgFrom := surfaceBodyColor(from, body, &th)
		if body.H == 1 && cfg.Borderless && surfaceIsPlain(cfg) {
			switch {
			case from.Elevation >= 0 && cfg.Elevation < 0:
				bgFrom = bgOK.Alpha(0)
			case from.Elevation < 0 && cfg.Elevation >= 0:
				bgOK = bgFrom.Alpha(0)
			}
		}
		bgOK = Mix(bgFrom, bgOK, surfaceTweenEase(cfg.TweenT))
	}

	paintSurfaceInterior(buf, rect, body, cfg, bgOK, &th, th.Light)
	paintUnifiedMorphonicPerimeter(buf, rect, body, cfg, bgOK, &th, th.Light, &snap)
}

func paintSurfaceInterior(buf *Buffer, rect, body Rect, cfg morphVisual, bgOK Color, th *Theme, src LightSource) {
	proto, useNativePixel := isNativePixelProto(cfg.RenderMode, buf.Caps)
	fill := body
	if useNativePixel && proto == GraphicsKitty {
		if inner, ok := surfacePixelInterior(rect, body, cfg); ok {
			fill = inner
		}
	}

	if cfg.Borderless && surfaceIsPlain(cfg) {
		switch {
		case !surfaceHasRelief(cfg):
			return
		case body.H == 1:
			if surfaceHasRecess(cfg) {
				buf.FillRect(fill, bgOK, ' ')
			}
			return
		case body.H == 2:
			return
		}
	}
	if fill.Empty() {
		return
	}

	if !useNativePixel && body.H > 1 && !cfg.Filled && !cfg.Skeleton && !(cfg.Convex && cfg.Elevation > 0) {
		if isCompactCapsule(rect, body) {
			buf.FillRect(Rect{X: body.X, Y: body.Y + 1, W: body.W, H: 1}, th.BG, ' ')
			return
		}
		buf.FillRect(body, th.BG, ' ')
		return
	}

	if isCompactCapsule(rect, body) && !(cfg.Convex && cfg.Elevation > 0 && !useNativePixel) {
		fill = fill.Intersect(Rect{X: body.X, Y: body.Y + 1, W: body.W, H: 1})
		if fill.Empty() {
			return
		}
	}

	if cfg.Glass {
		clipped := fill.Intersect(buf.Clip())
		if clipped.Empty() {
			return
		}
		for y := clipped.Y; y < clipped.Y+clipped.H; y++ {
			for x := clipped.X; x < clipped.X+clipped.W; x++ {
				cur := buf.At(x, y)
				buf.SetCell(x, y, Cell{
					Rune:  ' ',
					Width: 1,
					FG:    cur.FG,
					BG:    bgOK.BlendOver(cur.BG),
				})
			}
		}
		return
	}

	if !useNativePixel && cfg.Convex && cfg.Elevation > 0 && !cfg.Skeleton {
		area := body.Intersect(buf.Clip())
		if area.Empty() {
			return
		}
		ml := resolveMorphLighting(cfg, bgOK, th, src)
		toLight, toDark := newSRGBMix(bgOK, ml.lightPeak), newSRGBMix(bgOK, ml.darkPeak)
		strength := float64(cfg.Elevation) / float64(MaxElevation)
		denomX := float64(max(1, rect.W))
		denomY := float64(max(1, rect.H))
		for y := area.Y; y < area.Y+area.H; y++ {
			ny := (float64(y-rect.Y) + 0.5) / denomY
			for x := area.X; x < area.X+area.W; x++ {
				nx := (float64(x-rect.X) + 0.5) / denomX
				var dist float64
				switch src {
				case LightTopRight:
					dist = 0.5*(1.0-nx) + 0.5*ny
				case LightBottomRight:
					dist = 0.5*(1.0-nx) + 0.5*(1.0-ny)
				case LightBottomLeft:
					dist = 0.5*nx + 0.5*(1.0-ny)
				default:
					dist = 0.5*nx + 0.5*ny
				}
				cellOK := bgOK
				if dist < 0.5 {
					cellOK = toLight.at((0.5 - dist) * 0.42 * strength)
				} else if dist > 0.5 {
					cellOK = toDark.at((dist - 0.5) * 0.36 * strength)
				}
				buf.SetCell(x, y, Cell{Rune: ' ', Width: 1, FG: DefaultColor, BG: cellOK})
			}
		}
		return
	}

	buf.FillRect(fill, bgOK, ' ')
}

func paintUnifiedMorphonicPerimeter(buf *Buffer, rect, body Rect, cfg morphVisual, bgOK Color, th *Theme, src LightSource, snapshotBG *bgSnapshot) {
	if buf == nil || rect.Empty() || body.Empty() || !surfaceDrawsPerimeter(body, cfg) {
		return
	}
	proto, useNativePixel := isNativePixelProto(cfg.RenderMode, buf.Caps)
	if useNativePixel {
		paintNativePixelPerimeter(buf, rect, body, cfg, bgOK, th, src, snapshotBG, proto)
		return
	}
	ml := resolveMorphLighting(cfg, bgOK, th, src)
	paintCurvedTextPerimeter(buf, rect, body, cfg, ml, th, snapshotBG)
}

func paintNativePixelPerimeter(buf *Buffer, rect, body Rect, cfg morphVisual, bgOK Color, th *Theme, src LightSource, snapshotBG *bgSnapshot, proto GraphicsMode) {
	bufCW, bufCH := subcellDimensions(proto, buf.Caps)
	physCW, physCH := physicalCellPixels(buf.Caps)
	halo := body.X - rect.X
	if _, ok := surfacePixelInterior(rect, body, cfg); !ok {
		return
	}

	alpha := proto == GraphicsKitty
	var bgBytes [3]uint8
	var uniformBGRGB [3]float64
	uniformBG := true
	if !alpha {
		bgBytes, uniformBGRGB, uniformBG = isUniformPerimeterBG(rect, body, cfg, snapshotBG, th.BG)
	}

	cacheKey := surfaceStripCacheKey{
		rectW:   rect.W,
		rectH:   rect.H,
		bodyW:   body.W,
		bodyH:   body.H,
		halo:    halo,
		vis:     makeSurfaceVisualKey(cfg),
		pal:     themeCacheKeyOf(th),
		src:     src,
		proto:   proto,
		bufCW:   bufCW,
		bufCH:   bufCH,
		physCW:  physCW,
		physCH:  physCH,
		uniform: uniformBG,
	}
	switch {
	case alpha:
	case uniformBG:
		cacheKey.bgRGB = bgBytes
	default:
		cacheKey.bgHash = hashPerimeterBG(rect, body, snapshotBG, th.BG)
	}

	if body.H == 1 {
		leftRect := Rect{X: body.X, Y: body.Y, W: 1, H: 1}
		rightRect := Rect{X: body.X + body.W - 1, Y: body.Y, W: 1, H: 1}
		set, ok := getCachedSurfaceStrips(cacheKey)
		if !ok {
			ml := resolveMorphLighting(cfg, bgOK, th, src)
			set = surfaceStripSet{strips: [4]cachedPixelStrip{
				0: newCachedPixelStrip(buildMorphCap(body, cfg, ml, th, snapshotBG, alpha, uniformBG, uniformBGRGB, false, bufCW, bufCH, physCW, physCH)),
				1: newCachedPixelStrip(buildMorphCap(body, cfg, ml, th, snapshotBG, alpha, uniformBG, uniformBGRGB, true, bufCW, bufCH, physCW, physCH)),
			}}
			putCachedSurfaceStrips(cacheKey, set)
		}
		if set.strips[0].pb != nil {
			buf.DrawImagePrehashed(surfaceStripID(rect, 10), leftRect, set.strips[0].pb, set.strips[0].hash, proto)
		}
		if set.strips[1].pb != nil {
			buf.DrawImagePrehashed(surfaceStripID(rect, 11), rightRect, set.strips[1].pb, set.strips[1].hash, proto)
		}
		return
	}

	topRows := halo + 1
	botRows := halo + 1
	leftCols := halo + 1
	rightCols := halo + 1

	topStrip := Rect{X: rect.X, Y: rect.Y, W: rect.W, H: topRows}
	botStrip := Rect{X: rect.X, Y: rect.Y + rect.H - botRows, W: rect.W, H: botRows}
	midH := rect.H - topRows - botRows
	leftStrip := Rect{X: rect.X, Y: rect.Y + topRows, W: leftCols, H: midH}
	rightStrip := Rect{X: rect.X + rect.W - rightCols, Y: rect.Y + topRows, W: rightCols, H: midH}

	set, ok := getCachedSurfaceStrips(cacheKey)
	if !ok {
		ml := resolveMorphLighting(cfg, bgOK, th, src)
		geom := computeMorphPixelGeometry(rect, body, cfg, physCW, physCH, proto)
		ct := newMorphColorTable(cfg, ml, th, &geom)
		sb := stripBuilder{
			rect: rect, geom: &geom, ct: &ct, snapshotBG: snapshotBG, fallback: th.BG,
			uniform: uniformBG, uniformRGB: uniformBGRGB,
			bufCW: bufCW, bufCH: bufCH, physCW: physCW, physCH: physCH, spanRows: topRows,
		}
		set.strips[0] = newCachedPixelStrip(sb.build(topStrip, true))
		set.strips[1] = newCachedPixelStrip(sb.build(botStrip, true))
		if midH > 0 {
			set.strips[2] = newCachedPixelStrip(sb.build(leftStrip, false))
			set.strips[3] = newCachedPixelStrip(sb.build(rightStrip, false))
		}
		putCachedSurfaceStrips(cacheKey, set)
	}
	if set.strips[0].pb != nil {
		buf.DrawImagePrehashed(surfaceStripID(rect, 0), topStrip, set.strips[0].pb, set.strips[0].hash, proto)
	}
	if set.strips[1].pb != nil {
		buf.DrawImagePrehashed(surfaceStripID(rect, 1), botStrip, set.strips[1].pb, set.strips[1].hash, proto)
	}
	if midH > 0 {
		if set.strips[2].pb != nil {
			buf.DrawImagePrehashed(surfaceStripID(rect, 2), leftStrip, set.strips[2].pb, set.strips[2].hash, proto)
		}
		if set.strips[3].pb != nil {
			buf.DrawImagePrehashed(surfaceStripID(rect, 3), rightStrip, set.strips[3].pb, set.strips[3].hash, proto)
		}
	}
}

type stripBuilder struct {
	rect           Rect
	geom           *morphPixelGeometry
	ct             *morphColorTable
	snapshotBG     *bgSnapshot
	fallback       Color
	uniform        bool
	uniformRGB     [3]float64
	bufCW, bufCH   int
	physCW, physCH int
	spanRows       int
}

func (sb *stripBuilder) sideSpan(strip Rect) (ref, end int) {
	geom := sb.geom
	marginPy := geom.padY + geom.radius + float64(strip.W)*geom.cw + sb.ct.maxReach + geom.ch + 4.0
	midY0 := int(math.Ceil(marginPy / (float64(sb.physCH) / float64(sb.bufCH))))
	startRow := (strip.Y - sb.rect.Y) * sb.bufCH
	ref = max(0, midY0-startRow)
	end = min(strip.H*sb.bufCH, sb.rect.H*sb.bufCH-midY0-startRow)
	return ref, end
}

func (sb *stripBuilder) build(strip Rect, horizSpan bool) *Framebuffer {
	if strip.Empty() {
		return nil
	}
	geom, ct := sb.geom, sb.ct
	pb := NewFramebuffer(strip.W*sb.bufCW, strip.H*sb.bufCH)
	if sb.uniform {
		relStartX := float64(strip.X-sb.rect.X) * float64(sb.physCW)
		relStartY := float64(strip.Y-sb.rect.Y) * float64(sb.physCH)
		stepX := float64(sb.physCW) / float64(sb.bufCW)
		stepY := float64(sb.physCH) / float64(sb.bufCH)
		put := func(off int, r, g, b, a uint8) {
			pb.Pix[off+0] = r
			pb.Pix[off+1] = g
			pb.Pix[off+2] = b
			pb.Pix[off+3] = a
		}
		raster := func(sy, sx0, sx1 int) {
			py := relStartY + (float64(sy)+0.5)*stepY
			dstRow := sy * pb.Width * 4
			for sx := sx0; sx < sx1; sx++ {
				px := relStartX + (float64(sx)+0.5)*stepX
				r, g, b, a := evalMorphPixel(px, py, geom, ct, sb.uniformRGB)
				put(dstRow+sx*4, r, g, b, a)
			}
		}

		if horizSpan {
			marginPx := geom.padX + geom.radius + float64(sb.spanRows)*geom.ch + ct.maxReach + geom.cw + 4.0
			midX0 := int(math.Ceil(marginPx / stepX))
			midX1 := pb.Width - midX0
			if midX0 > 0 && midX1 > midX0+4 && midX1 < pb.Width {
				for sy := range pb.Height {
					raster(sy, 0, midX0+1)
					dstRow := sy * pb.Width * 4
					refOff := dstRow + midX0*4
					r0, g0, b0, a0 := pb.Pix[refOff], pb.Pix[refOff+1], pb.Pix[refOff+2], pb.Pix[refOff+3]
					for sx := midX0 + 1; sx < midX1; sx++ {
						put(dstRow+sx*4, r0, g0, b0, a0)
					}
					raster(sy, midX1, pb.Width)
				}
				return pb
			}
		}

		if !horizSpan {
			if ref, end := sb.sideSpan(strip); end > ref+4 {
				rowBytes := pb.Width * 4
				refRow := pb.Pix[ref*rowBytes : (ref+1)*rowBytes]
				for sy := range pb.Height {
					if sy > ref && sy < end {
						copy(pb.Pix[sy*rowBytes:(sy+1)*rowBytes], refRow)
						continue
					}
					raster(sy, 0, pb.Width)
				}
				return pb
			}
		}

		for sy := range pb.Height {
			raster(sy, 0, pb.Width)
		}
		return pb
	}

	for cy := range strip.H {
		relCellY := (strip.Y + cy) - sb.rect.Y
		for cx := range strip.W {
			relCellX := (strip.X + cx) - sb.rect.X
			cR, cG, cB := snapshotCellSRGB(sb.snapshotBG, strip.X+cx, strip.Y+cy, sb.fallback)
			bgRGB := [3]float64{cR, cG, cB}
			for sy := range sb.bufCH {
				py := (float64(relCellY) + (float64(sy)+0.5)/float64(sb.bufCH)) * float64(sb.physCH)
				dstRow := (cy*sb.bufCH + sy) * pb.Width * 4
				for sx := range sb.bufCW {
					px := (float64(relCellX) + (float64(sx)+0.5)/float64(sb.bufCW)) * float64(sb.physCW)
					r, gr, b, a := evalMorphPixel(px, py, geom, ct, bgRGB)
					off := dstRow + (cx*sb.bufCW+sx)*4
					pb.Pix[off+0] = r
					pb.Pix[off+1] = gr
					pb.Pix[off+2] = b
					pb.Pix[off+3] = a
				}
			}
		}
	}
	return pb
}

func buildMorphCap(body Rect, cfg morphVisual, ml morphLighting, th *Theme, snapshotBG *bgSnapshot, alpha, uniformBG bool, uniformRGB [3]float64, isRight bool, bufCW, bufCH, physCW, physCH int) *Framebuffer {
	pb := NewFramebuffer(bufCW, bufCH)
	fcw, fch := float64(physCW), float64(physCH)
	rad := fch * 0.5
	capCX := fcw
	cellX := body.X
	if isRight {
		capCX = 0
		cellX = body.X + body.W - 1
	}
	capCY := fch * 0.5
	kx := rad / max(1.0, fcw*0.90)

	canvas := uniformRGB
	if !alpha && !uniformBG {
		canvas[0], canvas[1], canvas[2] = snapshotCellSRGB(snapshotBG, cellX, body.Y, th.BG)
	}
	bR, bG, bB, bodyA := ml.bodyOK.ToSRGB()
	bodyA = clamp01(bodyA)

	sd := func(x, y float64) float64 {
		dx := x - capCX
		if (dx < 0) != isRight && dx != 0 {
			return math.Hypot(dx*kx, y-capCY) - rad
		}
		return math.Abs(y-capCY) - rad
	}

	var layers morphShadows
	if surfaceHasRecess(cfg) {
		layers = surfaceShadows(cfg, ml.lx < 0 && ml.ly < 0, th, fch/16.0, fcw, fch)
	}

	for sy := range bufCH {
		py := ((float64(sy) + 0.5) / float64(bufCH)) * fch
		rowOff := sy * bufCW * 4
		for sx := range bufCW {
			px := ((float64(sx) + 0.5) / float64(bufCW)) * fcw
			d := sd(px, py)
			cov := clamp01(0.5 - d)
			var iR, iG, iB float64
			iT := 1.0
			if cov > 0 {
				iR, iG, iB, iT = bR*bodyA, bG*bodyA, bB*bodyA, 1-bodyA
				seam := math.Abs(px - capCX)
				for i := 2; i < 4; i++ {
					l := &layers[i]
					if l.a <= 0 {
						continue
					}
					dir := 1.0
					if i == 2 {
						dir = -1.0
					}
					dl := sd(px+ml.lx*l.off*dir, py+ml.ly*l.off*dir) + l.spread
					w := gaussianShadowWeight(-dl, l.sigma) * l.a * smoothstep01(0, clampF(1.7*l.sigma, 1.5, fcw*0.9), seam)
					k1 := 1 - w
					iR, iG, iB, iT = iR*k1+l.r*w, iG*k1+l.g*w, iB*k1+l.b*w, iT*k1
				}
			}
			off := rowOff + sx*4
			pb.Pix[off+0], pb.Pix[off+1], pb.Pix[off+2], pb.Pix[off+3] =
				resolveMorphRGBA(iR*cov, iG*cov, iB*cov, 1+(iT-1)*cov, alpha, canvas)
		}
	}
	return pb
}

func paintCurvedTextPerimeter(buf *Buffer, rect, body Rect, cfg morphVisual, ml morphLighting, th *Theme, snapshotBG *bgSnapshot) {
	canvasCol := th.BG
	topLit := ml.ly < 0
	leftLit := ml.lx < 0

	if body.H == 1 {
		if body.W < 2 {
			return
		}
		pillOK := ml.bodyOK
		if cfg.Glass {
			bgSnap := snapshotCellOK(snapshotBG, body.X+1, body.Y, th.BG)
			pillOK = pillOK.BlendOver(bgSnap)
		}
		leftBG := snapshotCellBG(snapshotBG, body.X, body.Y, canvasCol)
		rightBG := snapshotCellBG(snapshotBG, body.X+body.W-1, body.Y, canvasCol)
		buf.SetCell(body.X, body.Y, Cell{Rune: '', Width: 1, FG: pillOK, BG: leftBG})
		buf.SetCell(body.X+body.W-1, body.Y, Cell{Rune: '', Width: 1, FG: pillOK, BG: rightBG})
		return
	}

	x0, y0 := body.X, body.Y
	x1, y1 := body.X+body.W-1, body.Y+body.H-1
	if x1 <= x0 || y1 <= y0 {
		return
	}

	if isCompactCapsule(rect, body) && ml.isInset && !cfg.Filled && !cfg.Tinted && !cfg.Glass && isNestedInsideHorizBar(buf, body) {
		midY := y0 + 1
		wellStr := 0.24
		if th.Mode == ModeDark {
			wellStr = 0.42
		}
		wellCol := Mix(th.BG, ml.darkPeak, wellStr)
		clip := buf.Clip()
		for x := x0 + 1; x < x1; x++ {
			if !clip.Contains(x, midY) {
				continue
			}
			cur := buf.At(x, midY)
			buf.SetCell(x, midY, Cell{Rune: cur.Rune, Grapheme: cur.Grapheme, Width: max(1, cur.Width), FG: cur.FG, BG: wellCol, Attrs: cur.Attrs})
		}
		lBG := snapshotCellBG(snapshotBG, x0, midY, canvasCol)
		rBG := snapshotCellBG(snapshotBG, x1, midY, canvasCol)
		buf.SetCell(x0, midY, Cell{Rune: '', Width: 1, FG: wellCol, BG: lBG})
		buf.SetCell(x1, midY, Cell{Rune: '', Width: 1, FG: wellCol, BG: rBG})
		return
	}

	bodyOK := ml.bodyOK
	if cfg.Glass {
		bodyOK = bodyOK.BlendOver(th.BG)
	}

	if cfg.Filled || cfg.Skeleton {
		paintSolidFilledBlock(buf, body, cfg, ml, th, snapshotBG)
		return
	}

	if ml.isFlat || (cfg.Glass && cfg.Elevation == 0) {
		rimOK := th.Border.BlendOver(th.BG)
		if cfg.Glass {
			rimOK = th.GlassBorderFlat.BlendOver(th.BG)
		} else if cfg.Hovered {
			rimOK = th.BorderHighlight.BlendOver(th.BG)
		}
		if cfg.Tinted || cfg.Role != RoleDefault {
			roleCol := th.RoleColor(cfg.Role)
			if cfg.Role == RoleDefault {
				roleCol = th.Primary
			}
			rimOK = Mix(rimOK, roleCol, 0.72)
		}
		if cfg.Focused {
			rimOK = th.Primary
		}
		putRim := func(cx, cy int, ch rune) {
			buf.SetCell(cx, cy, Cell{Rune: ch, Width: 1, FG: rimOK, BG: snapshotCellBG(snapshotBG, cx, cy, canvasCol)})
		}
		putRim(x0, y0, '╭')
		putRim(x1, y0, '╮')
		putRim(x0, y1, '╰')
		putRim(x1, y1, '╯')
		for x := x0 + 1; x < x1; x++ {
			putRim(x, y0, '─')
			putRim(x, y1, '─')
		}
		for y := y0 + 1; y < y1; y++ {
			putRim(x0, y, '│')
			putRim(x1, y, '│')
		}
		return
	}

	if cfg.Glass {
		paintCurvedTextGlass(buf, rect, body, cfg, ml, th, bodyOK, snapshotBG)
		return
	}

	paintDirectionalBezierSurface(buf, body, cfg, ml, th, topLit, leftLit, snapshotBG)
}

func paintSolidFilledBlock(buf *Buffer, body Rect, cfg morphVisual, ml morphLighting, th *Theme, snapshotBG *bgSnapshot) {
	canvasCol := th.BG
	x0, y0 := body.X, body.Y
	x1, y1 := body.X+body.W-1, body.Y+body.H-1

	fillOK := ml.bodyOK
	if cfg.Focused {
		if th.Mode == ModeDark {
			fillOK = fillOK.DeltaL(0.05)
		} else {
			fillOK = fillOK.DeltaL(-0.04)
		}
	}

	inner := Rect{X: x0 + 1, Y: y0 + 1, W: x1 - x0 - 1, H: y1 - y0 - 1}.Intersect(buf.Clip())
	for y := inner.Y; y < inner.Y+inner.H; y++ {
		for x := inner.X; x < inner.X+inner.W; x++ {
			cur := buf.At(x, y)
			buf.SetCell(x, y, Cell{Rune: cur.Rune, Grapheme: cur.Grapheme, Width: max(1, cur.Width), FG: cur.FG, BG: fillOK, Attrs: cur.Attrs})
		}
	}

	buf.SetCell(x0, y0, Cell{Rune: '▗', Width: 1, FG: fillOK, BG: snapshotCellBG(snapshotBG, x0, y0, canvasCol)})
	buf.SetCell(x1, y0, Cell{Rune: '▖', Width: 1, FG: fillOK, BG: snapshotCellBG(snapshotBG, x1, y0, canvasCol)})
	buf.SetCell(x0, y1, Cell{Rune: '▝', Width: 1, FG: fillOK, BG: snapshotCellBG(snapshotBG, x0, y1, canvasCol)})
	buf.SetCell(x1, y1, Cell{Rune: '▘', Width: 1, FG: fillOK, BG: snapshotCellBG(snapshotBG, x1, y1, canvasCol)})

	for x := x0 + 1; x < x1; x++ {
		buf.SetCell(x, y0, Cell{Rune: '▄', Width: 1, FG: fillOK, BG: snapshotCellBG(snapshotBG, x, y0, canvasCol)})
		buf.SetCell(x, y1, Cell{Rune: '▀', Width: 1, FG: fillOK, BG: snapshotCellBG(snapshotBG, x, y1, canvasCol)})
	}
	for y := y0 + 1; y < y1; y++ {
		buf.SetCell(x0, y, Cell{Rune: '▐', Width: 1, FG: fillOK, BG: snapshotCellBG(snapshotBG, x0, y, canvasCol)})
		buf.SetCell(x1, y, Cell{Rune: '▌', Width: 1, FG: fillOK, BG: snapshotCellBG(snapshotBG, x1, y, canvasCol)})
	}
}

func isNestedInsideHorizBar(buf *Buffer, body Rect) bool {
	y0, y1 := body.Y, body.Y+body.H-1
	x0, x1 := body.X, body.X+body.W-1
	isBarRune := func(r rune) bool {
		return r == '─' || r == '╭' || r == '╮' || r == '╰' || r == '╯'
	}
	return isBarRune(buf.At(x0, y0).Rune) && isBarRune(buf.At(x1, y0).Rune) &&
		isBarRune(buf.At(x0, y1).Rune) && isBarRune(buf.At(x1, y1).Rune)
}

func paintCurvedTextGlass(buf *Buffer, rect, body Rect, cfg morphVisual, ml morphLighting, th *Theme, bodyOK Color, snapshotBG *bgSnapshot) {
	canvasCol := th.BG
	topLit := ml.ly < 0
	leftLit := ml.lx < 0
	x0, y0 := body.X, body.Y
	x1, y1 := body.X+body.W-1, body.Y+body.H-1

	baseBorder := th.Border.BlendOver(th.BG)
	litRim := th.GlassBorder.BlendOver(bodyOK)
	if th.Mode == ModeLight {
		litRim = Mix(baseBorder, th.BG, 0.24)
	} else {
		litRim = Mix(litRim, ml.lightPeak, 0.55)
	}
	if cfg.Role != RoleDefault {
		litRim = Mix(litRim, th.RoleColor(cfg.Role), 0.30)
	}
	if cfg.Focused {
		litRim = th.Primary
	}

	if !cfg.Shadow && !isCompactCapsule(rect, body) {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				isT, isB, isL, isR := (y == y0), (y == y1), (x == x0), (x == x1)
				if !isT && !isB && !isL && !isR {
					continue
				}
				isLitCell := (isT && topLit) || (isB && !topLit) || (isL && leftLit) || (isR && !leftLit)
				if (isT || isB) && (isL || isR) {
					isLitCell = (isT == topLit) && (isL == leftLit)
				}
				bg := snapshotCellBG(snapshotBG, x, y, canvasCol)
				if !isLitCell {
					buf.SetCell(x, y, Cell{Rune: ' ', Width: 1, FG: bg, BG: bg})
					continue
				}
				var ch rune
				switch {
				case isT && isL:
					ch = '╭'
				case isT && isR:
					ch = '╮'
				case isB && isL:
					ch = '╰'
				case isB && isR:
					ch = '╯'
				case isT || isB:
					ch = '─'
				default:
					ch = '│'
				}
				buf.SetCell(x, y, Cell{Rune: ch, Width: 1, FG: litRim, BG: bg})
			}
		}
		return
	}

	shdA := clamp01((0.35 + 0.30*ml.elevNorm) * th.GlassShadowDark.FloatAlpha())
	shdRim := th.GlassShadowDark.Alpha(shdA).BlendOver(th.BG)
	if th.Mode == ModeLight {
		shdRim = Mix(baseBorder, ml.darkPeak, 0.38)
	} else {
		shdRim = Mix(shdRim, baseBorder, 0.45)
	}
	midRim := Mix(litRim, shdRim, 0.5)
	paintShadedOutline(buf, body, newSRGBMix(midRim, litRim), newSRGBMix(midRim, shdRim), 0.20, 0.80, topLit, leftLit, snapshotBG, canvasCol)
}

func paintShadedOutline(buf *Buffer, body Rect, toNear, toFar srgbMix, lo, span float64, topLit, leftLit bool, snapshotBG *bgSnapshot, canvasCol Color) {
	x0, y0 := body.X, body.Y
	x1, y1 := body.X+body.W-1, body.Y+body.H-1
	spanX := float64(max(1, x1-x0))
	spanY := float64(max(1, y1-y0))
	clip := buf.Clip()
	inRow := func(y int) bool { return y >= clip.Y && y < clip.Y+clip.H }
	inCol := func(x int) bool { return x >= clip.X && x < clip.X+clip.W }
	put := func(x, y int, ch rune, fg Color) {
		buf.SetCell(x, y, Cell{Rune: ch, Width: 1, FG: fg, BG: snapshotCellBG(snapshotBG, x, y, canvasCol)})
	}
	edge := func(lit bool, w float64) Color {
		if lit {
			return toNear.at(lo + span*w)
		}
		return toFar.at(lo + span*(1.0-w))
	}

	if topIn, botIn := inRow(y0), inRow(y1); topIn || botIn {
		for x := max(x0+1, clip.X); x < min(x1, clip.X+clip.W); x++ {
			u := float64(x-x0) / spanX
			nearX := 1.0 - u
			if !leftLit {
				nearX = u
			}
			if topIn {
				put(x, y0, '─', edge(topLit, nearX))
			}
			if botIn {
				put(x, y1, '─', edge(!topLit, nearX))
			}
		}
	}

	if leftIn, rightIn := inCol(x0), inCol(x1); leftIn || rightIn {
		for y := max(y0+1, clip.Y); y < min(y1, clip.Y+clip.H); y++ {
			v := float64(y-y0) / spanY
			nearY := 1.0 - v
			if !topLit {
				nearY = v
			}
			if leftIn {
				put(x0, y, '│', edge(leftLit, nearY))
			}
			if rightIn {
				put(x1, y, '│', edge(!leftLit, nearY))
			}
		}
	}

	type corner struct {
		cx, cy int
		isT    bool
		isL    bool
		ch     rune
	}
	for _, c := range [4]corner{
		{x0, y0, true, true, '╭'},
		{x1, y0, true, false, '╮'},
		{x0, y1, false, true, '╰'},
		{x1, y1, false, false, '╯'},
	} {
		if !clip.Contains(c.cx, c.cy) {
			continue
		}
		fg := toNear.a
		if c.isT == topLit && c.isL == leftLit {
			fg = toNear.b
		} else if c.isT != topLit && c.isL != leftLit {
			fg = toFar.b
		}
		put(c.cx, c.cy, c.ch, fg)
	}
}

func paintDirectionalBezierSurface(buf *Buffer, body Rect, cfg morphVisual, ml morphLighting, th *Theme, topLit, leftLit bool, snapshotBG *bgSnapshot) {
	canvasCol := th.BG
	isCarved := cfg.Elevation < 0
	baseBorder := th.Border.BlendOver(th.BG)

	var litEdge, shdEdge Color
	if th.Mode == ModeLight {
		litEdge = Mix(baseBorder, th.BG, 0.22-0.06*ml.elevNorm)
		shdEdge = Mix(baseBorder, ml.darkPeak, 0.42+0.20*ml.elevNorm)
		if isCarved {
			litEdge = Mix(baseBorder, th.BG, 0.30)
			shdEdge = Mix(baseBorder, ml.darkPeak, 0.54+0.16*ml.elevNorm)
		}
	} else {
		litEdge = Mix(baseBorder, ml.lightPeak, 0.44+0.20*ml.elevNorm)
		shdEdge = Mix(baseBorder, ml.darkPeak, 0.38+0.18*ml.elevNorm)
		if isCarved {
			litEdge = Mix(baseBorder, ml.lightPeak, 0.50+0.16*ml.elevNorm)
			shdEdge = Mix(baseBorder, ml.darkPeak, 0.50+0.16*ml.elevNorm)
		}
	}
	midEdge := Mix(litEdge, shdEdge, 0.5)

	if cfg.Tinted || cfg.Role != RoleDefault {
		roleCol := th.RoleColor(cfg.Role)
		if cfg.Role == RoleDefault {
			roleCol = th.Primary
		}
		litEdge = Mix(litEdge, roleCol, 0.72)
		shdEdge = Mix(shdEdge, roleCol, 0.80)
		midEdge = Mix(litEdge, shdEdge, 0.5)
	}

	if cfg.Focused {
		litEdge = Mix(litEdge, th.Primary, 0.75)
		shdEdge = Mix(shdEdge, th.Primary, 0.75)
		midEdge = Mix(midEdge, th.Primary, 0.75)
	}

	nearEdge, farEdge := litEdge, shdEdge
	if isCarved {
		nearEdge, farEdge = shdEdge, litEdge
	}
	paintShadedOutline(buf, body, newSRGBMix(midEdge, nearEdge), newSRGBMix(midEdge, farEdge), 0.25, 0.75, topLit, leftLit, snapshotBG, canvasCol)
}

// --- Bounded Morphonic Strip & Backdrop Snapshot Cache ---

const (
	maxSurfaceStripCacheEntries = 512
	maxSurfaceStripCacheBytes   = 64 << 20
	maxVariedStripCacheEntries  = 128
	maxVariedStripCacheBytes    = 24 << 20
)

type cachedPixelStrip struct {
	pb   *Framebuffer
	hash uint64
}

func newCachedPixelStrip(pb *Framebuffer) cachedPixelStrip {
	if pb == nil {
		return cachedPixelStrip{}
	}
	return cachedPixelStrip{pb: pb, hash: pb.ContentHash()}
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
	elevation    int
	pressed      bool
	convex       bool
	glass        bool
	filled       bool
	opaque       bool
	tinted       bool
	borderless   bool
	rounded      Radius
	role         ColorRole
	skeleton     bool
	shadow       bool
	hovered      bool
	focused      bool
	active       bool
	customBG     Color
	pulsePhase   float64
	wave         float64
	waveCoalesce bool
	waveElev     int
	tween        SurfaceTweenFrom
	tweenT       float64
}

func makeSurfaceVisualKey(cfg morphVisual) surfaceVisualKey {
	k := surfaceVisualKey{
		elevation:  cfg.Elevation,
		pressed:    cfg.Pressed,
		convex:     cfg.Convex,
		glass:      cfg.Glass,
		filled:     cfg.Filled,
		opaque:     cfg.Opaque,
		tinted:     cfg.Tinted,
		borderless: cfg.Borderless,
		rounded:    cfg.Rounded,
		role:       cfg.Role,
		skeleton:   cfg.Skeleton,
		shadow:     cfg.Shadow,
		hovered:    cfg.Hovered,
		focused:    cfg.Focused,
		active:     cfg.Active,
		customBG:   cfg.CustomBG,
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
	themes [4]Theme
	keys   [4]themeCacheKey
	used   int
	next   int
}

func themeCacheKeyOf(th *Theme) themeCacheKey {
	r := &recentThemeKeys
	r.mu.RLock()
	for i := range r.used {
		if r.themes[i] == *th {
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
	r.themes[r.next], r.keys[r.next] = *th, k
	r.next = (r.next + 1) % len(r.themes)
	r.used = min(r.used+1, len(r.themes))
	r.mu.Unlock()
	return k
}

type surfaceStripCacheKey struct {
	rectW, rectH   int
	bodyW, bodyH   int
	halo           int
	vis            surfaceVisualKey
	pal            themeCacheKey
	src            LightSource
	proto          GraphicsMode
	bufCW, bufCH   int
	physCW, physCH int
	uniform        bool
	bgRGB          [3]uint8
	bgHash         uint64
}

type pixelCache[K comparable, V interface{ byteSize() int }] struct {
	m          map[K]V
	bytes      int
	maxEntries int
	maxBytes   int
}

func (c *pixelCache[K, V]) put(k K, v V) {
	if k != k {
		return
	}
	size := v.byteSize()
	if size > c.maxBytes/4 {
		return
	}
	if old, ok := c.m[k]; ok {
		c.bytes -= old.byteSize()
		delete(c.m, k)
	}
	for len(c.m) > 0 && (len(c.m) >= c.maxEntries || c.bytes+size > c.maxBytes) {
		n := 0
		for key, old := range c.m {
			if n&1 == 0 {
				c.bytes -= old.byteSize()
				delete(c.m, key)
			}
			n++
		}
	}
	c.m[k] = v
	c.bytes += size
}

type stripCache = pixelCache[surfaceStripCacheKey, surfaceStripSet]

var (
	surfaceStripCacheMu sync.RWMutex
	surfaceStripCache   = stripCache{m: make(map[surfaceStripCacheKey]surfaceStripSet, 128), maxEntries: maxSurfaceStripCacheEntries, maxBytes: maxSurfaceStripCacheBytes}
	variedStripCache    = stripCache{m: make(map[surfaceStripCacheKey]surfaceStripSet, 32), maxEntries: maxVariedStripCacheEntries, maxBytes: maxVariedStripCacheBytes}
)

func surfaceStripCacheFor(k surfaceStripCacheKey) *stripCache {
	if k.uniform {
		return &surfaceStripCache
	}
	return &variedStripCache
}

func getCachedSurfaceStrips(k surfaceStripCacheKey) (surfaceStripSet, bool) {
	surfaceStripCacheMu.RLock()
	v, ok := surfaceStripCacheFor(k).m[k]
	surfaceStripCacheMu.RUnlock()
	return v, ok
}

func putCachedSurfaceStrips(k surfaceStripCacheKey, v surfaceStripSet) {
	surfaceStripCacheMu.Lock()
	surfaceStripCacheFor(k).put(k, v)
	surfaceStripCacheMu.Unlock()
}

type bgSnapshot struct {
	inlineN int
	inlineX [3]int
	inlineY [3]int
	inlineC [3]Color
	rect    Rect
	ring    int
	full    bool
	cells   []Color
}

func (s *bgSnapshot) addInline(x, y int, c Color) {
	if !c.IsSet() || s.inlineN >= len(s.inlineC) {
		return
	}
	s.inlineX[s.inlineN] = x
	s.inlineY[s.inlineN] = y
	s.inlineC[s.inlineN] = c
	s.inlineN++
}

func sampleRingSnapshot(buf *Buffer, r Rect, ring int, clip *Rect) bgSnapshot {
	if buf == nil || r.Empty() || ring <= 0 {
		return bgSnapshot{}
	}
	if clip != nil {
		if r.Intersect(*clip).Empty() {
			return bgSnapshot{}
		}
		if 2*ring < r.W && 2*ring < r.H &&
			clip.X >= r.X+ring && clip.X+clip.W <= r.X+r.W-ring &&
			clip.Y >= r.Y+ring && clip.Y+clip.H <= r.Y+r.H-ring {
			return bgSnapshot{}
		}
	}
	read := func(x, y int) Color {
		if clip != nil && !clip.Contains(x, y) {
			return NoColor
		}
		return buf.At(x, y).BG
	}
	w, h := r.W, r.H
	full := 2*ring >= w || 2*ring >= h
	if full {
		cells := make([]Color, w*h)
		for dy := range h {
			for dx := range w {
				cells[dy*w+dx] = read(r.X+dx, r.Y+dy)
			}
		}
		return bgSnapshot{rect: r, ring: ring, full: true, cells: cells}
	}
	k := ring
	cells := make([]Color, 2*k*w+(h-2*k)*(2*k))
	for dy := range k {
		for dx := range w {
			cells[dy*w+dx] = read(r.X+dx, r.Y+dy)
			cells[k*w+dy*w+dx] = read(r.X+dx, r.Y+h-k+dy)
		}
	}
	midBase := 2 * k * w
	for y := r.Y + k; y < r.Y+h-k; y++ {
		rowBase := midBase + (y-(r.Y+k))*(2*k)
		for dx := range k {
			cells[rowBase+dx] = read(r.X+dx, y)
			cells[rowBase+k+dx] = read(r.X+w-k+dx, y)
		}
	}
	return bgSnapshot{rect: r, ring: k, cells: cells}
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

func capturePerimeterSnapshot(buf *Buffer, rect, body Rect, cfg morphVisual) bgSnapshot {
	if !surfaceDrawsPerimeter(body, cfg) {
		return bgSnapshot{}
	}
	proto, useNativePixel := isNativePixelProto(cfg.RenderMode, buf.Caps)
	if useNativePixel {
		if proto == GraphicsKitty {
			return bgSnapshot{}
		}
		if _, ok := surfacePixelInterior(rect, body, cfg); !ok {
			return bgSnapshot{}
		}
		if body.H == 1 {
			var snap bgSnapshot
			snap.addInline(body.X, body.Y, buf.At(body.X, body.Y).BG)
			if body.W > 1 {
				snap.addInline(body.X+body.W-1, body.Y, buf.At(body.X+body.W-1, body.Y).BG)
			}
			if cfg.Glass && body.W > 2 {
				snap.addInline(body.X+1, body.Y, buf.At(body.X+1, body.Y).BG)
			}
			return snap
		}
		halo := body.X - rect.X
		return sampleRingSnapshot(buf, rect, halo+1, nil)
	}

	clip := buf.Clip()
	if body.H == 1 {
		if body.W < 2 {
			return bgSnapshot{}
		}
		var snap bgSnapshot
		leftIn := clip.Contains(body.X, body.Y)
		rightIn := clip.Contains(body.X+body.W-1, body.Y)
		if leftIn {
			snap.addInline(body.X, body.Y, buf.At(body.X, body.Y).BG)
		}
		if rightIn {
			snap.addInline(body.X+body.W-1, body.Y, buf.At(body.X+body.W-1, body.Y).BG)
		}
		if cfg.Glass && (leftIn || rightIn) && (body.W > 2 || !rightIn) {
			snap.addInline(body.X+1, body.Y, buf.At(body.X+1, body.Y).BG)
		}
		return snap
	}
	if body.W < 2 || body.H < 2 {
		return bgSnapshot{}
	}
	return sampleRingSnapshot(buf, body, 1, &clip)
}

func snapshotCellBG(snapshotBG *bgSnapshot, cx, cy int, fallback Color) Color {
	if c := snapshotBG.at(cx, cy); c.IsSet() && !c.IsDefault() {
		return c
	}
	return fallback
}

func snapshotCellOK(snapshotBG *bgSnapshot, cx, cy int, fallback Color) Color {
	col := snapshotCellBG(snapshotBG, cx, cy, NoColor)
	if !col.IsSet() {
		return fallback
	}
	r, g, b := col.ResolveRGB()
	return FromSRGB(float64(r)/255.0, float64(g)/255.0, float64(b)/255.0, 1.0)
}

func snapshotCellSRGB(snapshotBG *bgSnapshot, cx, cy int, fallback Color) (float64, float64, float64) {
	col := snapshotCellBG(snapshotBG, cx, cy, NoColor)
	if col.IsSet() {
		r, g, b := col.ResolveRGB()
		return float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0
	}
	r, g, b, _ := fallback.ToSRGB()
	return r, g, b
}

func resolveSnapshotRGBBytes(snapshotBG *bgSnapshot, cx, cy int, fb [3]uint8) [3]uint8 {
	if c := snapshotBG.at(cx, cy); c.IsSet() && !c.IsDefault() {
		r, g, b := c.ResolveRGB()
		return [3]uint8{r, g, b}
	}
	return fb
}

func fallbackRGBBytes(fallback Color) [3]uint8 {
	r, g, b := fallback.ResolveRGB()
	return [3]uint8{r, g, b}
}

func hashPerimeterBG(rect, body Rect, snapshotBG *bgSnapshot, fallback Color) uint64 {
	fb := fallbackRGBBytes(fallback)
	h := uint64(14695981039346656037)
	add := func(x, y int) {
		c := resolveSnapshotRGBBytes(snapshotBG, x, y, fb)
		for _, v := range c {
			h ^= uint64(v)
			h *= 1099511628211
		}
	}
	if body.H == 1 {
		add(body.X, body.Y)
		add(body.X+body.W-1, body.Y)
		return h
	}
	halo := body.X - rect.X
	rows := halo + 1
	cols := halo + 1
	for dy := range rows {
		for x := rect.X; x < rect.X+rect.W; x++ {
			add(x, rect.Y+dy)
		}
	}
	for dy := range rows {
		for x := rect.X; x < rect.X+rect.W; x++ {
			add(x, rect.Y+rect.H-rows+dy)
		}
	}
	for y := rect.Y + rows; y < rect.Y+rect.H-rows; y++ {
		for dx := range cols {
			add(rect.X+dx, y)
		}
		for dx := range cols {
			add(rect.X+rect.W-cols+dx, y)
		}
	}
	return h
}

func isUniformPerimeterBG(rect, body Rect, cfg morphVisual, snapshotBG *bgSnapshot, fallback Color) ([3]uint8, [3]float64, bool) {
	fb := fallbackRGBBytes(fallback)
	if body.H == 1 {
		if body.W < 2 {
			return fb, [3]float64{}, false
		}
		first := resolveSnapshotRGBBytes(snapshotBG, body.X, body.Y, fb)
		right := resolveSnapshotRGBBytes(snapshotBG, body.X+body.W-1, body.Y, fb)
		if first != right {
			return fb, [3]float64{}, false
		}
		if cfg.Glass && body.W > 2 {
			if resolveSnapshotRGBBytes(snapshotBG, body.X+1, body.Y, fb) != first {
				return fb, [3]float64{}, false
			}
		}
		return first, [3]float64{float64(first[0]) / 255.0, float64(first[1]) / 255.0, float64(first[2]) / 255.0}, true
	}

	halo := body.X - rect.X
	rows := halo + 1
	cols := halo + 1
	if rows*2 > rect.H || cols*2 > rect.W {
		return fb, [3]float64{}, false
	}

	first := resolveSnapshotRGBBytes(snapshotBG, rect.X, rect.Y, fb)
	for dy := range rows {
		ty := rect.Y + dy
		by := rect.Y + rect.H - rows + dy
		for x := rect.X; x < rect.X+rect.W; x++ {
			if resolveSnapshotRGBBytes(snapshotBG, x, ty, fb) != first ||
				resolveSnapshotRGBBytes(snapshotBG, x, by, fb) != first {
				return fb, [3]float64{}, false
			}
		}
	}
	for y := rect.Y + rows; y < rect.Y+rect.H-rows; y++ {
		for dx := range cols {
			if resolveSnapshotRGBBytes(snapshotBG, rect.X+dx, y, fb) != first ||
				resolveSnapshotRGBBytes(snapshotBG, rect.X+rect.W-cols+dx, y, fb) != first {
				return fb, [3]float64{}, false
			}
		}
	}
	return first, [3]float64{float64(first[0]) / 255.0, float64(first[1]) / 255.0, float64(first[2]) / 255.0}, true
}

// --- Shared SDF Helpers for Tactile Controls ---

type rgbF [3]float64

func okRGB(c Color) rgbF {
	r, g, b, _ := c.ToSRGB()
	return rgbF{r, g, b}
}

func mixRGB(a, b rgbF, t float64) rgbF {
	return rgbF{lerpF(a[0], b[0], t), lerpF(a[1], b[1], t), lerpF(a[2], b[2], t)}
}

func insetWell(dDark, dLit, sigma float64, body, dark, lit rgbF, wd, wl float64) rgbF {
	wDark := gaussianShadowWeight(-dDark, sigma) * wd
	wLit := gaussianShadowWeight(-dLit, sigma) * wl
	return mixRGB(mixRGB(body, dark, wDark), lit, wLit)
}

func raisedKnob(nx, ny float64, ml morphLighting, base, dark, lit rgbF) rgbF {
	spec := clamp01(0.5 - 0.5*(nx*ml.lx+ny*ml.ly))
	return mixRGB(mixRGB(base, dark, 0.18*(1-spec)), lit, 0.30*spec)
}

func shadeFramebuffer(fb *Framebuffer, physW, physH float64, shade func(fx, fy float64) (float64, float64, float64)) {
	if fb == nil || fb.Width <= 0 || fb.Height <= 0 {
		return
	}
	for sy := range fb.Height {
		fy := ((float64(sy) + 0.5) / float64(fb.Height)) * physH
		rowOff := sy * fb.Width * 4
		for sx := range fb.Width {
			fx := ((float64(sx) + 0.5) / float64(fb.Width)) * physW
			r, g, b := shade(fx, fy)
			off := rowOff + sx*4
			fb.Pix[off+0] = srgbFloatToByte(r)
			fb.Pix[off+1] = srgbFloatToByte(g)
			fb.Pix[off+2] = srgbFloatToByte(b)
			fb.Pix[off+3] = 255
		}
	}
}
