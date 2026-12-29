package screen

import (
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// unknown marks a front-buffer cell whose terminal state is unknown.
var unknown = graphics.Cell{Width: -1}

// isWide reports whether c is the leading cell of a two-column grapheme.
func isWide(c *graphics.Cell) bool {
	return c.Width == 2 && c.Text != ""
}

// inkShows reports whether ink has visible attributes on a blank cell aside from its background color.
func inkShows(ink *style.Ink) bool {
	return ink.Attrs&(style.Reverse|style.Strikethrough) != 0 || ink.Underline > style.UnderlineNone
}

// isBlank reports whether a normalized cell from [Writer.look] displays only a background.
func isBlank(c *graphics.Cell) bool {
	return c.Text == "" && c.Link == "" && !inkShows(&c.Ink)
}

// blankAt reports whether row[x] is a standalone blank cell with no visible text, link, or attributes.
func (w *Writer) blankAt(row []graphics.Cell, x int) bool {
	c := &row[x]
	return (c.Text == "" || c.Text == " ") && (c.Link == "" || !w.term.Links) && !inkShows(&c.Ink) &&
		(x == 0 || !isWide(&row[x-1]))
}

// look returns row[x] normalized to its rendered form for the terminal's color profile
// and capabilities so visually identical cells compare equal. Blank cells and wide
// graphemes truncated at the row's right edge have empty Text and Width 0.
func (w *Writer) look(row []graphics.Cell, x int) graphics.Cell {
	c := row[x]
	switch {
	case c.Text == "" || c.Text == " " || c.Width == 2 && x+1 == len(row):
		c.Text, c.Width = "", 0
	case c.Width != 2:
		c.Width = 1
	}
	c.Attrs &^= style.Regular
	if c.Underline == style.UnderlineNone {
		c.Underline = style.UnderlineAuto
	}
	if !w.term.Links {
		c.Link = ""
	}
	if c.Text == "" && !inkShows(&c.Ink) {
		c.FG, c.Attrs = style.NoColor, 0
	}
	if c.Underline == style.UnderlineAuto || w.term.Profile != ProfileTrueColor {
		c.UnderlineColor = style.NoColor
	} else {
		c.UnderlineColor = w.color(c.UnderlineColor)
	}
	switch w.term.Profile {
	case ProfileTrueColor, ProfileANSI256:
		c.FG, c.BG = w.color(c.FG), w.color(c.BG)
	case ProfileANSI16:
		w.pair(&c)
	default:
		c.FG, c.BG = style.NoColor, style.NoColor
	}
	return c
}

// inkFor returns the ink to use when drawing want. For blank cells without visible
// attributes, it preserves the current pen's foreground and non-visible attributes
// to avoid unnecessary SGR sequences, updating only BG and Link.
func (w *Writer) inkFor(want *graphics.Cell) style.Ink {
	if want.Text != "" || inkShows(&want.Ink) {
		return want.Ink
	}
	ink := w.pen
	if !w.penKnown {
		ink = style.Ink{}
	}
	if inkShows(&ink) {
		ink.Attrs, ink.Underline, ink.UnderlineColor = 0, style.UnderlineAuto, style.NoColor
	}
	ink.BG, ink.Link = want.BG, want.Link
	return ink
}

// colorMemo is a direct-mapped cache for color profile conversion.
type colorMemo [256]struct{ from, to style.Color }

// color maps c to the terminal's color profile, returning sRGB, an ANSI palette index,
// or [style.NoColor] for the terminal's default color.
func (w *Writer) color(c style.Color) style.Color {
	switch pack.KindOf(uint64(c)) {
	case pack.ColorDefault, pack.ColorTransparent:
		return style.NoColor
	case pack.ColorANSI:
		if w.term.Profile != ProfileANSI16 || pack.ANSIOf(uint64(c)) < 16 {
			return style.ANSI(pack.ANSIOf(uint64(c)))
		}
	case pack.ColorPlain:
		if c == style.NoColor || w.term.Profile == ProfileTrueColor {
			return c
		}
	}
	const spread = 0x9E3779B97F4A7C15
	memo := &w.colors[uint64(c)*spread>>56]
	if memo.from == c {
		return memo.to
	}
	memo.from = c
	switch rgb := c.NRGBA(); w.term.Profile {
	case ProfileANSI256:
		memo.to = style.ANSI(nearest256(rgb))
	case ProfileANSI16:
		memo.to = style.ANSI(nearest16(rgb))
	default:
		memo.to = style.RGB(rgb.R, rgb.G, rgb.B)
	}
	return memo.to
}
