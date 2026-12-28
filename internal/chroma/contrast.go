package chroma

import "github.com/lotekrelay/matrix/internal/pack"

// midLuminance is the luminance from which on black has more contrast than white.
const midLuminance = 0.179

// Luminance returns the relative luminance of c by WCAG.
func Luminance(c uint64) float64 {
	n := NRGBA(c)
	return 0.2126*linearLight[n.R] + 0.7152*linearLight[n.G] + 0.0722*linearLight[n.B]
}

// Contrast returns the WCAG contrast ratio of ink over the opaque ground, from 1 to 21.
func Contrast(ink, ground uint64) float64 {
	a, b := Luminance(BlendOver(ink, ground)), Luminance(ground)
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}

// InkOn returns black or white, whichever has more contrast over ground. It always is enough for text.
func InkOn(ground uint64) uint64 {
	if Luminance(ground) > midLuminance {
		return Black
	}
	return White
}

// Legible returns ink with at least the given contrast over ground, which is opaque. It moves no further from its
// lightness than that takes, and keeps its hue as long as it can.
func Legible(ink, ground uint64, want float64) uint64 {
	if Contrast(ink, ground) >= want {
		return ink
	}
	const step = 0.02
	end := InkOn(ground)
	dl := step
	if end == Black {
		dl = -step
	}
	l, ch, h, _ := ToOKLCH(ink)
	for l += dl; l > 0 && l < 1; l += dl {
		if c := pack.RGB(oklabOf(l, ch, h).srgb()); Contrast(c, ground) >= want {
			return c
		}
	}
	return end
}
