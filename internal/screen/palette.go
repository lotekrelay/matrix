package screen

import (
	"image/color"
	"math"
	"sync"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/chroma"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// distance returns how far apart two colors are, as the square of it.
func distance(a, b color.NRGBA) int {
	r, g, bl := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return r*r + g*g + bl*bl
}

// nearest256 returns the entry of the palette closest to c, from the color cube or the greys. The first 16 differ from
// terminal to terminal.
func nearest256(c color.NRGBA) uint8 {
	step := func(v uint8) uint8 { // The closest of 0, 95, 135, 175, 215 and 255.
		switch {
		case v < 48:
			return 0
		case v < 115:
			return 1
		}
		return (v - 35) / 40
	}
	cube := 16 + 36*step(c.R) + 6*step(c.G) + step(c.B)
	mean := (int(c.R) + int(c.G) + int(c.B)) / 3
	grey := 232 + uint8(min(max((mean-3)/10, 0), 23))
	if distance(c, style.ANSI(grey).NRGBA()) < distance(c, style.ANSI(cube).NRGBA()) {
		return grey
	}
	return cube
}

// systemPalettes are the palettes of 16 colors that most terminals ship: that of VGA and the old Windows console, that
// of xterm, and that of the Linux console. Contrast is judged on all of them, as what reads on these three reads on
// most terminals.
var systemPalettes = [...][16]uint32{
	{
		0x000000, 0x800000, 0x008000, 0x808000, 0x000080, 0x800080, 0x008080, 0xC0C0C0,
		0x808080, 0xFF0000, 0x00FF00, 0xFFFF00, 0x0000FF, 0xFF00FF, 0x00FFFF, 0xFFFFFF,
	},
	{
		0x000000, 0xCD0000, 0x00CD00, 0xCDCD00, 0x0000EE, 0xCD00CD, 0x00CDCD, 0xE5E5E5,
		0x7F7F7F, 0xFF0000, 0x00FF00, 0xFFFF00, 0x5C5CFF, 0xFF00FF, 0x00FFFF, 0xFFFFFF,
	},
	{
		0x000000, 0xAA0000, 0x00AA00, 0xAA5500, 0x0000AA, 0xAA00AA, 0x00AAAA, 0xAAAAAA,
		0x555555, 0xFF5555, 0x55FF55, 0xFFFF55, 0x5555FF, 0xFF55FF, 0x55FFFF, 0xFFFFFF,
	},
}

// lab is a color in the rectangular OKLab space.
type lab struct{ l, a, b float64 }

func labOf(c uint64) lab {
	l, ch, h, _ := chroma.ToOKLCH(c)
	sin, cos := math.Sincos(h * math.Pi / 180)
	return lab{l: l, a: ch * cos, b: ch * sin}
}

// systemColors is what is known about the 16 colors, whatever the palette.
type systemColors struct {
	labs     [16]lab         // Their averages.
	contrast [16][16]float64 // The lowest contrast of two of them.
}

var systemColorsOf = sync.OnceValue(func() *systemColors {
	s := new(systemColors)
	for i := range s.labs {
		for j := range s.labs {
			s.contrast[i][j] = math.Inf(1)
		}
		for p := range systemPalettes {
			palette := &systemPalettes[p]
			c := labOf(rgb24(palette[i]))
			s.labs[i].l += c.l / float64(len(systemPalettes))
			s.labs[i].a += c.a / float64(len(systemPalettes))
			s.labs[i].b += c.b / float64(len(systemPalettes))
			for j := range s.labs {
				s.contrast[i][j] = min(s.contrast[i][j], chroma.Contrast(rgb24(palette[i]), rgb24(palette[j])))
			}
		}
	}
	return s
})

func rgb24(c uint32) uint64 {
	return pack.RGB(uint8(c>>16), uint8(c>>8), uint8(c))
}

// systemGreys are the greys among the 16 colors, from the darkest on.
var systemGreys = [4]uint8{0, 8, 7, 15}

func isSystemGrey(i uint8) bool { return i == 0 || i == 7 || i == 8 || i == 15 }

// A color turns into one of the twelve that are not grey only if it clearly is one: with at least this much chroma, and
// lighter than this. Those twelve are saturated, so a tinted grey such as a navy page belongs with the greys, and so
// does what is close to black.
const (
	leastChroma    = 0.065
	leastLightness = 0.25
)

// nearest16 returns the one of the 16 colors that comes closest to c. A grey becomes the closest grey, and a color the
// one that looks the most like it, so that an accent stays the color it was.
func nearest16(c color.NRGBA) uint8 {
	s := systemColorsOf()
	best := uint8(0)
	if p := labOf(pack.RGB(c.R, c.G, c.B)); p.l >= leastLightness && math.Hypot(p.a, p.b) >= leastChroma {
		least := math.Inf(1)
		for i := range uint8(16) {
			q := &s.labs[i]
			l, a, b := p.l-q.l, p.a-q.a, p.b-q.b
			if d := l*l + a*a + b*b; d < least && !isSystemGrey(i) {
				best, least = i, d
			}
		}
		return best
	}
	least := math.MaxInt
	for _, i := range systemGreys {
		r, g, b := pack.RGBOf(uint64(systemPalettes[0][i]))
		if d := distance(c, color.NRGBA{R: r, G: g, B: b}); d < least {
			best, least = i, d
		}
	}
	return best
}

// pairKey is a foreground on a background.
type pairKey struct {
	fg, bg     style.Color
	text, bold bool
}

// pairColors is what a pairKey turns into. With thin, bold has to be left out.
type pairColors struct {
	fg, bg style.Color
	thin   bool
}

// maxPairs is how many pairs of colors to remember.
const maxPairs = 4096

// pair turns the colors of c into two of the 16. The background gets its nearest one. So does the foreground of a glyph
// that fills a part of its cell, or a surface would change shade where its edge meets its interior. That of text keeps
// some of the contrast that it had.
func (w *Writer) pair(c *graphics.Cell) {
	key := pairKey{fg: c.FG, bg: c.BG, text: c.Text != "" && !fillsArea(c.Text)}
	key.bold = key.text && c.Attrs.Has(style.Bold)
	hit, ok := w.pairs[key]
	if !ok {
		hit = w.computePair(key)
		if w.pairs == nil {
			w.pairs = make(map[pairKey]pairColors)
		}
		if len(w.pairs) >= maxPairs {
			clear(w.pairs)
		}
		w.pairs[key] = hit
	}
	c.FG, c.BG = hit.fg, hit.bg
	if hit.thin {
		c.Attrs &^= style.Bold
	}
}

func (w *Writer) computePair(key pairKey) pairColors {
	pair := pairColors{fg: w.color(key.fg), bg: w.color(key.bg)}
	ground, entry := key.bg, pair.bg
	if entry == style.NoColor {
		ground, entry = w.term.BG, w.color(w.term.BG)
	}
	own := pack.KindOf(uint64(key.fg)) == pack.ColorANSI && pack.ANSIOf(uint64(key.fg)) < 16
	if key.text && !own && pair.fg != style.NoColor && entry != style.NoColor {
		var i uint8
		i, pair.thin = legible16(key.fg, ground, pack.ANSIOf(uint64(pair.fg)), pack.ANSIOf(uint64(entry)), key.bold)
		pair.fg = style.ANSI(i)
	}
	return pair
}

// fillsArea reports whether text is a glyph that fills a part of its cell as a background does: a block element, a
// sextant or another mosaic, or the round or slanted end of a bar.
func fillsArea(text string) bool {
	if text[0] < utf8.RuneSelf {
		return false
	}
	r, _ := utf8.DecodeRuneInString(text)
	return r >= 0x2580 && r <= 0x259F || r >= 0x1FB00 && r <= 0x1FBFF || r >= 0xE0B0 && r <= 0xE0BF
}

// contrast16 returns the contrast that text has to have in 16 colors, by what it had in all of them: body text stays
// clear, secondary text stays legible, and what was faint is left alone.
func contrast16(had float64) float64 {
	switch {
	case had >= 7:
		return 4.5
	case had >= 4.5:
		return 3
	case had >= 3:
		return 2
	}
	return 0
}

// legible16 returns the one of the 16 colors for text in fg over bg, which are closest to those at fi and bi. Many
// terminals print bold text in the bright variant of a color; thin reports whether it has to do without bold to stay
// legible there.
func legible16(fg, bg style.Color, fi, bi uint8, bold bool) (index uint8, thin bool) {
	want := contrast16(chroma.Contrast(uint64(fg), uint64(bg)))
	if want == 0 {
		return fi, false
	}
	index = readable16(fg, fi, bi, want)
	thin = bold && index < 8 && systemColorsOf().contrast[index|8][bi] < min(want, 3)
	return index, thin
}

// readable16 returns the color for text in fg that has the contrast want over the one at bi, if there is one.
func readable16(fg style.Color, fi, bi uint8, want float64) uint8 {
	s := systemColorsOf()
	contrast := func(i uint8) float64 { return s.contrast[i][bi] }
	if !isSystemGrey(fi) {
		// The dark and the bright variant are the same hue, so it takes the one that reads better, unless the closer one
		// is clear already. A hue has a meaning, so it stays as long as it can be made out at all.
		best := fi
		if other := fi ^ 8; contrast(fi) < 4.5 && contrast(other) > contrast(fi) {
			best = other
		}
		if contrast(best) >= 2 {
			return best
		}
	} else if contrast(fi) >= want {
		return fi
	}
	l := labOf(uint64(fg)).l
	best, least := fi, math.Inf(1)
	for _, i := range systemGreys {
		if d := math.Abs(l - s.labs[i].l); contrast(i) >= want && d < least {
			best, least = i, d
		}
	}
	if !math.IsInf(least, 1) {
		return best
	}
	for _, i := range systemGreys {
		if contrast(i) > contrast(best) {
			best = i
		}
	}
	return best
}
