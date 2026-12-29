package vt

import (
	"fmt"
	"strings"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// maxDiffCells caps the number of per-cell differences included in a diff report.
const maxDiffCells = 20

// diffReport formats cell-level differences between two buffers.
type diffReport struct {
	sb    strings.Builder
	cells int
}

func (r *diffReport) line(format string, args ...any) {
	fmt.Fprintf(&r.sb, format+"\n", args...)
}

// cell records a cell difference, omitting details beyond maxDiffCells.
func (r *diffReport) cell(difference string) {
	if r.cells++; r.cells <= maxDiffCells {
		r.line("%s", difference)
	}
}

// String returns the formatted report, appending a summary line if differences were truncated.
func (r *diffReport) String() string {
	if more := r.cells - maxDiffCells; more > 0 {
		r.line("and %d more cells", more)
	}
	return strings.TrimSuffix(r.sb.String(), "\n")
}

// DiffBuffers compares got and want cell-by-cell, returning a human-readable diff or "" if equal.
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

// Diff compares v's screen starting at row top against want, returning a human-readable diff or "" if they match visually.
// Invisible differences, such as the foreground color of a blank cell, are ignored.
func (v *Machine) Diff(want *graphics.Buffer, top int) string {
	got := v.Buffer
	var r diffReport
	if want.W > got.W {
		r.line("the screen is %d columns wide, want %d", got.W, want.W)
	}
	r.rows(got, want, top, asShown, looksLike)
	return r.String()
}

// rows compares want against got starting at row top, normalizing cells with normal and checking equality with same.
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
				x++ // Skip the continuation cell of the wide character.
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

// difference formats the differing fields between got and want.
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

// asShown canonicalizes c and strips attributes that have no visible effect.
func asShown(c graphics.Cell) graphics.Cell {
	c.FG, c.BG = shownColor(c.FG), shownColor(c.BG)
	c.Attrs &^= style.Regular
	switch {
	case c.Underline == style.UnderlineAuto || c.Underline == style.UnderlineNone:
		c.Underline, c.UnderlineColor = style.UnderlineAuto, style.NoColor
	case shownColor(c.UnderlineColor) == style.NoColor:
		c.UnderlineColor = opaque(c.FG)
	default:
		// SGR 58 has no short palette form, so normalize underline colors to RGB channels.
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

// shownColor normalizes c to a terminal color: an ANSI palette index, opaque sRGB, or [style.NoColor] for default.
func shownColor(c style.Color) style.Color {
	switch pack.KindOf(uint64(c)) {
	case pack.ColorDefault, pack.ColorTransparent:
		return style.NoColor
	case pack.ColorANSI:
		return style.ANSI(pack.ANSIOf(uint64(c)))
	}
	return opaque(c)
}

// opaque converts c to an opaque sRGB color, preserving [style.NoColor].
func opaque(c style.Color) style.Color {
	if c == style.NoColor {
		return c
	}
	rgb := c.NRGBA()
	return style.RGB(rgb.R, rgb.G, rgb.B)
}

// looksLike reports whether two [asShown]-normalized cells are visually identical.
// It treats equivalent half-block encodings (blank, ▀, ▄, █) with the same top and bottom colors as equal.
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

// half describes the rendered appearance of the upper or lower half of a half-block cell.
type half struct {
	color style.Color
	fg    bool // True when color is the terminal's default foreground rather than default background.
	attrs style.Attr
}

// halves decomposes a solid or half-block cell into its upper and lower halves.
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
