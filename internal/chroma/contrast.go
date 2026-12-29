package chroma

import "github.com/lotekrelay/matrix/internal/pack"

// midLuminance is the WCAG relative luminance threshold above which black has
// higher contrast than white.
const midLuminance = 0.179

// Luminance returns the WCAG relative luminance of c in [0, 1].
func Luminance(c uint64) float64 {
	n := NRGBA(c)
	return 0.2126*linearLight[n.R] + 0.7152*linearLight[n.G] + 0.0722*linearLight[n.B]
}

// Contrast returns the WCAG contrast ratio (1 to 21) of ink composited over opaque ground.
func Contrast(ink, ground uint64) float64 {
	a, b := Luminance(BlendOver(ink, ground)), Luminance(ground)
	return (max(a, b) + 0.05) / (min(a, b) + 0.05)
}

// InkOn returns [Black] or [White], whichever has higher contrast over ground.
func InkOn(ground uint64) uint64 {
	if Luminance(ground) > midLuminance {
		return Black
	}
	return White
}

// Legible adjusts ink's OKLCH lightness until its contrast over opaque ground
// reaches at least want, preserving hue or returning [Black] or [White] at the limit.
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
