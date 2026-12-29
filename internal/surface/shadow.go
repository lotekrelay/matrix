package surface

import (
	"math"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/style"
)

// layer describes a blurred shadow or highlight cast from a surface outline.
type layer struct {
	offset float64 // Translation along each axis in pixels.
	sigma  float64 // Gaussian blur standard deviation in pixels.
	spread float64 // Inward shrink of the outline in pixels.
	color  [3]float64
	alpha  float64
}

func newLayer(offset, sigma, spread float64, c style.Color, alpha float64) layer {
	r, g, b, a := channels(c)
	return layer{offset: offset, sigma: sigma, spread: spread, color: [3]float64{r, g, b}, alpha: min(a*alpha, 1)}
}

// layers holds the outer cast layers and inner shading layers for a surface.
type layers struct {
	outer [2]layer // Index 0 shifts toward the light; index 1 shifts away.
	inner [2]layer // Index 0 shades from the far edge; index 1 shades from the lit edge.
}

// Per-elevation outer shadow parameters at referenceHeight (16 px cell height):
// raisedShadow stores {darkOffset, darkBlur, lightOffset, lightBlur};
// glassShadow stores {farOffset, blur}.
var (
	raisedShadow = [...][4]float64{
		{0, 0, 0, 0},
		{1.28, 3.2, 1.28, 1.6},
		{1.6, 4.8, 1.6, 3.2},
		{4.8, 4.8, 3.2, 3.2},
		{8.0, 9.6, 5.6, 6.4},
		{11.2, 11.2, 8.8, 11.2},
	}
	glassShadow = [...][2]float64{
		{0, 0},
		{1.28, 6.4},
		{1.6, 6.4},
		{4.8, 8.0},
		{8.0, 9.6},
		{12.8, 11.2},
	}
)

const (
	glassNearOffset = 0.32 // Offset of the tighter shadow layer on glass surfaces, at referenceHeight.
	domeSpread      = 1.6  // Inward spread for convex relief shading, at referenceHeight.
	defaultDepth    = 0.06 // Default ShadowIntensity when unset.
)

// atLevel linearly interpolates table at elevation level, clamping to the last entry.
func atLevel[T [2]float64 | [4]float64](table []T, level float64) (v T) {
	at := min(level, float64(len(table)-1))
	i := int(at)
	v = table[i]
	if t := at - float64(i); t > 0 {
		for ch := range len(v) {
			v[ch] += (table[i+1][ch] - v[ch]) * t
		}
	}
	return v
}

// layers computes the outer and inner shading layers for l scaled to cellW by cellH pixels.
func (l *Look) layers(cellW, cellH float64) (s layers) {
	scale := cellH / referenceHeight
	level := l.Elevation
	depth := math.Abs(level)
	switch {
	case level < 0:
		s.inner = l.wellLayers(depth, cellW, cellH)
	case l.Relief == style.ReliefConvex && level > 0:
		s.inner = l.domeLayers(level, scale)
	case l.Relief == style.ReliefWell && level > 0:
		s.inner = l.wellLayers(depth, cellW, cellH)
	case l.Relief == style.ReliefBevel && level > 0:
		s.inner = l.bevelLayers(level, scale)
	}
	if l.casts() {
		s.outer = l.castLayers(max(depth, 1), scale)
	}
	return s
}

// castLayers returns the outer shadow and highlight layers cast behind the surface.
func (l *Look) castLayers(level, scale float64) (outer [2]layer) {
	if l.ShadowColor != style.NoColor {
		// Custom shadow colors render a single drop shadow with no opposite highlight.
		outer[1] = newLayer((2.0+1.4*level)*scale, (3.2+1.5*level)*scale, 0, l.ShadowColor, l.intensity())
		return outer
	}
	light, dark := l.shades()
	if l.isGlass() {
		// Translucent glass uses two dark shadow layers instead of a bright opposite highlight.
		size := atLevel(glassShadow[:], level)
		outer[0] = newLayer(glassNearOffset*scale, size[1]/2*scale, 0, dark, 1)
		outer[1] = newLayer(size[0]*scale, size[1]/2*scale, 0, dark, 1)
		return outer
	}
	size := atLevel(raisedShadow[:], level)
	outer[0] = newLayer(size[2]*scale, size[3]/2*scale, 0, light, 1)
	outer[1] = newLayer(size[0]*scale, size[1]/2*scale, 0, dark, 1)
	return outer
}

// domeLayers returns inner shading for convex relief, darkening edges away from the light.
func (l *Look) domeLayers(level, scale float64) (inner [2]layer) {
	size := atLevel(raisedShadow[:], level)
	light, dark := l.shades()
	spread := domeSpread * scale
	inner[0] = newLayer(size[2]*scale, size[3]/2*scale, spread, dark, 1)
	inner[1] = newLayer(size[0]*scale, size[1]/2*scale, spread, light, 1)
	return inner
}

// wellLayers returns inner shading for recessed surfaces, darkening the lit edge
// where the surrounding lip casts a shadow inward.
func (l *Look) wellLayers(depth, cellW, cellH float64) (inner [2]layer) {
	lip, dark := l.shades()
	if !l.isGlass() {
		deeper := max(depth-1, 0) / float64(style.MaxElevation-1)
		if l.isLight() {
			dark = dark.DeltaL(-0.105 * deeper)
		} else {
			lip, dark = lip.DeltaL(0.09*deeper), dark.DeltaL(-0.10*deeper)
		}
	}
	sigma := min(cellW*0.24, cellH*0.14)
	strength := (0.84 + 0.14*depth/float64(style.MaxElevation)) * min(depth, 1)
	inner[0] = newLayer(sigma*1.15, sigma, 0, lip, strength*0.88)
	inner[1] = newLayer(sigma*1.15, sigma, 0, dark, strength)
	return inner
}

// bevelLayers returns tight inner shading for beveled edges: lit toward the light
// source and darkened opposite it.
func (l *Look) bevelLayers(level, scale float64) (inner [2]layer) {
	strength := (0.45 + 0.09*level) * min(level, 1)
	light, dark := l.shades()
	inner[0] = newLayer(1.1*scale, 0.55*scale, 0, dark, strength)
	inner[1] = newLayer(1.1*scale, 0.55*scale, 0, light, strength)
	return inner
}

// shades returns the highlight and shadow colors for l, using translucent
// variants for glass surfaces.
func (l *Look) shades() (light, dark style.Color) {
	if !l.isGlass() {
		return l.ShadowLight, l.ShadowDark
	}
	alpha := 0.18
	if l.isLight() {
		alpha = 0.08
	}
	return l.ShadowLight.Alpha(0.60), style.Black.Alpha(min(alpha*l.intensity(), 1))
}

// intensity returns the relative shadow strength multiplier for custom and glass shadows.
func (l *Look) intensity() float64 {
	if l.ShadowIntensity > 0 {
		return min(l.ShadowIntensity/defaultDepth, 1.6)
	}
	return 1
}

// isLight reports whether l.Page has light-mode luminance.
func (l *Look) isLight() bool {
	return chroma.Luminance(uint64(l.Page)) > 0.179
}

// isGlass reports whether l.Fill is translucent (alpha strictly between 0 and 1).
func (l *Look) isGlass() bool {
	_, _, _, a := channels(l.Fill)
	return a > 0 && a < 1
}

// Maximum visible 8-bit channel deltas permitted at the outermost pixel (Edge)
// and one pixel inward (NearEdge) of the shadow bounds to prevent visible clipping.
const (
	castEdge       = 2.0
	castNearEdge   = 8.0
	rippleEdge     = 0.7
	rippleNearEdge = 2.5
)

const (
	edgeGuard    = 2.0 // Fade width in pixels along the area boundary.
	softSigma    = 1.6 // Minimum preferred shadow sigma at referenceHeight when space is tight.
	rippleMargin = 2.5 // Pixel clearance between the widest ripple ring and the area boundary.
)

// cast is an outer shadow layer fitted within the available pixel margin.
type cast struct {
	hx, hy, radius float64 // Outline half-extents and corner radius.
	dx, dy         float64 // Shadow offset in pixels.
	sx, sy         float64 // Blur sigma per axis in pixels.
	color          [3]float64
	alpha          float64
}

// room describes the surface outline and surrounding pixel margin available for shadows.
type room struct {
	hx, hy, radius float64 // Outline half-extents and corner radius.
	x, y           float64 // Available margin in pixels horizontally and vertically.
	soft           float64 // Minimum preferred blur sigma.
}

// fit scales layer s by factor in direction (dx, dy) and shrinks its offset,
// sigma, or outline so its 8-bit channel impact stays within edge and nearEdge
// at the boundaries of r.
func (r *room) fit(s layer, factor, dx, dy, strength, edge, nearEdge float64) cast {
	z0, z1 := 0.0, 0.0
	if strength > 0 {
		z0, z1 = tail(edge/strength), tail(nearEdge/strength)
	}
	offset, sigma := s.offset*factor, s.sigma*factor
	ox, sx, ix := fitAxis(offset, sigma, r.x, z0, z1, r.soft)
	oy, sy, iy := fitAxis(offset, sigma, r.y, z0, z1, r.soft)
	c := cast{
		hx: max(0.5, r.hx-ix), hy: max(0.5, r.hy-iy),
		dx: dx * ox, dy: dy * oy,
		sx: sx, sy: sy,
		color: s.color, alpha: s.alpha,
	}
	c.radius = min(r.radius, c.hx, c.hy)
	return c
}

// fitAxis scales offset and sigma along one axis so the shadow decays within
// room pixels, given required sigma counts z0 (outermost pixel) and z1 (one
// pixel inward). If scaling would drop sigma below soft, it keeps soft and
// returns a positive outline inset instead.
func fitAxis(offset, sigma, room, z0, z1, soft float64) (o, s, inset float64) {
	k := 1.0
	if end := offset + z0*sigma; end > room-0.5 {
		k = min(k, (room-0.5)/end)
	}
	if end := offset + z1*sigma; end > room-1.5 {
		k = min(k, (room-1.5)/end)
	}
	k = max(k, 0)
	o, s = offset*k, sigma*k
	if least := min(sigma, soft); s < least {
		s = least
		if left := min(room-0.5-z0*s, room-1.5-z1*s); left >= 0 {
			o = min(o, left)
		} else {
			o, inset = 0, -left
		}
	}
	return o, s, inset
}

// tail returns the distance in sigmas at which a Gaussian-blurred edge falls to t.
func tail(t float64) float64 {
	if t >= 0.5 {
		return 0
	}
	lo, hi := 0.0, 3.96
	for range 30 {
		mid := (lo + hi) / 2
		if blurred(mid, 1) > t {
			lo = mid
		} else {
			hi = mid
		}
	}
	return hi
}

// strengths returns each layer's peak 8-bit channel delta over behind.
// Layers shifting the background in the same direction combine additively.
func strengths(pair [2]layer, behind [3]float64) [2]float64 {
	var strength, sign [2]float64
	for i, s := range pair {
		if s.alpha <= 0 {
			continue
		}
		most, sum := 0.0, 0.0
		for ch, v := range s.color {
			d := v - behind[ch]
			most = max(most, math.Abs(d))
			sum += d
		}
		strength[i], sign[i] = most*s.alpha*255, 1
		if sum < 0 {
			sign[i] = -1
		}
	}
	if sign[0]*sign[1] > 0 {
		both := strength[0] + strength[1]
		return [2]float64{both, both}
	}
	return strength
}

// weight evaluates c's blurred coverage in [0, 1] at center-relative point (x, y).
func (c *cast) weight(x, y float64) float64 {
	x, y = math.Abs(x-c.dx), math.Abs(y-c.dy)
	if c.sx == c.sy {
		return blurred(corner(x-(c.hx-c.radius), y-(c.hy-c.radius), c.radius), c.sx)
	}
	qx, qy := x-(c.hx-c.radius), y-(c.hy-c.radius)
	w := blurred(qx-c.radius, c.sx)
	if w <= 0 {
		return 0
	}
	w = min(w, blurred(qy-c.radius, c.sy))
	if w > 0 && qx > 0 && qy > 0 {
		d := math.Hypot(qx, qy)
		w = min(w, blurred(d-c.radius, math.Sqrt(c.sx*c.sx*qx*qx+c.sy*c.sy*qy*qy)/d))
	}
	return w
}

// blurred evaluates a Gaussian-blurred step edge (0.5*erfc(d/(sigma*sqrt(2))))
// at signed distance d outside the edge, accurate to 1e-7.
func blurred(d, sigma float64) float64 {
	if sigma <= 0.001 {
		if d <= 0 {
			return 1
		}
		return 0
	}
	x := d / (sigma * math.Sqrt2)
	switch {
	case x >= 2.8:
		return 0
	case x <= -2.8:
		return 1
	}
	ax := math.Abs(x)
	t := 1 / (1 + 0.3275911*ax)
	poly := t * (0.254829592 + t*(-0.284496736+t*(1.421413741+t*(-1.453152027+t*1.061405429))))
	half := 0.5 * poly * math.Exp(-ax*ax)
	if x < 0 {
		return 1 - half
	}
	return half
}
