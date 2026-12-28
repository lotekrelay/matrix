package surface

import (
	"math"

	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/style"
)

// layer is a shadow, or a light, that is cast by the outline of a surface.
type layer struct {
	offset float64 // Pixels that it is moved along each axis.
	sigma  float64 // Softness: the standard deviation of its blur in pixels.
	spread float64 // Pixels that its outline is moved inwards.
	color  [3]float64
	alpha  float64
}

func newLayer(offset, sigma, spread float64, c style.Color, alpha float64) layer {
	r, g, b, a := channels(c)
	return layer{offset: offset, sigma: sigma, spread: spread, color: [3]float64{r, g, b}, alpha: min(a*alpha, 1)}
}

// layers are the light and the shadow that a surface casts around itself, and those that fall on it.
type layers struct {
	outer [2]layer // The light toward the corner that the light comes from, and the shadow away from it.
	inner [2]layer // One from the edge away from the light, and one from the edge next to it.
}

// Offset and blur of the light and the shadow around a raised surface, by level, in pixels of a cell that is 16 high.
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
	glassNearOffset = 0.32 // Offset of the closer one of the two shadows of glass.
	domeSpread      = 1.6  // How far the shading of a dome reaches in from its edge.
	defaultDepth    = 0.06 // The ShadowIntensity of a theme that sets none.
)

// atLevel returns the entry of table for a level, in between two of them if the level is.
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

// layers returns the shadows of a look, whose sizes are for cells of the given height and width.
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

// castLayers returns what a surface casts on what is behind it.
func (l *Look) castLayers(level, scale float64) (outer [2]layer) {
	if l.ShadowColor != style.NoColor {
		// A shadow of its own color falls alone, without a light on the other side.
		outer[1] = newLayer((2.0+1.4*level)*scale, (3.2+1.5*level)*scale, 0, l.ShadowColor, l.intensity())
		return outer
	}
	light, dark := l.shades()
	if l.isGlass() {
		// Light would show through it, so it has two shadows instead.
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

// domeLayers returns the shading of a surface that bulges out: dark along the edges away from the light.
func (l *Look) domeLayers(level, scale float64) (inner [2]layer) {
	size := atLevel(raisedShadow[:], level)
	light, dark := l.shades()
	spread := domeSpread * scale
	inner[0] = newLayer(size[2]*scale, size[3]/2*scale, spread, dark, 1)
	inner[1] = newLayer(size[0]*scale, size[1]/2*scale, spread, light, 1)
	return inner
}

// wellLayers returns the shading of a surface that is sunk in: dark along the edges next to the light, which are higher
// than it.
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

// bevelLayers returns the shading of slanted edges around a flat surface: narrow, bright next to the light and dark
// away from it.
func (l *Look) bevelLayers(level, scale float64) (inner [2]layer) {
	strength := (0.45 + 0.09*level) * min(level, 1)
	light, dark := l.shades()
	inner[0] = newLayer(1.1*scale, 0.55*scale, 0, dark, strength)
	inner[1] = newLayer(1.1*scale, 0.55*scale, 0, light, strength)
	return inner
}

// shades returns the colors that light and shadow have on the surface and around it. Those of glass are translucent, as
// it is itself.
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

// intensity returns how strong shadows are that do not have the colors of the theme, which take it into account.
func (l *Look) intensity() float64 {
	if l.ShadowIntensity > 0 {
		return min(l.ShadowIntensity/defaultDepth, 1.6)
	}
	return 1
}

// isLight reports whether the surface is on a light page.
func (l *Look) isLight() bool {
	return chroma.Luminance(uint64(l.Page)) > 0.179
}

// isGlass reports whether what is behind the surface shows through it.
func (l *Look) isGlass() bool {
	_, _, _, a := channels(l.Fill)
	return a > 0 && a < 1
}

// Differences from what is behind them that the edge of an image, or of the room for shadows, must not go beyond, for
// it not to show: in the outermost pixel, and one pixel further in. They are in steps of an 8-bit channel.
const (
	castEdge       = 2.0
	castNearEdge   = 8.0
	rippleEdge     = 0.7
	rippleNearEdge = 2.5
)

const (
	edgeGuard    = 2.0 // Pixels over which shadows fade out along the edge of the room for them.
	softSigma    = 1.6 // Sigma that a shadow keeps where there is little room, for a cell that is 16 high.
	rippleMargin = 2.5 // Pixels between the widest ring of a ripple and the edge of the room.
)

// cast is a layer around a surface, fitted into the room that there is for it.
type cast struct {
	hx, hy, radius float64 // Half the size of its outline, and the radius of its corners.
	dx, dy         float64 // Its offset.
	sx, sy         float64 // Its sigma on each axis.
	color          [3]float64
	alpha          float64
}

// room is the space around an outline that shadows can take up.
type room struct {
	hx, hy, radius float64 // Half the size of the outline, and the radius of its corners.
	x, y           float64 // Pixels beside it, and above and below.
	soft           float64 // Sigma that shadows keep if possible.
}

// fit returns s within the room r, as offset and blurred by a factor. It lies in the direction dx, dy. strength is how
// much it changes what is behind it, in steps of a channel, and edge and nearEdge bound that at the end of the room.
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

// fitAxis returns the offset and the sigma of a shadow on one axis, made smaller until it has faded out at the end of
// room. z0 and z1 are how many sigmas that takes, for the last pixel and the one before it. Where the shadow would get
// harder than soft, its outline is moved in by inset instead.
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

// tail returns how many sigmas from its edge a blurred shape has faded to a share t.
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

// strengths returns how far each of two layers takes something behind them from its color, in steps of a channel.
// Layers that both make it lighter, or both darker, add up.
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

// weight returns how much of c there is at a point relative to the center of the surface.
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

// blurred returns how much there is of a shape with an edge that is blurred by a Gaussian, at the distance d outside of
// that edge. It is accurate to 1e-7.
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
