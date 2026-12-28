// Package cells works on a grid of terminal cells: the rows of a size, one after the other in a slice. A slice that is
// too short for its size stands for blanks at the end, and is made longer before anything is written.
//
// A blank is stored without text and width, and so is the second cell of a wide grapheme. A cell is the latter if the
// one before it has text and a width of 2.
package cells

import (
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Cell is what the type of a cell has to be made of.
type Cell = struct {
	Text  string
	Width int
	style.Ink
}

// New returns the cells of a blank grid, and size without what is negative in it.
func New[C ~Cell](size style.Size) (style.Size, []C) {
	size.W, size.H = max(size.W, 0), max(size.H, 0)
	return size, make([]C, size.W*size.H)
}

// At returns the cell at p, or a blank one outside of the grid.
func At[C ~Cell](size style.Size, cells []C, p style.Point) (c C) {
	if i := p.Y*size.W + p.X; contains(size, p) && i < len(cells) {
		return cells[i]
	}
	return c
}

// Set puts c at p, and blanks what is left of a wide grapheme that it covers half of. A wide c in the last column
// becomes a blank.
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

// Fill puts c everywhere in r, a wide one side by side with itself.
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

// Write puts spans into the row of p, from p on, and returns the point after them, also where that is outside of the
// grid. Where they have no BG, that of the cell stays.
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

// Row returns the text of row y without the blanks at its end.
func Row[C ~Cell](size style.Size, cells []C, y int) string {
	var sb strings.Builder
	appendRow(&sb, size, cells, y)
	return sb.String()
}

// String returns the text of all rows, as [Row] does for one.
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
	blanks, second := 0, false // Blanks are held back until a character follows them.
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

// rowAt returns the cells of row y, which has to be inside of the grid.
func rowAt[C ~Cell](size style.Size, cells *[]C, y int) []C {
	if missing := size.W*size.H - len(*cells); missing > 0 {
		*cells = append(*cells, make([]C, missing)...)
	}
	return (*cells)[y*size.W : (y+1)*size.W]
}

// isWide reports whether the cell after c belongs to its grapheme.
func isWide(c Cell) bool {
	return c.Width == 2 && c.Text != ""
}

// split blanks both halves of a grapheme that reaches across the left side of column x, so that the cells on either
// side can be written on their own.
func split[C ~Cell](row []C, x int) {
	if x <= 0 || x >= len(row) || !isWide(Cell(row[x-1])) {
		return
	}
	row[x-1] = C(Cell{Ink: style.Ink{BG: Cell(row[x-1]).BG}})
	row[x] = C(Cell{Ink: style.Ink{BG: Cell(row[x]).BG}})
}

// tidy returns c as a grid stores it: every blank without text and width, so that equal looks compare equal, and
// everything else with its width.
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

// repeat puts a tidy cell everywhere in cells. Where a wide one no longer fits, it leaves a blank.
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

// printable returns s without escape sequences and control characters, and with a space for each tab.
func printable(s string) string {
	for i := range len(s) {
		c := s[i]
		if c < ' ' || c == 0x7f || c == 0xc2 && i+1 < len(s) && s[i+1] < 0xa0 { // 0xC2 begins U+0080 to U+009F.
			return text.Strip(strings.ReplaceAll(s, "\t", " "))
		}
	}
	return s
}

// writeText writes s from column x of row on and returns the column after it, also past the end of row.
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

// put writes a grapheme of width cells at column x of row. Where only a part of it is inside of row, that part is
// blank. Without a BG in ink, that of the cell stays.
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
