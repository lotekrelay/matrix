package paint

import (
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// tones turns the colors of styles into those of cells. A color is ready if it does not depend on the scheme and takes
// no math to draw: it is none, sRGB, of the palette, or the terminal's own. Only an sRGB one lets anything through.
type tones struct {
	fg, bg style.Color // What the terminal's own colors count as where they are mixed with others.

	flat [256]struct{ from, to style.Color }
	laid [256]struct{ over, under, result style.Color }
}

// slot returns where a value is remembered.
func slot(v uint64) uint8 {
	const spread = 0x9E3779B97F4A7C15
	return uint8(v * spread >> 56)
}

// opacity returns the alpha of c from 0 to 255.
func opacity(c style.Color) uint8 { return pack.Opacity(uint64(c)) }

// isOpaque reports whether c is a color that hides what is behind it.
func isOpaque(c style.Color) bool { return c != style.NoColor && opacity(c) == 255 }

// ready returns c as it is in a scheme. The terminal's own color counts as own if it lets something through.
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

// ink returns a color of characters, and ground one of what is behind them, as they are in a scheme.
func (t *tones) ink(c style.Color, dark bool) style.Color    { return t.ready(c, dark, t.fg) }
func (t *tones) ground(c style.Color, dark bool) style.Color { return t.ready(c, dark, t.bg) }

// over returns the ready color c laid over another one. If the latter is the terminal's own, it counts as own.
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

// faded returns c with a share of its alpha.
func faded(c style.Color, share float64) style.Color {
	if c == style.NoColor || share >= 1 {
		return c
	}
	return c.Alpha(float64(opacity(c)) / 255 * share)
}

// inCell returns an opaque color as a cell has it, in which the terminal's own is none.
func inCell(c style.Color) style.Color {
	if c == style.DefaultColor {
		return style.NoColor
	}
	return c
}
