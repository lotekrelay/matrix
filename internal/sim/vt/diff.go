package vt

import (
	"fmt"
	"strings"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// maxDiffCells is how many different cells a report lists.
const maxDiffCells = 20

// diffReport lists the cells that two screens differ in.
type diffReport struct {
	sb    strings.Builder
	cells int
}

func (r *diffReport) line(format string, args ...any) {
	fmt.Fprintf(&r.sb, format+"\n", args...)
}

// cell lists a cell, unless there are too many already.
func (r *diffReport) cell(difference string) {
	if r.cells++; r.cells <= maxDiffCells {
		r.line("%s", difference)
	}
}

// String ends the report and returns it.
func (r *diffReport) String() string {
	if more := r.cells - maxDiffCells; more > 0 {
		r.line("and %d more cells", more)
	}
	return strings.TrimSuffix(r.sb.String(), "\n")
}

// DiffBuffers returns how got differs from want, or "" if it does not.
func DiffBuffers(got, want *graphics.Buffer) string {
	if got.Size != want.Size {
		return fmt.Sprintf("the size is %dx%d, want %dx%d", got.W, got.H, want.W, want.H)
	}
	var r diffReport
	r.rows(got, want, 0, func(c graphics.Cell) graphics.Cell {
		if c.Text == "" || c.Text == " " {
			c.Text, c.Width = "", 0
		}
		return c
	}, func(got, want graphics.Cell) bool { return got == want })
	return r.String()
}

// Diff returns how v differs from a terminal that shows want from row top on, or "" if it does not. What nobody can see
// does not count, such as the foreground of a blank.
func (v *Machine) Diff(want *graphics.Buffer, top int) string {
	got := v.Buffer
	var r diffReport
	if want.W > got.W {
		r.line("the screen is %d columns wide, want %d", got.W, want.W)
	}
	r.rows(got, want, top, asShown, looksLike)
	return r.String()
}

// rows compares the cells of want with those of got from row top on, after both went through normal.
func (r *diffReport) rows(
	got, want *graphics.Buffer, top int, normal func(graphics.Cell) graphics.Cell, same func(got, want graphics.Cell) bool,
) {
	for y := range want.H {
		if top+y < 0 || top+y >= got.H {
			r.line("row %d is not on the screen, want %q", y, want.Row(y))
			continue
		}
		var cells []string
		sameText := true
		for x := 0; x < want.W; x++ {
			at := style.Point{X: x, Y: y}
			w, g := normal(want.At(at)), normal(got.At(at.Add(style.Point{Y: top})))
			if w.Width == 2 && (x+1 == want.W || want.At(style.Point{X: x + 1, Y: y}).Text != "") {
				r.line("cell (%d,%d) of what is wanted has %q without its right half", x, y, w.Text)
			}
			if !same(g, w) {
				sameText = sameText && g.Text == w.Text
				cells = append(cells, fmt.Sprintf("cell (%d,%d) %s", x, y, difference(g, w)))
			}
			if w.Width == 2 {
				x++ // The right half looks like the left one.
			}
		}
		if !sameText {
			r.line("row %d is %q, want %q", y, got.Row(top+y), want.Row(y))
		}
		for _, cell := range cells {
			r.cell(cell)
		}
	}
}

// difference returns what is different about two cells.
func difference(got, want graphics.Cell) string {
	var parts []string
	add := func(name, got, want string) {
		if got != want {
			parts = append(parts, fmt.Sprintf("%s %s, want %s", name, got, want))
		}
	}
	add("text", fmt.Sprintf("%q", got.Text), fmt.Sprintf("%q", want.Text))
	add("width", fmt.Sprint(got.Width), fmt.Sprint(want.Width))
	add("foreground", got.FG.String(), want.FG.String())
	add("background", got.BG.String(), want.BG.String())
	add("attributes", attrNames(got.Attrs), attrNames(want.Attrs))
	add("underline", underlineName(got.Underline), underlineName(want.Underline))
	add("underline color", got.UnderlineColor.String(), want.UnderlineColor.String())
	add("link", fmt.Sprintf("%q", got.Link), fmt.Sprintf("%q", want.Link))
	about := ""
	if got.Text == want.Text && got.Text != "" {
		about = fmt.Sprintf("%q: ", got.Text)
	}
	return about + strings.Join(parts, "; ")
}

func attrNames(attrs style.Attr) string {
	var names []string
	for i, name := range [...]string{"bold", "dim", "italic", "blink", "reverse", "strikethrough", "regular"} {
		if attrs&(1<<i) != 0 {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, "+")
}

func underlineName(u style.Underline) string {
	names := [...]string{"unset", "none", "single", "double", "curly", "dotted", "dashed"}
	if int(u) < len(names) {
		return names[u]
	}
	return fmt.Sprint(uint8(u))
}

// asShown returns c with one way to say each thing, and without what nobody can see.
func asShown(c graphics.Cell) graphics.Cell {
	c.FG, c.BG = shownColor(c.FG), shownColor(c.BG)
	c.Attrs &^= style.Regular
	switch {
	case c.Underline == style.UnderlineAuto || c.Underline == style.UnderlineNone:
		c.Underline, c.UnderlineColor = style.UnderlineAuto, style.NoColor
	case shownColor(c.UnderlineColor) == style.NoColor:
		c.UnderlineColor = opaque(c.FG)
	default:
		// SGR 58 has no short form for the palette, so a palette color may as well arrive as its channels.
		c.UnderlineColor = opaque(shownColor(c.UnderlineColor))
	}
	if c.Text == "" || c.Text == " " {
		c.Text, c.Width = "", 0
		if c.Attrs &= style.Reverse | style.Strikethrough; c.Attrs == 0 {
			c.FG = style.NoColor
		}
	}
	return c
}

// shownColor returns c as a terminal gets it: a color of its palette, sRGB channels, or [style.NoColor] for its own.
func shownColor(c style.Color) style.Color {
	switch pack.KindOf(uint64(c)) {
	case pack.ColorDefault, pack.ColorTransparent:
		return style.NoColor
	case pack.ColorANSI:
		return style.ANSI(pack.ANSIOf(uint64(c)))
	}
	return opaque(c)
}

// opaque returns c by its sRGB channels alone.
func opaque(c style.Color) style.Color {
	if c == style.NoColor {
		return c
	}
	rgb := c.NRGBA()
	return style.RGB(rgb.R, rgb.G, rgb.B)
}

// looksLike reports whether two cells that went through [asShown] look the same. Two pixels in one cell can be drawn
// with the upper or the lower half in the foreground, or with none if they have the same color.
func looksLike(got, want graphics.Cell) bool {
	if got == want {
		return true
	}
	gotTop, gotBottom, ok := halves(got)
	if !ok {
		return false
	}
	wantTop, wantBottom, ok := halves(want)
	return ok && gotTop == wantTop && gotBottom == wantBottom && got.Link == want.Link
}

// half is the look of the upper or the lower half of a cell.
type half struct {
	color style.Color
	fg    bool // Whether it is the terminal's own foreground, rather than its background.
	attrs style.Attr
}

// halves returns the look of both halves of c, if it shows nothing but them.
func halves(c graphics.Cell) (top, bottom half, ok bool) {
	if c.Underline != style.UnderlineAuto || c.Attrs&(style.Reverse|style.Strikethrough) != 0 {
		return half{}, half{}, false
	}
	fg := half{color: c.FG, fg: c.FG == style.NoColor, attrs: c.Attrs & (style.Dim | style.Blink)}
	bg := half{color: c.BG}
	switch c.Text {
	case "":
		return bg, bg, true
	case "▀":
		return fg, bg, true
	case "▄":
		return bg, fg, true
	case "█":
		return fg, fg, true
	}
	return half{}, half{}, false
}
