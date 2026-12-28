// Package chroma computes with colors: it mixes them, reads and prints them, and tells how much contrast they have. A
// color is the number that package pack makes of it.
package chroma

import (
	"image/color"
	"math"

	"github.com/lotekrelay/matrix/internal/pack"
)

// DarkPage is the page of the built-in dark theme. The terminal's own color counts as it where math needs a value.
const DarkPage uint64 = 0x282828

// Colors without a value of their own.
const (
	terminals   = uint64(pack.ColorDefault) << 56
	transparent = uint64(pack.ColorTransparent) << 56
)

// Black and white.
const (
	Black uint64 = uint64(pack.ColorRGB) << 56
	White uint64 = 0xFFFFFF
)

// OKLCH returns the opaque color with a lightness and a chroma in [0, 1] and a hue in degrees.
func OKLCH(l, ch, h float64) uint64 {
	h = turn(h)
	if math.Round(h/360*channelSteps) == channelSteps { // It would round up to a whole turn, which is 0.
		h = 0
	}
	return pack.OKLCH(unit(l), unit(ch), h)
}

// NRGBA returns the 8-bit sRGB channels of c. One that depends on the scheme is taken for a dark one.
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

// ToOKLCH returns the lightness, the chroma, the hue in degrees, and the alpha of c.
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

// Alpha returns c with the alpha a in [0, 1].
func Alpha(c uint64, a float64) uint64 {
	return withOpacity(c, toByte(a))
}

// Opaque returns c without anything showing through.
func Opaque(c uint64) uint64 {
	return withOpacity(c, 255)
}

// Flat returns c as plain sRGB, which takes no more math to draw.
func Flat(c uint64) uint64 {
	n := NRGBA(c)
	return withOpacity(pack.RGB(n.R, n.G, n.B), n.A)
}

// DeltaL returns c with its lightness moved by dl.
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

// Mix returns the color a share t of the way from a to b in sRGB, as CSS color-mix() does. Channels are weighed by
// alpha, so that a transparent color only gives its transparency.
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

// Gradient returns the color at t in [0, 1] along evenly spaced stops.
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

// blend returns the color a share t of the way from a to b in OKLab, where equal steps look equal.
func blend(a, b uint64, t float64) uint64 {
	if hasSides(a) || hasSides(b) {
		return bothSides(a, b, func(a, b uint64) uint64 { return blend(a, b, t) })
	}
	alphaA, alphaB := float64(NRGBA(a).A)*(1-t), float64(NRGBA(b).A)*t
	alpha := math.Round(alphaA + alphaB)
	if alpha == 0 {
		return transparent
	}
	// A transparent stop has no color of its own to give, so a fade keeps its hue.
	t = alphaB / (alphaA + alphaB)
	from, to := labOf(a), labOf(b)
	mixed := oklab{l: lerp(from.l, to.l, t), a: lerp(from.a, to.a, t), b: lerp(from.b, to.b, t)}
	return withOpacity(pack.RGB(mixed.srgb()), uint8(alpha))
}

// BlendOver returns c laid over dst.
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

// withOpacity returns c with the alpha a from 0 to 255. An opaque RGB color is the plain number that it can be written
// as, so that equal colors compare equal.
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

// bothSides computes a color from a and b for either scheme.
func bothSides(a, b uint64, compute func(a, b uint64) uint64) uint64 {
	light := compute(pack.ForScheme(a, false), pack.ForScheme(b, false))
	dark := compute(pack.ForScheme(a, true), pack.ForScheme(b, true))
	if light == dark {
		return light
	}
	return pack.LightDark(light, dark)
}
