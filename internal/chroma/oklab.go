package chroma

import (
	"math"

	"github.com/lotekrelay/matrix/internal/pack"
)

// linearLight is the linear value of each 8-bit sRGB channel.
var linearLight = func() (t [256]float64) {
	for i := range t {
		t[i] = srgbToLinear(float64(i) / 255)
	}
	return t
}()

// oklab is a color in the rectangular OKLab space.
type oklab struct {
	l, a, b float64
}

// labOf returns c in OKLab, by its sRGB channels unless it was made in OKLCH.
func labOf(c uint64) oklab {
	if v := pack.ForScheme(c, true); pack.KindOf(v) == pack.ColorOKLCH {
		return oklabOf(pack.OKLCHOf(v))
	}
	n := NRGBA(c)
	return labOfLinear(linearLight[n.R], linearLight[n.G], linearLight[n.B])
}

// oklabOf returns the color with a lightness, a chroma and a hue in degrees.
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

// polar returns the chroma and the hue of p. A grey has the hue 0.
func (p oklab) polar() (ch, h float64) {
	if ch = math.Hypot(p.a, p.b); ch > 1e-7 {
		h = turn(math.Atan2(p.b, p.a) * 180 / math.Pi)
	}
	return ch, h
}

// srgb returns the 8-bit channels of p. What lies outside of sRGB has each linear channel cut off at its end.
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

// toByte returns v in [0, 1] as a number from 0 to 255.
func toByte(v float64) uint8 {
	return uint8(math.Round(unit(v) * 255))
}

// unit returns v within [0, 1], and 0 for what is not a number.
func unit(v float64) float64 {
	if v > 0 {
		return min(v, 1)
	}
	return 0
}

// turn returns the angle h in [0, 360), and 0 for what is not one.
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
