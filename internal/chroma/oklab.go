package chroma

import (
	"math"

	"github.com/lotekrelay/matrix/internal/pack"
)

// linearLight maps each 8-bit sRGB channel value to linear light in [0, 1].
var linearLight = func() (t [256]float64) {
	for i := range t {
		t[i] = srgbToLinear(float64(i) / 255)
	}
	return t
}()

// oklab represents a color in rectangular OKLab coordinates.
type oklab struct {
	l, a, b float64
}

// labOf converts c to OKLab directly from OKLCH if possible, or from sRGB otherwise.
func labOf(c uint64) oklab {
	if v := pack.ForScheme(c, true); pack.KindOf(v) == pack.ColorOKLCH {
		return oklabOf(pack.OKLCHOf(v))
	}
	n := NRGBA(c)
	return labOfLinear(linearLight[n.R], linearLight[n.G], linearLight[n.B])
}

// oklabOf converts OKLCH coordinates (with hue h in degrees) to rectangular OKLab.
func oklabOf(l, ch, h float64) oklab {
	sin, cos := math.Sincos(h * math.Pi / 180)
	return oklab{l: l, a: ch * cos, b: ch * sin}
}

func labOfLinear(r, g, b float64) oklab {
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return oklab{
		l: 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		a: 1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		b: 0.0259040371*l + 0.7827717662*m - 0.8086757660*s,
	}
}

// polar returns p's chroma and hue in degrees, using hue 0 for achromatic colors.
func (p oklab) polar() (ch, h float64) {
	if ch = math.Hypot(p.a, p.b); ch > 1e-7 {
		h = turn(math.Atan2(p.b, p.a) * 180 / math.Pi)
	}
	return ch, h
}

// srgb converts p to 8-bit sRGB channels, clamping out-of-gamut linear channels to [0, 1].
func (p oklab) srgb() (r, g, b uint8) {
	switch {
	case p.l <= 0:
		return 0, 0, 0
	case p.l >= 1:
		return 255, 255, 255
	}
	l := p.l + 0.3963377774*p.a + 0.2158037573*p.b
	m := p.l - 0.1055613458*p.a - 0.0638541728*p.b
	s := p.l - 0.0894841775*p.a - 1.2914855480*p.b
	l, m, s = l*l*l, m*m*m, s*s*s
	return linearToByte(4.0767416621*l - 3.3077115913*m + 0.2309699292*s),
		linearToByte(-1.2684380046*l + 2.6097574011*m - 0.3413193965*s),
		linearToByte(-0.0041960863*l - 0.7034186147*m + 1.7076147010*s)
}

func srgbToLinear(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func linearToByte(v float64) uint8 {
	if v <= 0.0031308 {
		return toByte(12.92 * v)
	}
	return toByte(1.055*math.Pow(v, 1/2.4) - 0.055)
}

// toByte clamps v to [0, 1] and rounds it to an 8-bit value in [0, 255].
func toByte(v float64) uint8 {
	return uint8(math.Round(unit(v) * 255))
}

// unit clamps v to [0, 1], mapping NaN to 0.
func unit(v float64) float64 {
	if v > 0 {
		return min(v, 1)
	}
	return 0
}

// turn wraps angle h in degrees into [0, 360), mapping NaN and Inf to 0.
func turn(h float64) float64 {
	if h = math.Mod(h, 360); h < 0 {
		h += 360
	}
	if math.IsNaN(h) || h >= 360 {
		return 0
	}
	return h
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}
