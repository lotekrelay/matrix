package paint

import (
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// tones resolves style colors into scheme-independent cell colors and caches
// flattening and alpha-blending results. A resolved color is [style.NoColor],
// sRGB, ANSI palette, or [style.DefaultColor]; only sRGB colors carry alpha.
type tones struct {
	fg, bg style.Color // Assumed RGB values for terminal default colors during alpha blending.

	flat [256]struct{ from, to style.Color }
	laid [256]struct{ over, under, result style.Color }
}

// slot hashes v to a 256-entry direct-mapped cache index.
func slot(v uint64) uint8 {
	const spread = 0x9E3779B97F4A7C15
	return uint8(v * spread >> 56)
}

// opacity returns c's alpha channel in [0, 255].
func opacity(c style.Color) uint8 { return pack.Opacity(uint64(c)) }

// isOpaque reports whether c is set and has full opacity.
func isOpaque(c style.Color) bool { return c != style.NoColor && opacity(c) == 255 }

// ready resolves c for the dark or light scheme, substituting own when a
// translucent [style.DefaultColor] needs an RGB value for blending.
func (t *tones) ready(c style.Color, dark bool, own style.Color) style.Color {
	c = style.Color(pack.ForScheme(uint64(c), dark))
	alpha := opacity(c)
	switch pack.KindOf(uint64(c)) {
	case pack.ColorPlain:
		return c
	case pack.ColorTransparent:
		return style.Transparent
	case pack.ColorDefault:
		if alpha == 255 {
			return style.DefaultColor
		}
		return style.Color(pack.WithOpacity(uint64(own), alpha))
	case pack.ColorANSI:
		if alpha == 255 {
			return c
		}
	}
	memo := &t.flat[slot(uint64(c))]
	if memo.from != c {
		memo.from, memo.to = c, style.Color(chroma.Flat(uint64(c)))
	}
	return memo.to
}

// ink and ground resolve foreground and background colors for the active scheme.
func (t *tones) ink(c style.Color, dark bool) style.Color    { return t.ready(c, dark, t.fg) }
func (t *tones) ground(c style.Color, dark bool) style.Color { return t.ready(c, dark, t.bg) }

// over alpha-composites resolved color c over under, using own when under is
// [style.NoColor] or [style.DefaultColor].
func (t *tones) over(c, under, own style.Color) style.Color {
	switch {
	case c == style.NoColor:
		return under
	case opacity(c) == 255:
		return c
	case opacity(c) == 0:
		return under
	}
	if under == style.NoColor || under == style.DefaultColor {
		under = own
	}
	memo := &t.laid[slot(uint64(c)^uint64(under)<<17^uint64(under)>>13)]
	if memo.over != c || memo.under != under {
		memo.over, memo.under, memo.result = c, under, style.Color(chroma.BlendOver(uint64(c), uint64(under)))
	}
	return memo.result
}

// faded scales c's opacity by share.
func faded(c style.Color, share float64) style.Color {
	if c == style.NoColor || share >= 1 {
		return c
	}
	return c.Alpha(float64(opacity(c)) / 255 * share)
}

// inCell normalizes an opaque color for cell storage, mapping [style.DefaultColor] to [style.NoColor].
func inCell(c style.Color) style.Color {
	if c == style.DefaultColor {
		return style.NoColor
	}
	return c
}
