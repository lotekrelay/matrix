package screen

import (
	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// unknown stands in front for a cell of which nobody knows what the terminal shows.
var unknown = graphics.Cell{Width: -1}

// isWide reports whether the cell after c belongs to its grapheme.
func isWide(c *graphics.Cell) bool {
	return c.Width == 2 && c.Text != ""
}

// inkShows reports whether ink is visible on a blank, other than by its background.
func inkShows(ink *style.Ink) bool {
	return ink.Attrs&(style.Reverse|style.Strikethrough) != 0 || ink.Underline > style.UnderlineNone
}

// isBlank reports whether c, as [Writer.look] returns it, shows nothing but a background.
func isBlank(c *graphics.Cell) bool {
	return c.Text == "" && c.Link == "" && !inkShows(&c.Ink)
}

// blankAt reports whether the cell at x of row is a blank of its own without any ink but a background.
func (w *Writer) blankAt(row []graphics.Cell, x int) bool {
	c := &row[x]
	return (c.Text == "" || c.Text == " ") && (c.Link == "" || !w.term.Links) && !inkShows(&c.Ink) &&
		(x == 0 || !isWide(&row[x-1]))
}

// look returns the cell at x of row as the terminal shows it: in colors that it has, and with one value for everything
// that looks the same. A cell without text has the width 0. A wide grapheme without a second cell is a blank.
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

// inkFor returns the ink to draw want in. A blank that does not show it leaves the pen as it is, but for the
// background.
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

// colorMemo remembers what colors turn into.
type colorMemo [256]struct{ from, to style.Color }

// color returns c as the terminal gets it: as sRGB, as an index of its palette, or as [style.NoColor] for its own
// color.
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
