package edit

import (
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
)

// cell is a character and the cells that show it.
type cell struct {
	start, end int    // Its bytes in the value.
	text       string // What shows it.
	x, width   int    // Its cells in the row.
	rtl        bool   // It runs right to left.
}

// edge returns the column of the side where the character starts, or of the one where it ends.
func (g *cell) edge(end bool) int {
	if end != g.rtl {
		return g.x + g.width
	}
	return g.x
}

// reader finds the cells of rows. It remembers the direction of the text in the line that it has read last, as that
// takes reading all of the line.
type reader struct {
	content
	mask     rune
	from, to int     // The line that it has read.
	levels   []uint8 // The level of each byte of it, if it is bidirectional.
	ready    bool    // It has read one.
}

func (r *reader) readLine(at int) {
	if r.mask != 0 || r.ready && at >= r.from && at <= r.to {
		return
	}
	r.from, r.to, r.levels, r.ready = r.lineStart(at), r.lineEnd(at), nil, true
	if line := r.value[r.from:r.to]; uni.HasRTL(line) {
		r.levels = uni.Levels(line, uni.LevelLTR)
	}
}

// cells yields the characters of a row from left to right. It may leave out ones of the first skip bytes that take up a
// cell each.
func (r *reader) cells(in row, skip int) iter.Seq[cell] {
	return func(yield func(cell) bool) {
		r.readLine(in.start)
		if r.levels == nil {
			if r.mask != 0 {
				skip = 0
			}
			r.written(in, skip)(yield)
			return
		}
		var cells []cell
		for g := range r.written(in, 0) {
			g.rtl = r.levels[g.start-r.from]&1 != 0
			cells = append(cells, g)
		}
		order := uni.VisualOrder(len(cells), uni.LevelLTR, func(i int) (rune, uint8) {
			first, _ := utf8.DecodeRuneInString(r.value[cells[i].start:])
			return first, r.levels[cells[i].start-r.from]
		})
		x := 0
		for _, i := range order {
			g := cells[i]
			g.x = x
			if g.rtl {
				g.text = uni.Mirror(g.text)
			}
			if !yield(g) {
				return
			}
			x += g.width
		}
	}
}

// written yields the characters of a row in the order that they are written in, as if all of them ran left to right.
func (r *reader) written(in row, skip int) iter.Seq[cell] {
	return func(yield func(cell) bool) {
		rest := r.value[in.start:in.end]
		skip = plainPrefix(rest, skip)
		at, x := in.start+skip, skip
		rest = rest[skip:]
		for state := -1; rest != ""; {
			var cluster string
			var w int
			cluster, rest, w, state = uni.NextCluster(rest, state)
			w = cellWidth(cluster, w, x, r.mask)
			if !yield(cell{start: at, end: at + len(cluster), text: shown(cluster, w, r.mask), x: x, width: w}) {
				return
			}
			at += len(cluster)
			x += w
		}
	}
}

// width returns the cells that a row takes up.
func (r *reader) width(in row) int {
	width := 0
	for g := range r.cells(in, in.end-in.start) {
		width = g.x + g.width
	}
	return width
}

// column returns the column of a caret at a place in a row: where the character after it starts, or where the last one
// ends.
func (r *reader) column(in row, at int) int {
	x := 0
	for g := range r.cells(in, at-in.start) {
		if g.start == at {
			return g.edge(false)
		}
		if g.end == at {
			x = g.edge(true)
		}
	}
	return x
}

// place returns the place of a caret at the left edge of the character in column x of a row, or at the end of the row
// that x is beyond.
func (r *reader) place(in row, x int) int {
	at := in.start
	for g := range r.cells(in, max(0, x)) {
		left, right := g.start, g.end
		if g.rtl {
			left, right = right, left
			// Where the direction changes, the place after the character is shown elsewhere.
			if left < in.end && r.levels[left-r.from]&1 == 0 {
				left = right
			}
		}
		at = left
		if x < g.x+g.width {
			break
		}
		at = right
	}
	if !in.last && at >= in.end {
		return r.prev(in.end) // The end of the row is the start of the next one.
	}
	return at
}

// plainPrefix returns how many of the first n bytes of s can be skipped, as each of them takes up one cell. The last
// character is never one of them.
func plainPrefix(s string, n int) int {
	n = min(n, len(s)-1)
	i := 0
	for i < n && plain(s[i]) && plain(s[i+1]) {
		i++
	}
	return i
}

func plain(c byte) bool { return c >= 0x20 && c < 0x7f }

// cellWidth returns the cells that shown takes up for a cluster of the given width in column x of its row.
func cellWidth(cluster string, width, x int, mask rune) int {
	switch first, size := utf8.DecodeRuneInString(cluster); {
	case mask < 0:
		return 0
	case mask > 0:
		return uni.Width(string(mask))
	case first == '\t':
		return uni.TabStop(x, uni.TabWidth)
	case unicode.IsControl(first), first == utf8.RuneError && size == 1:
		return 1
	}
	return width
}

// shown returns what shows a cluster in width cells: the mask if there is one, blanks for white space, and a stand-in
// for other control characters and for bytes that are not text.
func shown(cluster string, width int, mask rune) string {
	switch first, size := utf8.DecodeRuneInString(cluster); {
	case mask < 0:
		return ""
	case mask > 0:
		return string(mask)
	case first == '\t', first == '\r', first == '\n':
		return strings.Repeat(" ", width)
	case unicode.IsControl(first), first == utf8.RuneError && size == 1:
		return string(utf8.RuneError)
	}
	return cluster
}

func startsWithSpace(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsSpace(r)
}

func endsInSpace(s string) bool {
	r, _ := utf8.DecodeLastRuneInString(s)
	return unicode.IsSpace(r)
}
