package surface

import (
	"math"

	"github.com/lotekrelay/matrix/style"
)

// shader evaluates pixel colors for a multi-row surface in pixel coordinates
// relative to the top-left corner of cut.area.
type shader struct {
	w, h           float64 // Area dimensions in pixels.
	cx, cy         float64 // Surface center.
	hx, hy, radius float64 // Surface half-extents and corner radius.
	padX, padY     float64 // Margin between area boundary and surface edge.

	fill      [4]float64 // Premultiplied RGBA fill color.
	rim       [4]float64 // Premultiplied RGBA rim color.
	rimWidth  float64
	glint     bool
	lightX    float64 // Light source direction per axis (-1 or 1).
	lightY    float64
	fillX0    float64 // Pixel bounds of the interior cell region.
	fillX1    float64
	fillY0    float64
	fillY1    float64
	reach     float64       // Maximum distance inner shading can extend without creating a seam at the fill cells.
	behind    [2][3]float64 // Per-channel darkest and brightest background RGB values.
	hasAround bool          // True when outer shadows or ripples exist.

	inner   [2]inset
	outer   [2]cast
	ripples []ring

	spread float64 // Maximum reach of any shadow from the surface edge.
}

// inset is an inner shading layer cast onto the surface from its edge.
type inset struct {
	layer
	dx, dy float64
	fade   float64 // Distance in pixels over which shading fades out toward the interior cells.
}

// ring is one expanding or contracting wave of a ripple effect.
type ring struct {
	hx, hy, radius float64 // Inner boundary half-extents and corner radius.
	casts          [2]cast
}

// newShader builds a shader for l given the per-channel darkest and brightest
// background RGB values behind the surface.
func newShader(l *Look, c *cut, darkest, brightest [3]float64) *shader {
	cellW, cellH := float64(l.Cell.X), float64(l.Cell.Y)
	scale := cellH / referenceHeight
	s := &shader{
		behind: [2][3]float64{darkest, brightest},
		w:      float64(c.area.W) * cellW, h: float64(c.area.H) * cellH,
		fill: premultiplied(l.Fill), rim: premultiplied(l.Rim),
		rimWidth: max(1, math.Round(scale)), glint: l.Glint,
		lightX: -1, lightY: -1,
	}
	if l.Light.Has(style.Right) {
		s.lightX = 1
	}
	if l.Light.Has(style.Bottom) {
		s.lightY = 1
	}
	s.cx, s.cy = s.w/2, s.h/2

	ringX, ringY := float64(c.halo+1)*cellW, float64(c.halo+1)*cellH
	s.fillX0, s.fillX1, s.fillY0, s.fillY1 = ringX, s.w-ringX, ringY, s.h-ringY
	// Place the surface edge along the center of the element's outermost cells.
	s.padX, s.padY = math.Round((float64(c.halo)+0.5)*cellW), math.Round((float64(c.halo)+0.5)*cellH)
	if c.halo == 0 && l.Size.H == 3 && l.Size.W >= 3 {
		// Give 3-row single-line controls tighter vertical and wider horizontal padding.
		s.padX, s.padY = math.Round(cellW*0.25), math.Round(cellH*0.54)
	}
	if s.padX*2 >= s.w-2 {
		s.padX = max(0, math.Floor((s.w-2)/4))
	}
	if s.padY*2 >= s.h-2 {
		s.padY = max(0, math.Floor((s.h-2)/4))
	}
	s.hx, s.hy = s.w/2-s.padX, s.h/2-s.padY
	s.radius = min(radiusPixels(l.Radius, 2*min(s.hx, s.hy), scale), roundest(ringX-s.padX, ringY-s.padY))
	s.reach = max(1, min(ringX-s.padX, ringY-s.padY))

	s.addLayers(l.layers(cellW, cellH), scale)
	if l.ripples() {
		s.addRipple(l, scale)
	}
	return s
}

// radiusPixels returns the corner radius in pixels for a surface whose shorter side is size pixels.
func radiusPixels(r style.Radius, size, scale float64) float64 {
	var px float64
	switch r {
	case style.RadiusNone:
	case style.RadiusSM:
		px = 6
	case style.RadiusLG:
		px = 16
	case style.RadiusXL:
		px = 19.2
	case style.RadiusPill:
		px = math.Inf(1)
	default:
		px = 10
	}
	return min(px*scale, max(1, size*0.49))
}

// roundest returns the largest corner radius that still fully covers a pixel
// at distance (x, y) from the corner's edges.
func roundest(x, y float64) float64 {
	x, y = x+0.5, y+0.5 // Require the pixel center to sit at least 0.5 px inside the curve.
	sum := x + y - 0.5
	return sum + math.Sqrt(max(sum*sum-x*x-y*y+0.25, 0))
}

// toward returns the offset direction for layer i: toward the light for 0, away for 1.
func (s *shader) toward(i int) (dx, dy float64) {
	if i == 0 {
		return s.lightX, s.lightY
	}
	return -s.lightX, -s.lightY
}

func (s *shader) addLayers(l layers, scale float64) {
	around := room{hx: s.hx, hy: s.hy, radius: s.radius, x: s.padX, y: s.padY, soft: softSigma * scale}
	strength := s.strengths(l.outer)
	for i, out := range l.outer {
		if out.alpha > 0 {
			dx, dy := s.toward(i)
			s.outer[i] = around.fit(out, 1, dx, dy, strength[i], castEdge, castNearEdge)
			s.hasAround = true
			s.extend(out)
		}
	}
	for i, in := range l.inner {
		if in.alpha > 0 {
			dx, dy := s.toward(i)
			s.inner[i] = inset{
				layer: in, dx: dx * in.offset, dy: dy * in.offset,
				fade: min(max(1.7*in.sigma, 1.5), s.reach),
			}
			s.extend(in)
		}
	}
}

// strengths returns the maximum 8-bit channel shift each layer can produce over
// the darkest and brightest backgrounds in s.behind.
func (s *shader) strengths(pair [2]layer) (most [2]float64) {
	for _, behind := range s.behind {
		for i, v := range strengths(pair, behind) {
			most[i] = max(most[i], v)
		}
	}
	return most
}

func (s *shader) extend(l layer) {
	s.spread = max(s.spread, l.offset+3.2*l.sigma+l.spread)
}

// addRipple adds two out-of-phase ripple rings rendered as outward-shifted shadows.
func (s *shader) addRipple(l *Look, scale float64) {
	cast := l.castLayers(max(l.Elevation, 1), scale)
	var grown, alpha [2]float64
	total := 0.0
	for i := range grown {
		_, phase := math.Modf(l.Phase + float64(i)/2)
		if l.Ripple == style.RippleIn {
			grown[i], alpha[i] = rippleIn(phase)
		} else {
			grown[i], alpha[i] = rippleOut(phase)
		}
		total += alpha[i]
	}
	travelX, travelY := max(0, s.padX-rippleMargin), max(0, s.padY-rippleMargin)
	strength := s.strengths(cast)
	for i := range grown {
		if alpha[i] <= 0.004 {
			continue
		}
		x, y := grown[i]*travelX, grown[i]*travelY
		r := ring{hx: s.hx + x, hy: s.hy + y, radius: s.radius + min(x, y)}
		around := room{
			hx: r.hx, hy: r.hy, radius: r.radius, x: s.padX - x, y: s.padY - y, soft: softSigma * scale,
		}
		for j, out := range cast {
			if out.alpha > 0 {
				dx, dy := s.toward(j)
				r.casts[j] = around.fit(out, 1+grown[i], dx, dy, strength[j]*total, rippleEdge, rippleNearEdge)
				r.casts[j].alpha *= alpha[i]
			}
		}
		s.ripples = append(s.ripples, r)
		s.hasAround = true
	}
	s.spread = max(s.spread, max(travelX, travelY)+2*(cast[1].offset+3.2*cast[1].sigma))
}

// rippleOut returns the normalized radius progress and opacity of an outward ripple at phase in [0, 1).
func rippleOut(phase float64) (grown, alpha float64) {
	if phase < 0.25 {
		return phase, phase / 0.25
	}
	return phase, (1 - phase) / 0.75
}

// rippleIn returns the normalized radius progress and opacity of an inward ripple at phase in [0, 1).
func rippleIn(phase float64) (grown, alpha float64) {
	grown = 1 - easeOut(phase)
	if phase < 0.75 {
		return grown, easeOut(phase / 0.75)
	}
	return grown, 1 - easeOut((phase-0.75)/0.25)
}

// easeOut evaluates the CSS ease-out curve, cubic-bezier(0, 0, 0.58, 1).
func easeOut(t float64) float64 {
	if t <= 0 || t >= 1 {
		return min(max(t, 0), 1)
	}
	lo, hi := 0.0, 1.0
	for range 24 {
		m := (lo + hi) / 2
		if 3*(1-m)*m*m*0.58+m*m*m < t {
			lo = m
		} else {
			hi = m
		}
	}
	m := (lo + hi) / 2
	return 3*(1-m)*m*m + m*m*m
}

// ink accumulates premultiplied RGB color and remaining background transmittance.
type ink struct {
	r, g, b, through float64
}

func (k *ink) over(c [3]float64, alpha float64) {
	rest := 1 - alpha
	k.r, k.g, k.b = k.r*rest+c[0]*alpha, k.g*rest+c[1]*alpha, k.b*rest+c[2]*alpha
	k.through *= rest
}

// overPremultiplied composites premultiplied RGBA color c, scaled by share, over k.
func (k *ink) overPremultiplied(c *[4]float64, share float64) {
	rest := 1 - c[3]*share
	k.r, k.g, k.b = k.r*rest+c[0]*share, k.g*rest+c[1]*share, k.b*rest+c[2]*share
	k.through *= rest
}

// put writes k as an 8-bit NRGBA pixel to px, compositing over behind if non-nil.
func (k *ink) put(px []uint8, behind *[3]float64) {
	px = px[:4:4]
	if behind != nil {
		px[0] = toByte(k.r + k.through*behind[0])
		px[1] = toByte(k.g + k.through*behind[1])
		px[2] = toByte(k.b + k.through*behind[2])
		px[3] = 255
		return
	}
	a := min(1, max(1-k.through, k.r, k.g, k.b))
	if a < 1.0/510 {
		px[0], px[1], px[2], px[3] = 0, 0, 0, 0
		return
	}
	px[0], px[1], px[2], px[3] = toByte(k.r/a), toByte(k.g/a), toByte(k.b/a), toByte(a)
}

// at evaluates the surface color at pixel coordinates (px, py).
func (s *shader) at(px, py float64) ink {
	x, y := px-s.cx, py-s.cy
	d := s.distance(x, y)
	covered := unit(0.5 - d)
	out := ink{through: 1}
	if covered < 1 && s.hasAround {
		s.around(&out, px, py)
	}
	if covered == 0 {
		return out
	}
	in := ink{s.fill[0], s.fill[1], s.fill[2], 1 - s.fill[3]}
	s.within(&in, px, py, d)
	if covered == 1 {
		return in
	}
	out.r += (in.r - out.r) * covered
	out.g += (in.g - out.g) * covered
	out.b += (in.b - out.b) * covered
	out.through += (in.through - out.through) * covered
	return out
}

// around composites outer shadows and ripples outside the surface boundary.
func (s *shader) around(k *ink, px, py float64) {
	// Fade outer shadows to zero before the area boundary to avoid hard clipping.
	ex, ey := min(px, s.w-px)-0.5, min(py, s.h-py)-0.5
	if ex <= 0 || ey <= 0 {
		return
	}
	guard := smooth(0, edgeGuard, ex) * smooth(0, edgeGuard, ey)
	x, y := px-s.cx, py-s.cy
	for i := range s.ripples {
		r := &s.ripples[i]
		outside := unit(corner(math.Abs(x)-(r.hx-r.radius), math.Abs(y)-(r.hy-r.radius), r.radius)+0.5) * guard
		if outside <= 0 {
			continue
		}
		for j := range r.casts {
			if c := &r.casts[j]; c.alpha > 0 {
				k.over(c.color, c.weight(x, y)*c.alpha*outside)
			}
		}
	}
	for i := range s.outer {
		if c := &s.outer[i]; c.alpha > 0 {
			k.over(c.color, c.weight(x, y)*c.alpha*guard)
		}
	}
}

// within composites inner shading and the rim onto k at signed edge distance d.
func (s *shader) within(k *ink, px, py, d float64) {
	x, y := px-s.cx, py-s.cy
	beyondX := max(0, s.fillX0-px, px-s.fillX1)
	beyondY := max(0, s.fillY0-py, py-s.fillY1)
	if beyond := min(s.reach+d, max(beyondX, beyondY)); beyond > 0 {
		for i := range s.inner {
			if in := &s.inner[i]; in.alpha > 0 {
				edge := s.distance(x-in.dx, y-in.dy) + in.spread
				k.over(in.color, blurred(-edge, in.sigma)*in.alpha*smooth(0, in.fade, beyond))
			}
		}
	}
	if s.rim[3] > 0 {
		if band := unit(0.5-d) - unit(0.5-d-s.rimWidth); band > 0 {
			if s.glint {
				band *= s.lit(x, y)
			}
			k.overPremultiplied(&s.rim, band)
		}
	}
}

// distance returns the signed distance from the surface boundary for a point
// relative to the center (negative inside, positive outside).
func (s *shader) distance(x, y float64) float64 {
	return corner(math.Abs(x)-(s.hx-s.radius), math.Abs(y)-(s.hy-s.radius), s.radius)
}

// lit returns the rim illumination factor in [0, 1] at center-relative point (x, y):
// 1 on lit edges, 0 on unlit edges, and smoothly blended around transitional corners.
func (s *shader) lit(x, y float64) float64 {
	const step = 0.25
	nx := s.distance(x+step, y) - s.distance(x-step, y)
	ny := s.distance(x, y+step) - s.distance(x, y-step)
	if length := math.Hypot(nx, ny); length > 1e-6 {
		nx, ny = nx/length, ny/length
	}
	across, down := 0.0, 0.0
	if nx*s.lightX > 0 {
		across = 1
	}
	if ny*s.lightY > 0 {
		down = 1
	}
	if across == down {
		return across
	}
	return across + (down-across)*smooth(-0.12, 0.12, math.Abs(ny)-math.Abs(nx))
}

// corner returns the signed distance to a rounded corner of the given radius
// for a point at (x, y) relative to the corner arc center.
func corner(x, y, radius float64) float64 {
	return math.Hypot(max(x, 0), max(y, 0)) + min(max(x, y), 0) - radius
}

// smooth evaluates the cubic Hermite smoothstep of x over [from, to].
func smooth(from, to, x float64) float64 {
	t := unit((x - from) / (to - from))
	return t * t * (3 - 2*t)
}

func unit(v float64) float64 {
	return min(max(v, 0), 1)
}

func toByte(v float64) uint8 {
	return uint8(unit(v)*255 + 0.5)
}

// channels returns the normalized sRGB and alpha channels of c in [0, 1].
func channels(c style.Color) (r, g, b, a float64) {
	n := c.NRGBA()
	return float64(n.R) / 255, float64(n.G) / 255, float64(n.B) / 255, float64(n.A) / 255
}

func rgbOf(c style.Color) [3]float64 {
	r, g, b, _ := channels(c)
	return [3]float64{r, g, b}
}

func premultiplied(c style.Color) [4]float64 {
	r, g, b, a := channels(c)
	return [4]float64{r * a, g * a, b * a, a}
}
