// Package cells operates on row-major terminal cell grids stored in flat slices.
// A slice shorter than size.W*size.H has implicit trailing blanks and is grown
// automatically before writes.
//
// Blank cells and continuation cells (the second column of a 2-cell wide
// grapheme) are both stored with empty Text and zero Width. A cell is a
// continuation cell if the preceding cell has non-empty Text and Width == 2.
package cells

import (
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Cell is the underlying struct layout required for generic cell slices.
type Cell = struct {
	Text  string
	Width int
	style.Ink
}

// New allocates a blank grid slice for size, clamping negative dimensions to 0.
func New[C ~Cell](size style.Size) (style.Size, []C) {
	size.W, size.H = max(size.W, 0), max(size.H, 0)
	return size, make([]C, size.W*size.H)
}

// At returns the cell at p, or a zero cell if p is outside the grid.
func At[C ~Cell](size style.Size, cells []C, p style.Point) (c C) {
	if i := p.Y*size.W + p.X; contains(size, p) && i < len(cells) {
		return cells[i]
	}
	return c
}

// Set writes c at p, clearing the other half of any wide grapheme it partially
// overwrites. A wide cell written at the last column becomes blank.
func Set[C ~Cell](size style.Size, cells *[]C, p style.Point, c C) {
	if !contains(size, p) {
		return
	}
	cell := tidy(Cell(c))
	row := rowAt(size, cells, p.Y)
	end := min(p.X+max(cell.Width, 1), len(row))
	split(row, p.X)
	split(row, end)
	repeat(row[p.X:end], cell)
}

// Fill tiles c across r within the grid bounds. Wide cells tile across even
// offsets and leave a trailing blank if the width is odd.
func Fill[C ~Cell](size style.Size, cells *[]C, r style.Rect, c C) {
	r = r.Intersect(style.Rect{Size: size})
	if r.Empty() {
		return
	}
	cell := tidy(Cell(c))
	var first []C
	for y := r.Y; y < r.Bottom(); y++ {
		row := rowAt(size, cells, y)
		split(row, r.X)
		split(row, r.Right())
		row = row[r.X:r.Right()]
		if first == nil {
			first = row
			repeat(first, cell)
			continue
		}
		copy(row, first)
	}
}

// Write draws spans starting at p along row p.Y and returns the position after
// the last written grapheme (even if past the right edge). Spans without a
// background color preserve each cell's existing background.
func Write[C ~Cell](size style.Size, cells *[]C, p style.Point, spans []text.Span) style.Point {
	var row []C
	if p.Y >= 0 && p.Y < size.H && size.W > 0 {
		row = rowAt(size, cells, p.Y)
	}
	for i := range spans {
		p.X = writeText(row, p.X, printable(spans[i].Text), &spans[i].Ink)
	}
	return p
}

// Row returns the text of row y with trailing blanks trimmed.
func Row[C ~Cell](size style.Size, cells []C, y int) string {
	var sb strings.Builder
	appendRow(&sb, size, cells, y)
	return sb.String()
}

// String returns all rows joined by '\n', trimming trailing blanks on each row.
func String[C ~Cell](size style.Size, cells []C) string {
	var sb strings.Builder
	for y := range size.H {
		if y > 0 {
			sb.WriteByte('\n')
		}
		appendRow(&sb, size, cells, y)
	}
	return sb.String()
}

func appendRow[C ~Cell](sb *strings.Builder, size style.Size, cells []C, y int) {
	if y < 0 || y >= size.H || size.W <= 0 || y*size.W >= len(cells) {
		return
	}
	blanks, second := 0, false // Defer emitting spaces until a non-blank cell follows.
	for _, c := range cells[y*size.W : min((y+1)*size.W, len(cells))] {
		cell := Cell(c)
		switch {
		case second:
		case cell.Text == "" || cell.Text == " ":
			blanks++
		default:
			for ; blanks > 0; blanks-- {
				sb.WriteByte(' ')
			}
			sb.WriteString(cell.Text)
		}
		second = isWide(cell)
	}
}

func contains(size style.Size, p style.Point) bool {
	return p.X >= 0 && p.X < size.W && p.Y >= 0 && p.Y < size.H
}

// rowAt returns the slice for row y (which must be in bounds), growing *cells
// if needed.
func rowAt[C ~Cell](size style.Size, cells *[]C, y int) []C {
	if missing := size.W*size.H - len(*cells); missing > 0 {
		*cells = append(*cells, make([]C, missing)...)
	}
	return (*cells)[y*size.W : (y+1)*size.W]
}

// isWide reports whether c occupies two columns and is followed by a continuation cell.
func isWide(c Cell) bool {
	return c.Width == 2 && c.Text != ""
}

// split clears both halves of any wide grapheme straddling column x so writes
// on either side do not leave an orphaned half.
func split[C ~Cell](row []C, x int) {
	if x <= 0 || x >= len(row) || !isWide(Cell(row[x-1])) {
		return
	}
	row[x-1] = C(Cell{Ink: style.Ink{BG: Cell(row[x-1]).BG}})
	row[x] = C(Cell{Ink: style.Ink{BG: Cell(row[x]).BG}})
}

// tidy normalizes c for grid storage: blanks have empty Text and zero Width for
// equality checks, and non-blanks have a single grapheme cluster and explicit Width.
func tidy(c Cell) Cell {
	if c.Text == "" || c.Text == " " || c.Text[0] < ' ' || c.Text[0] == 0x7f {
		return Cell{Ink: c.Ink}
	}
	if c.Width == 1 || c.Width == 2 {
		return c
	}
	cluster, _, width, _ := uni.NextCluster(c.Text, -1)
	if width <= 0 {
		return Cell{Ink: c.Ink}
	}
	return Cell{Text: cluster, Width: min(width, 2), Ink: c.Ink}
}

// repeat fills cells with a normalized cell, leaving a blank if a wide cell
// does not fit in the final column.
func repeat[C ~Cell](cells []C, cell Cell) {
	first, second := C(cell), C(Cell{Ink: cell.Ink})
	if !isWide(cell) {
		second = first
	}
	for i := range cells {
		if i%2 == 0 && (i+1 < len(cells) || !isWide(cell)) {
			cells[i] = first
		} else {
			cells[i] = second
		}
	}
}

// printable strips escape sequences and control characters from s, replacing
// tabs with single spaces.
func printable(s string) string {
	for i := range len(s) {
		c := s[i]
		if c < ' ' || c == 0x7f || c == 0xc2 && i+1 < len(s) && s[i+1] < 0xa0 { // 0xC2 0x80..0x9F is U+0080..U+009F (C1).
			return text.Strip(strings.ReplaceAll(s, "\t", " "))
		}
	}
	return s
}

// writeText writes s into row starting at column x and returns the column
// immediately after the written text, even past len(row).
func writeText[C ~Cell](row []C, x int, s string, ink *style.Ink) int {
	for state := -1; s != ""; {
		if s[0] >= ' ' && s[0] < 0x7f && (len(s) == 1 || s[1] < utf8.RuneSelf) {
			put(row, x, s[:1], 1, ink)
			s, state = s[1:], -1
			x++
			continue
		}
		var cluster string
		var width int
		cluster, s, width, state = uni.NextCluster(s, state)
		if width <= 0 {
			continue
		}
		if !utf8.ValidString(cluster) {
			cluster = string(utf8.RuneError)
		}
		put(row, x, cluster, width, ink)
		x += width
	}
	return x
}

// put writes a grapheme of width cells at column x in row. If the grapheme is
// clipped by row bounds, the visible portion is left blank. When ink.BG is
// [style.NoColor], the existing cell background is preserved.
func put[C ~Cell](row []C, x int, grapheme string, width int, ink *style.Ink) {
	from, to := max(x, 0), min(x+width, len(row))
	if from >= to {
		return
	}
	split(row, from)
	split(row, to)
	cell := Cell{Ink: *ink}
	if cell.BG == style.NoColor {
		cell.BG = Cell(row[from]).BG
	}
	for i := from + 1; i < to; i++ {
		row[i] = C(cell)
	}
	if to-from == width && grapheme != " " {
		cell.Text, cell.Width = grapheme, min(width, 2)
	}
	row[from] = C(cell)
}
