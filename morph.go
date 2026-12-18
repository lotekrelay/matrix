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
	return min(maxV, max(minV, v))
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
	RenderMode   SurfaceRenderMode
	CustomFG     Color
	Tween        surfaceTweenFrom
	TweenT       float64
}

func morphVisualFromStyle(s Style, th Theme) morphVisual {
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
		return sk.Alpha(sk.FloatAlpha() * skeletonPulseOpacity(vis.PulsePhase)).BlendOver(th.BG)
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
			a := th.GlassBGTinted.FloatAlpha()
			if vis.Hovered {
				a = th.GlassBGTintedHover.FloatAlpha()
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
	if vis.Role == RoleDefault {
		accent = th.Primary
	}
	if vis.Tinted {
		bg = Mix(bg, accent, .12)
	}
	if pressed || vis.Focused {
		return Mix(bg, accent, .13)
	}
	if vis.Hovered {
		return Mix(bg, accent, .08)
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
	if vis.Role != RoleDefault {
		return th.RoleColor(vis.Role)
	}
	if vis.Hovered || vis.Active {
		return th.FGHighlight
	}
	return th.FG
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

func surfaceWidenSides(cfg morphVisual, rect, body Rect, physCW int, proto GraphicsMode) bool {
	halo := body.X - rect.X
	return proto == GraphicsKitty && cfg.Opaque && cfg.CustomBG.IsSet() && cfg.Shadow &&
		halo >= 1 && rect.W >= 2*(halo+2)+1 && rect.W*physCW >= 120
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
		// Elevated Opaque+CustomBG cards inset horizontally to ringX so even-width
		// centered cards hit exact target dimensions (e.g. 36 cols -> 320px) with
		// drop-shadow room and zero corner clipping (paintNativePixelPerimeter widens side strips).
		if surfaceWidenSides(cfg, rect, body, physCW, proto) {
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
		return rimLit, th.FilledBorder
	case cfg.Elevation == 0 || (cfg.Elevation > 0 && !cfg.Shadow && !cfg.Convex && !cfg.Filled):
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
			r, g, b, a := shd.ToSRGB()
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

// morphOcclusionRect returns the Kitty placement cut-out interior of a floating morphonic surface
// along with the sub-rect opaqueFill guaranteed to be overwritten by an opaque interior fillRect.
func morphOcclusionRect(buf *Buffer, rect Rect, st Style, th Theme) (inner, opaqueFill Rect) {
	if buf == nil || rect.Empty() || !st.Morph {
		return rect, Rect{}
	}
	cfg := morphVisualFromStyle(st, th)
	proto, native := isNativePixelProto(cfg.RenderMode, buf.Caps)
	if !native || proto != GraphicsKitty {
		return rect, Rect{}
	}
	body := rect
	if cfg.Borderless && surfaceIsPlain(cfg) {
		switch {
		case !surfaceHasRelief(cfg), body.H == 2:
			return Rect{}, Rect{}
		case body.H == 1 && !surfaceHasRecess(cfg):
			return Rect{}, Rect{}
		}
	}
	paintRect := surfacePaintRect(body, cfg, true)
	inner, ok := surfacePixelInterior(paintRect, body, cfg)
	if !ok || inner.Empty() {
		return inner, Rect{}
	}
	if !cfg.Glass && !cfg.Skeleton {
		bgOK := surfaceInteriorBG(cfg, &th)
		if from, ok := cfg.fromVisual(); ok {
			bgOK = Mix(surfaceInteriorBG(from, &th), bgOK, surfaceTweenEase(cfg.TweenT))
		}
		if bgOK.IsSet() && bgOK.IsOpaque() {
			fill := inner
			physCW, _ := cellPixels(buf.Caps)
			if surfaceWidenSides(cfg, paintRect, body, physCW, proto) && fill.W > 2 {
				fill.X++
				fill.W -= 2
			}
			opaqueFill = fill
		}
	}
	return inner, opaqueFill
}

func paintMorphSurface(buf *Buffer, rect Rect, st Style, th Theme, asymRight bool) {
	if buf == nil || rect.Empty() {
		return
	}
	cfg := morphVisualFromStyle(st, th)
	cfg.AsymRight = asymRight
	body := rect
	proto, native := isNativePixelProto(cfg.RenderMode, buf.Caps)
	if !native || cfg.TweenT <= 0 || cfg.TweenT >= 1 {
		cfg.Tween = surfaceTweenFrom{}
		cfg.TweenT = 0
	}
	paintRect := surfacePaintRect(body, cfg, native)

	if cfg.Borderless && surfaceIsPlain(cfg) && !surfaceDrawsPerimeter(body, cfg) {
		return
	}
	bgOK := surfaceInteriorBG(cfg, &th)
	if from, ok := cfg.fromVisual(); ok {
		bgOK = Mix(surfaceInteriorBG(from, &th), bgOK, surfaceTweenEase(cfg.TweenT))
	}

	fill := body
	if inner, ok := surfacePixelInterior(paintRect, body, cfg); ok {
		fill = inner
		if native {
			if cfg.Glass && body.H >= 3 {
				clearPerimeterGlyphs(buf, body)
			}
			physCW, _ := cellPixels(buf.Caps)
			var snap bgSnapshot
			if proto == GraphicsSixel {
				snap = capturePerimeterSnapshot(buf, paintRect, body, cfg, physCW, proto)
			}
			paintNativePixelPerimeter(buf, paintRect, body, cfg, bgOK, &th, th.Light, &snap, proto)
			// When left/right strips were widened by 1 col to cover large corner radii at padX == ringX,
			// keep those 2 outermost interior columns unpainted so transparent curve shadows don't expose cell BG.
			if surfaceWidenSides(cfg, paintRect, body, physCW, proto) && fill.W > 2 {
				clearColumnGlyphs(buf, fill.X, fill.Y, fill.Y+fill.H)
				clearColumnGlyphs(buf, fill.X+fill.W-1, fill.Y, fill.Y+fill.H)
				fill.X++
				fill.W -= 2
			}
		} else {
			paintCellPerimeter(buf, body, cfg, bgOK, &th)
		}
	}
	if fill.Empty() {
		return
	}
	if !native && cfg.Convex && cfg.Elevation > 0 && !cfg.Skeleton {
		area := fill.Intersect(buf.clipRect())
		if area.Empty() {
			return
		}
		ml := resolveMorphLighting(cfg.Elevation, bgOK, &th, th.Light)
		toLight, toDark := newSRGBMix(bgOK, ml.lightPeak), newSRGBMix(bgOK, ml.darkPeak)
		strength := float64(cfg.Elevation) / float64(MaxElevation)
		denomX := float64(max(1, rect.W))
		denomY := float64(max(1, rect.H))
		for y := area.Y; y < area.Y+area.H; y++ {
			ny := (float64(y-rect.Y) + 0.5) / denomY
			for x := area.X; x < area.X+area.W; x++ {
				nx := (float64(x-rect.X) + 0.5) / denomX
				dist := 0.5 - 0.5*((nx-0.5)*ml.lx+(ny-0.5)*ml.ly)
				cellOK := bgOK
				if dist < 0.5 {
					cellOK = toLight.at((0.5 - dist) * 0.42 * strength)
				} else if dist > 0.5 {
					cellOK = toDark.at((dist - 0.5) * 0.36 * strength)
				}
				buf.setCell(x, y, Cell{Rune: ' ', Width: 1, FG: DefaultColor, BG: cellOK})
			}
		}
		return
	}

	if cfg.Glass && !cfg.Skeleton {
		paintGlassInterior(buf, fill, bgOK)
		return
	}

	buf.fillRect(fill, bgOK, ' ')
}

type glassBlurScratch struct {
	src [][3]uint16
	tmp [][3]uint16
}

var glassBlurPool = sync.Pool{
	New: func() any { return &glassBlurScratch{} },
}

// clearPerimeterGlyphs clears underlying text runes on the 1-cell border ring of
// a native Kitty Glass panel so sharp unblurred glyphs don't poke through the translucent rim.
func clearPerimeterGlyphs(buf *Buffer, body Rect) {
	clip := buf.clipRect()
	x0, y0 := body.X, body.Y
	x1, y1 := x0+body.W-1, y0+body.H-1
	clearCell := func(x, y int) {
		if !clip.Contains(x, y) {
			return
		}
		cur := buf.At(x, y)
		if cur.Rune != ' ' && cur.Rune != 0 {
			buf.setCell(x, y, Cell{Rune: ' ', Width: 1, FG: DefaultColor, BG: cur.BG})
		}
	}
	for x := max(x0, clip.X); x <= min(x1, clip.X+clip.W-1); x++ {
		clearCell(x, y0)
		clearCell(x, y1)
	}
	for y := max(y0+1, clip.Y); y < min(y1, clip.Y+clip.H); y++ {
		clearCell(x0, y)
		clearCell(x1, y)
	}
}

func clearColumnGlyphs(buf *Buffer, x, y0, y1 int) {
	clip := buf.clipRect()
	if x < clip.X || x >= clip.X+clip.W {
		return
	}
	for y := max(y0, clip.Y); y < min(y1, clip.Y+clip.H); y++ {
		cur := buf.At(x, y)
		if cur.Rune != ' ' || cur.Grapheme != "" || cur.Width != 1 || cur.Attrs != 0 {
			buf.setCell(x, y, blankCell(cur.BG))
		}
	}
}

// paintGlassInterior blurs underlying cell backgrounds (2-pass separable box blur)
// before blending the frosted glass veil, preventing sharp single-cell background
// rectangles from bleeding through foreground text while keeping ambient color tint.
func paintGlassInterior(buf *Buffer, fill Rect, veil Color) {
	area := fill.Intersect(buf.clipRect())
	if area.Empty() {
		return
	}
	w, h := area.W, area.H
	if w*h <= 1 {
		buf.fillRect(area, veil, ' ')
		return
	}
	backdrop := buf.Caps.defaultBackdrop()
	sc := glassBlurPool.Get().(*glassBlurScratch)
	defer func() {
		if cap(sc.src) <= 16384 {
			glassBlurPool.Put(sc)
		}
	}()
	need := w * h
	if cap(sc.src) < need {
		sc.src = make([][3]uint16, need)
		sc.tmp = make([][3]uint16, need)
	}
	src := sc.src[:need]
	tmp := sc.tmp[:need]

	uniform := true
	var first Color
	var firstRGB [3]uint16
	for y := range h {
		rowOff := (area.Y + y) * buf.Width
		dstOff := y * w
		for x := range w {
			bg := buf.Cells[rowOff+area.X+x].BG
			if !bg.IsSet() || bg.IsDefault() {
				bg = backdrop
			}
			r, g, b := bg.ResolveRGB()
			c := [3]uint16{uint16(r), uint16(g), uint16(b)}
			if x == 0 && y == 0 {
				first = bg
				firstRGB = c
			} else if c != firstRGB {
				uniform = false
			}
			src[dstOff+x] = c
		}
	}
	if uniform {
		outBG := compositeOver(veil, first, backdrop)
		buf.fillRect(area, outBG, ' ')
		return
	}
	const rad = 2
	for y := range h {
		row := y * w
		for x := range w {
			var sr, sg, sb uint32
			x0, x1 := max(0, x-rad), min(w-1, x+rad)
			n := uint32(x1 - x0 + 1)
			for kx := x0; kx <= x1; kx++ {
				c := src[row+kx]
				sr += uint32(c[0])
				sg += uint32(c[1])
				sb += uint32(c[2])
			}
			half := n / 2
			tmp[row+x] = [3]uint16{uint16((sr + half) / n), uint16((sg + half) / n), uint16((sb + half) / n)}
		}
	}
	vr, vg, vb, va := veil.toSRGBRaw()
	vr, vg, vb = clamp01(vr*va), clamp01(vg*va), clamp01(vb*va)
	invA := 1.0 - va
	for y := range h {
		y0, y1 := max(0, y-rad), min(h-1, y+rad)
		n := uint32(y1 - y0 + 1)
		half := n / 2
		for x := range w {
			var sr, sg, sb uint32
			for ky := y0; ky <= y1; ky++ {
				c := tmp[ky*w+x]
				sr += uint32(c[0])
				sg += uint32(c[1])
				sb += uint32(c[2])
			}
			br := float64((sr+half)/n) / 255.0
			bg := float64((sg+half)/n) / 255.0
			bb := float64((sb+half)/n) / 255.0
			outBG := RGB(
				srgbFloatToByte(vr+br*invA),
				srgbFloatToByte(vg+bg*invA),
				srgbFloatToByte(vb+bb*invA),
			)
			buf.setCell(area.X+x, area.Y+y, Cell{Rune: ' ', Width: 1, FG: DefaultColor, BG: outBG})
		}
	}
}

func paintNativePixelPerimeter(buf *Buffer, rect, body Rect, cfg morphVisual, bgOK Color, th *Theme, src LightSource, snapshotBG *bgSnapshot, proto GraphicsMode) {
	bufCW, bufCH := subcellDimensions(proto, buf.Caps)
	physCW, physCH := cellPixels(buf.Caps)
	halo := body.X - rect.X
	if _, ok := surfacePixelInterior(rect, body, cfg); !ok {
		return
	}

	alpha := proto == GraphicsKitty
	var bgBytes [3]uint8
	var uniformBGRGB [3]float64
	uniformBG := true
	if !alpha {
		bgBytes, uniformBGRGB, uniformBG = isUniformPerimeterBG(rect, body, cfg, physCW, proto, snapshotBG, th.BG)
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
		cacheKey.bgHash = hashPerimeterBG(rect, body, cfg, physCW, proto, snapshotBG, th.BG)
	}

	if body.H == 1 {
		leftRect := Rect{X: body.X, Y: body.Y, W: 1, H: 1}
		rightRect := Rect{X: body.X + body.W - 1, Y: body.Y, W: 1, H: 1}
		set, ok := getCachedSurfaceStrips(cacheKey)
		if !ok {
			ml := resolveMorphLighting(cfg.Elevation, bgOK, th, src)
			set = surfaceStripSet{strips: [4]cachedPixelStrip{
				0: newCachedPixelStrip(buildMorphCap(body, cfg, ml, th, snapshotBG, alpha, uniformBG, uniformBGRGB, false, bufCW, bufCH, physCW, physCH)),
				1: newCachedPixelStrip(buildMorphCap(body, cfg, ml, th, snapshotBG, alpha, uniformBG, uniformBGRGB, true, bufCW, bufCH, physCW, physCH)),
			}}
			putCachedSurfaceStrips(cacheKey, set)
		}
		if set.strips[0].pb != nil {
			buf.drawImage(surfaceStripID(rect, 10), leftRect, set.strips[0].pb, set.strips[0].hash, set.strips[0].opaque, proto)
		}
		if set.strips[1].pb != nil {
			buf.drawImage(surfaceStripID(rect, 11), rightRect, set.strips[1].pb, set.strips[1].hash, set.strips[1].opaque, proto)
		}
		return
	}

	topRows := halo + 1
	botRows := halo + 1
	leftCols := halo + 1
	rightCols := halo + 1
	// When Opaque+CustomBG sets padX == ringX, the vertical rim and rounded corner curve
	// extend into the outermost column of inner; widen left/right strips by 1 cell (z < 0,
	// painting over cell BG and under text/children) so large radii never show a square step.
	widenSides := surfaceWidenSides(cfg, rect, body, physCW, proto)
	if widenSides {
		leftCols = halo + 2
		rightCols = halo + 2
	}

	topStrip := Rect{X: rect.X, Y: rect.Y, W: rect.W, H: topRows}
	botStrip := Rect{X: rect.X, Y: rect.Y + rect.H - botRows, W: rect.W, H: botRows}
	midH := rect.H - topRows - botRows
	leftStrip := Rect{X: rect.X, Y: rect.Y + topRows, W: leftCols, H: midH}
	rightStrip := Rect{X: rect.X + rect.W - rightCols, Y: rect.Y + topRows, W: rightCols, H: midH}

	set, ok := getCachedSurfaceStrips(cacheKey)
	if !ok {
		ml := resolveMorphLighting(cfg.Elevation, bgOK, th, src)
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
		buf.drawImage(surfaceStripID(rect, 0), topStrip, set.strips[0].pb, set.strips[0].hash, set.strips[0].opaque, proto)
	}
	if set.strips[1].pb != nil {
		buf.drawImage(surfaceStripID(rect, 1), botStrip, set.strips[1].pb, set.strips[1].hash, set.strips[1].opaque, proto)
	}
	if midH > 0 {
		if set.strips[2].pb != nil {
			if widenSides {
				buf.drawImageUnderlay(surfaceStripID(rect, 2), leftStrip, set.strips[2].pb, set.strips[2].hash, set.strips[2].opaque, proto)
			} else {
				buf.drawImage(surfaceStripID(rect, 2), leftStrip, set.strips[2].pb, set.strips[2].hash, set.strips[2].opaque, proto)
			}
		}
		if set.strips[3].pb != nil {
			if widenSides {
				buf.drawImageUnderlay(surfaceStripID(rect, 3), rightStrip, set.strips[3].pb, set.strips[3].hash, set.strips[3].opaque, proto)
			} else {
				buf.drawImage(surfaceStripID(rect, 3), rightStrip, set.strips[3].pb, set.strips[3].hash, set.strips[3].opaque, proto)
			}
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

	canvas := uniformRGB
	if !alpha && !uniformBG {
		canvas[0], canvas[1], canvas[2] = snapshotCellSRGB(snapshotBG, cellX, body.Y, th.BG)
	}
	bR, bG, bB, bodyA := ml.bodyOK.ToSRGB()
	bodyA = clamp01(bodyA)

	sd := func(x, y float64) float64 {
		if cfg.Rounded == RadiusNone {
			return -1
		}
		if cfg.Rounded == RadiusSM {
			// Crisp rounded-square end cap for compact icon buttons instead of a stretched pill.
			cr := fch * 0.26
			edgeX := fcw * (1.0 - insetFrac)
			if isRight {
				edgeX = fcw * insetFrac
			}
			var qx float64
			if isRight {
				qx = x - (edgeX - cr)
			} else {
				qx = (edgeX + cr) - x
			}
			qy := math.Abs(y-capCY) - (fch*0.5 - cr)
			return math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - cr
		}
		dx := x - capCX
		if (dx < 0) != isRight && dx != 0 {
			return math.Hypot(dx*kx, y-capCY) - rad
		}
		return math.Abs(y-capCY) - rad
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
				// Keep 1-row pill end caps color-continuous with the flat cell interior so
				// there is never a bruised crescent or vertical seam at the cap boundary.
				iR, iG, iB, iT = bR*bodyA, bG*bodyA, bB*bodyA, 1-bodyA
			}
			off := rowOff + sx*4
			pb.Pix[off+0], pb.Pix[off+1], pb.Pix[off+2], pb.Pix[off+3] =
				resolveMorphRGBA(iR*cov, iG*cov, iB*cov, 1+(iT-1)*cov, alpha, canvas)
		}
	}
	return pb
}

// colorsNearEqual reports whether two opaque colors resolve to nearly identical sRGB values.
func colorsNearEqual(a, b Color) bool {
	ar, ag, ab := a.ResolveRGB()
	br, bg, bb := b.ResolveRGB()
	return absInt(int(ar)-int(br)) <= 2 &&
		absInt(int(ag)-int(bg)) <= 2 &&
		absInt(int(ab)-int(bb)) <= 2
}

// paintCellPerimeter renders continuous elevated half-block surfaces with directional
// flush drop shadows, focus accents, curved outlines for flat cards, and
// parent-blended pill end-caps for text rendering across terminals.
func paintCellPerimeter(buf *Buffer, body Rect, cfg morphVisual, bg Color, th *Theme) {
	x0, y0 := body.X, body.Y
	x1, y1 := x0+body.W-1, y0+body.H-1
	clip := buf.clipRect()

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

	if cfg.Filled && !cfg.Glass && cfg.Rounded == RadiusNone {
		buf.fillRect(Rect{x0, y0, body.W, 1}, bg, ' ')
		buf.fillRect(Rect{x0, y1, body.W, 1}, bg, ' ')
		buf.fillRect(Rect{x0, y0 + 1, 1, body.H - 2}, bg, ' ')
		buf.fillRect(Rect{x1, y0 + 1, 1, body.H - 2}, bg, ' ')
		return
	}

	lx, ly := lightDirVec(th.Light)
	shadowTop := ly > 0
	shadowLeft := lx > 0
	if cfg.Elevation < 0 {
		lx, ly = -lx, -ly
	}
	topLit := ly <= 0
	leftLit := lx <= 0

	// Flat outlined cards (where interior matches the backdrop) use a curved 1px outline
	// with zero floating gap; every elevated, recessed, shadowed, glass, filled, tinted,
	// or focused surface renders as a continuous half-block surface contour with flush shadow.
	outerSample := outerBGAt(x0, y0)
	isFlatOutline := !cfg.Glass && !cfg.Filled && !cfg.Shadow && !cfg.Borderless && !cfg.Skeleton &&
		cfg.Elevation == 0 && colorsNearEqual(bg, outerSample)

	if !isFlatOutline {
		// Subtle directional micro-shading preserves light-source cues without creating
		// chunky half-cell stripes.
		microLit, microDark := 0.055, 0.055
		if cfg.Filled && !cfg.Glass {
			microLit, microDark = 0.07, 0.09
		} else if cfg.Skeleton || cfg.Elevation == 0 {
			microLit, microDark = 0.0, 0.0
		}
		shadeEdge := func(base Color, litEdge bool) Color {
			out := base
			if microLit > 0 {
				if litEdge {
					out = Mix(out, th.ShadowLight, microLit)
				} else {
					out = Mix(out, th.ShadowDark, microDark)
				}
			}
			if cfg.Wave > 0 {
				_, alpha := wavePulse(cfg.Wave)
				out = Mix(out, th.Primary, alpha*0.45)
			}
			return out
		}

		castShadow := cfg.Shadow && cfg.Elevation >= 0 && !cfg.Skeleton
		shadowAlpha := 0.0
		if castShadow {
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
		putEdge := func(x, y int, r rune, fgLit, isShadow, isRail bool) {
			if !clip.Contains(x, y) {
				return
			}
			outer := outerBGAt(x, y)
			fg := shadeEdge(fillAt(outer), fgLit)
			if isRail {
				fg = accent
			}
			cellBG := outer
			if isShadow && shadowAlpha > 0 {
				cellBG = Mix(outer, th.ShadowDark, shadowAlpha)
			}
			buf.setCell(x, y, Cell{Rune: r, Width: 1, FG: fg, BG: cellBG})
		}
		putCorner := func(x, y int, r rune, isTop, isLeft, isShadow, isRail bool) {
			if !clip.Contains(x, y) {
				return
			}
			outer := outerBGAt(x, y)
			base := fillAt(outer)
			var fg Color
			if isRail {
				fg = accent
			} else {
				fg = cornerShade(isTop, isLeft, topLit, leftLit,
					shadeEdge(base, true), base, shadeEdge(base, false))
			}
			cellBG := outer
			if isShadow && shadowAlpha > 0 {
				cellBG = Mix(outer, th.ShadowDark, shadowAlpha)
			}
			buf.setCell(x, y, Cell{Rune: r, Width: 1, FG: fg, BG: cellBG})
		}

		g := BorderInnerHalfBlock
		if clip.Y <= y0 || clip.Y+clip.H > y1 {
			for x := max(x0+1, clip.X); x < min(x1, clip.X+clip.W); x++ {
				putEdge(x, y0, g.Top, topLit, shadowTop, false)
				putEdge(x, y1, g.Bottom, !topLit, !shadowTop, false)
			}
		}
		for y := max(y0+1, clip.Y); y < min(y1, clip.Y+clip.H); y++ {
			putEdge(x0, y, g.Left, leftLit, shadowLeft, focusRail)
			putEdge(x1, y, g.Right, !leftLit, !shadowLeft, false)
		}
		putCorner(x0, y0, g.TopLeft, true, true, shadowTop && shadowLeft, focusRail)
		putCorner(x1, y0, g.TopRight, true, false, shadowTop && !shadowLeft, false)
		putCorner(x0, y1, g.BottomLeft, false, true, !shadowTop && shadowLeft, focusRail)
		putCorner(x1, y1, g.BottomRight, false, false, !shadowTop && !shadowLeft, false)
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
	toNear := newSRGBMix(mid, lit)
	toFar := newSRGBMix(mid, dark)
	edgeCol := func(isLit bool, w float64) Color {
		if isLit {
			return toNear.at(.20 + .80*w)
		}
		return toFar.at(.20 + .80*(1.0-w))
	}

	putOutline := func(x, y int, r rune, fg Color) {
		if !clip.Contains(x, y) {
			return
		}
		buf.setCell(x, y, Cell{Rune: r, Width: 1, FG: fg, BG: outerBGAt(x, y)})
	}
	g := BorderRounded
	if cfg.Rounded == RadiusNone {
		g = BorderSingle
	}
	spanX := float64(max(1, x1-x0))
	spanY := float64(max(1, y1-y0))
	if clip.Y <= y0 || clip.Y+clip.H > y1 {
		for x := max(x0+1, clip.X); x < min(x1, clip.X+clip.W); x++ {
			u := float64(x-x0) / spanX
			nearX := 1.0 - u
			if !leftLit {
				nearX = u
			}
			putOutline(x, y0, g.Top, edgeCol(topLit, nearX))
			putOutline(x, y1, g.Bottom, edgeCol(!topLit, nearX))
		}
	}
	for y := max(y0+1, clip.Y); y < min(y1, clip.Y+clip.H); y++ {
		v := float64(y-y0) / spanY
		nearY := 1.0 - v
		if !topLit {
			nearY = v
		}
		putOutline(x0, y, g.Left, edgeCol(leftLit, nearY))
		putOutline(x1, y, g.Right, edgeCol(!leftLit, nearY))
	}
	putOutline(x0, y0, g.TopLeft, cornerShade(true, true, topLit, leftLit, lit, mid, dark))
	putOutline(x1, y0, g.TopRight, cornerShade(true, false, topLit, leftLit, lit, mid, dark))
	putOutline(x0, y1, g.BottomLeft, cornerShade(false, true, topLit, leftLit, lit, mid, dark))
	putOutline(x1, y1, g.BottomRight, cornerShade(false, false, topLit, leftLit, lit, mid, dark))
}

func cornerShade(isTop, isLeft, topLit, leftLit bool, lit, mid, dark Color) Color {
	if isTop == topLit && isLeft == leftLit {
		return lit
	}
	if isTop != topLit && isLeft != leftLit {
		return dark
	}
	return mid
}

// --- Bounded Morphonic Strip & Backdrop Snapshot Cache ---

const (
	maxSurfaceStripCacheEntries = 512
	maxSurfaceStripCacheBytes   = 64 << 20
	maxVariedStripCacheEntries  = 128
	maxVariedStripCacheBytes    = 24 << 20
)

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

func sampleRingSnapshot(buf *Buffer, r Rect, ring int) bgSnapshot {
	read := func(x, y int) Color { return buf.At(x, y).BG }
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

func capturePerimeterSnapshot(buf *Buffer, rect, body Rect, cfg morphVisual, physCW int, proto GraphicsMode) bgSnapshot {
	if body.H != 1 {
		ring := body.X - rect.X + 1
		if surfaceWidenSides(cfg, rect, body, physCW, proto) {
			ring++
		}
		return sampleRingSnapshot(buf, rect, ring)
	}
	var snap bgSnapshot
	snap.addInline(body.X, body.Y, buf.At(body.X, body.Y).BG)
	snap.addInline(body.X+body.W-1, body.Y, buf.At(body.X+body.W-1, body.Y).BG)
	if cfg.Glass && body.W > 2 {
		snap.addInline(body.X+1, body.Y, buf.At(body.X+1, body.Y).BG)
	}
	return snap
}

func forEachRingCell(rect Rect, ringX, ringY int, fn func(x, y int) bool) bool {
	for dy := range ringY {
		for x := rect.X; x < rect.X+rect.W; x++ {
			if !fn(x, rect.Y+dy) {
				return false
			}
		}
	}
	for dy := range ringY {
		for x := rect.X; x < rect.X+rect.W; x++ {
			if !fn(x, rect.Y+rect.H-ringY+dy) {
				return false
			}
		}
	}
	for y := rect.Y + ringY; y < rect.Y+rect.H-ringY; y++ {
		for dx := range ringX {
			if !fn(rect.X+dx, y) || !fn(rect.X+rect.W-ringX+dx, y) {
				return false
			}
		}
	}
	return true
}

func perimeterRingWidths(rect, body Rect, cfg morphVisual, physCW int, proto GraphicsMode) (ringX, ringY int) {
	ring := body.X - rect.X + 1
	ringX, ringY = ring, ring
	if surfaceWidenSides(cfg, rect, body, physCW, proto) {
		ringX++
	}
	return ringX, ringY
}

func snapshotCellBG(snapshotBG *bgSnapshot, cx, cy int, fallback Color) Color {
	if c := snapshotBG.at(cx, cy); c.IsSet() && !c.IsDefault() {
		return c
	}
	return fallback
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

func hashPerimeterBG(rect, body Rect, cfg morphVisual, physCW int, proto GraphicsMode, snapshotBG *bgSnapshot, fallback Color) uint64 {
	fb := fallbackRGBBytes(fallback)
	h := fnv64Offset
	add := func(x, y int) bool {
		c := resolveSnapshotRGBBytes(snapshotBG, x, y, fb)
		for _, v := range c {
			h ^= uint64(v)
			h *= fnv64Prime
		}
		return true
	}
	if body.H == 1 {
		add(body.X, body.Y)
		add(body.X+body.W-1, body.Y)
		return h
	}
	ringX, ringY := perimeterRingWidths(rect, body, cfg, physCW, proto)
	forEachRingCell(rect, ringX, ringY, add)
	return h
}

func isUniformPerimeterBG(rect, body Rect, cfg morphVisual, physCW int, proto GraphicsMode, snapshotBG *bgSnapshot, fallback Color) ([3]uint8, [3]float64, bool) {
	fb := fallbackRGBBytes(fallback)
	toSRGB := func(c [3]uint8) [3]float64 {
		return [3]float64{float64(c[0]) / 255.0, float64(c[1]) / 255.0, float64(c[2]) / 255.0}
	}
	if body.H == 1 {
		if body.W < 2 {
			return fb, [3]float64{}, false
		}
		first := resolveSnapshotRGBBytes(snapshotBG, body.X, body.Y, fb)
		if resolveSnapshotRGBBytes(snapshotBG, body.X+body.W-1, body.Y, fb) != first {
			return fb, [3]float64{}, false
		}
		if cfg.Glass && body.W > 2 && resolveSnapshotRGBBytes(snapshotBG, body.X+1, body.Y, fb) != first {
			return fb, [3]float64{}, false
		}
		return first, toSRGB(first), true
	}

	ringX, ringY := perimeterRingWidths(rect, body, cfg, physCW, proto)
	if ringY*2 > rect.H || ringX*2 > rect.W {
		return fb, [3]float64{}, false
	}
	first := resolveSnapshotRGBBytes(snapshotBG, rect.X, rect.Y, fb)
	ok := forEachRingCell(rect, ringX, ringY, func(x, y int) bool {
		return resolveSnapshotRGBBytes(snapshotBG, x, y, fb) == first
	})
	if !ok {
		return fb, [3]float64{}, false
	}
	return first, toSRGB(first), true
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
