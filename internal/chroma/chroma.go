// Package chroma implements color mixing, parsing, formatting, and WCAG contrast
// calculations for packed uint64 colors produced by package pack.
package chroma

import (
	"image/color"
	"math"

	"github.com/lotekrelay/matrix/internal/pack"
)

// DarkPage is the default dark theme background color. It is used as the
// concrete RGB value for the terminal default color during color math.
const DarkPage uint64 = 0x282828

const (
	terminals   = uint64(pack.ColorDefault) << 56
	transparent = uint64(pack.ColorTransparent) << 56
)

// Black and White are opaque black and white packed sRGB colors.
const (
	Black uint64 = uint64(pack.ColorRGB) << 56
	White uint64 = 0xFFFFFF
)

// OKLCH returns an opaque packed color with lightness l and chroma ch in [0, 1] and hue h in degrees.
func OKLCH(l, ch, h float64) uint64 {
	h = turn(h)
	if math.Round(h/360*channelSteps) == channelSteps { // Wrap quantized hues that round up to 360 degrees.
		h = 0
	}
	return pack.OKLCH(unit(l), unit(ch), h)
}

// NRGBA converts c to 8-bit sRGB channels. Light-dark colors resolve to their dark variant.
func NRGBA(c uint64) color.NRGBA {
	c = pack.ForScheme(c, true)
	if c == 0 {
		return color.NRGBA{}
	}
	n := color.NRGBA{A: pack.Opacity(c)}
	switch pack.KindOf(c) {
	case pack.ColorDefault:
		n.R, n.G, n.B = pack.RGBOf(DarkPage)
	case pack.ColorTransparent:
	case pack.ColorANSI:
		n.R, n.G, n.B = paletteRGB(pack.ANSIOf(c))
	case pack.ColorOKLCH:
		n.R, n.G, n.B = labOf(c).srgb()
	default:
		n.R, n.G, n.B = pack.RGBOf(c)
	}
	return n
}

// ToOKLCH returns the OKLCH lightness, chroma, hue in degrees, and alpha in [0, 1] of c.
func ToOKLCH(c uint64) (l, ch, h, a float64) {
	c = pack.ForScheme(c, true)
	if c != 0 {
		a = float64(pack.Opacity(c)) / 255
	}
	if pack.KindOf(c) == pack.ColorOKLCH {
		l, ch, h = pack.OKLCHOf(c)
		return l, ch, h, a
	}
	p := labOf(c)
	ch, h = p.polar()
	return p.l, ch, h, a
}

// Alpha returns c with its opacity set to a, clamped to [0, 1].
func Alpha(c uint64, a float64) uint64 {
	return withOpacity(c, toByte(a))
}

// Opaque returns c with full opacity.
func Opaque(c uint64) uint64 {
	return withOpacity(c, 255)
}

// Flat resolves c to a direct sRGB packed color.
func Flat(c uint64) uint64 {
	n := NRGBA(c)
	return withOpacity(pack.RGB(n.R, n.G, n.B), n.A)
}

// DeltaL shifts c's OKLCH lightness by dl while preserving its opacity.
func DeltaL(c uint64, dl float64) uint64 {
	switch {
	case hasSides(c):
		return bothSides(c, c, func(c, _ uint64) uint64 { return DeltaL(c, dl) })
	case c == 0 || c == transparent:
		return c
	}
	l, ch, h, _ := ToOKLCH(c)
	return withOpacity(OKLCH(l+dl, ch, h), pack.Opacity(c))
}

// Mix interpolates from a to b by t in [0, 1] in sRGB, matching CSS color-mix().
// Channels are weighted by alpha so transparent colors do not bleed their RGB values.
func Mix(a, b uint64, t float64) uint64 {
	switch t = unit(t); {
	case t == 0:
		return a
	case t == 1:
		return b
	case hasSides(a) || hasSides(b):
		return bothSides(a, b, func(a, b uint64) uint64 { return Mix(a, b, t) })
	}
	x, y := NRGBA(a), NRGBA(b)
	wx, wy := float64(x.A)*(1-t), float64(y.A)*t
	alpha := math.Round(wx + wy)
	if alpha == 0 {
		return transparent
	}
	wy /= wx + wy
	channel := func(x, y uint8) uint8 { return uint8(math.Round(lerp(float64(x), float64(y), wy))) }
	return withOpacity(pack.RGB(channel(x.R, y.R), channel(x.G, y.G), channel(x.B, y.B)), uint8(alpha))
}

// Gradient samples evenly spaced color stops at t in [0, 1], blending in OKLab.
// It returns 0 if stops is empty.
func Gradient[C ~uint64](t float64, stops []C) uint64 {
	if len(stops) == 0 {
		return 0
	}
	at, t := math.Modf(unit(t) * float64(len(stops)-1))
	if t == 0 {
		return uint64(stops[int(at)])
	}
	return blend(uint64(stops[int(at)]), uint64(stops[int(at)+1]), t)
}

// blend interpolates from a to b by t in [0, 1] in OKLab.
func blend(a, b uint64, t float64) uint64 {
	if hasSides(a) || hasSides(b) {
		return bothSides(a, b, func(a, b uint64) uint64 { return blend(a, b, t) })
	}
	alphaA, alphaB := float64(NRGBA(a).A)*(1-t), float64(NRGBA(b).A)*t
	alpha := math.Round(alphaA + alphaB)
	if alpha == 0 {
		return transparent
	}
	// Weight by alpha so fading to or from transparent preserves the opaque stop's hue.
	t = alphaB / (alphaA + alphaB)
	from, to := labOf(a), labOf(b)
	mixed := oklab{l: lerp(from.l, to.l, t), a: lerp(from.a, to.a, t), b: lerp(from.b, to.b, t)}
	return withOpacity(pack.RGB(mixed.srgb()), uint8(alpha))
}

// BlendOver composites c over dst using standard source-over alpha blending.
func BlendOver(c, dst uint64) uint64 {
	switch {
	case hasSides(c) || hasSides(dst):
		return bothSides(c, dst, BlendOver)
	case c == 0 || pack.Opacity(c) == 0:
		return dst
	case dst == 0 || pack.Opacity(c) == 255:
		return c
	}
	s, d := NRGBA(c), NRGBA(dst)
	over := uint32(s.A) * 255
	under := uint32(d.A) * uint32(255-s.A)
	all := over + under
	channel := func(s, d uint8) uint8 { return uint8((uint32(s)*over + uint32(d)*under + all/2) / all) }
	return withOpacity(pack.RGB(channel(s.R, d.R), channel(s.G, d.G), channel(s.B, d.B)), uint8((all+127)/255))
}

// withOpacity sets c's alpha to a (0-255), normalizing opaque RGB colors to their
// canonical representation so equal colors compare equal.
func withOpacity(c uint64, a uint8) uint64 {
	switch {
	case a == 255 && pack.Opacity(c) == 255, pack.KindOf(c) == pack.ColorTransparent:
		return c
	case a == 255 && pack.KindOf(c) == pack.ColorRGB:
		return pack.RGB(pack.RGBOf(c))
	}
	return pack.WithOpacity(c, a)
}

func hasSides(c uint64) bool {
	return pack.KindOf(c) == pack.ColorLightDark
}

// bothSides evaluates compute separately for light and dark schemes and repacks the result.
func bothSides(a, b uint64, compute func(a, b uint64) uint64) uint64 {
	light := compute(pack.ForScheme(a, false), pack.ForScheme(b, false))
	dark := compute(pack.ForScheme(a, true), pack.ForScheme(b, true))
	if light == dark {
		return light
	}
	return pack.LightDark(light, dark)
}
