package edit

import (
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
)

// cell represents one grapheme cluster and its visual span within a row.
type cell struct {
	start, end int    // Byte range [start, end) in content.value.
	text       string // Display string rendered for this cluster.
	x, width   int    // Visual start column and cell width within the row.
	rtl        bool   // Reports whether this cluster sits in a right-to-left bidi run.
}

// edge returns the visual column of g's logical leading edge (end == false) or trailing edge (end == true).
func (g *cell) edge(end bool) int {
	if end != g.rtl {
		return g.x + g.width
	}
	return g.x
}

// reader iterates visual cells within rows and caches bidi embedding levels
// for the most recently inspected logical line.
type reader struct {
	content
	mask     rune
	from, to int     // Byte bounds of the cached logical line.
	levels   []uint8 // Per-byte bidi embedding levels for [from, to), or nil if purely LTR.
	ready    bool    // Reports whether [from, to) has been analyzed.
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

// cells yields the clusters of row in visual left-to-right order.
// For purely LTR rows, it may fast-skip up to skip leading single-cell ASCII bytes.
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

// written yields the clusters of row in logical storage order, advancing x left to right.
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

// width returns the total display width of row in terminal cells.
func (r *reader) width(in row) int {
	width := 0
	for g := range r.cells(in, in.end-in.start) {
		width = g.x + g.width
	}
	return width
}

// column returns the visual column for a caret at byte offset at within row.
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

// place returns the byte offset corresponding to visual column x in row,
// clamping to the end of the row when x is past its width.
func (r *reader) place(in row, x int) int {
	at := in.start
	for g := range r.cells(in, max(0, x)) {
		left, right := g.start, g.end
		if g.rtl {
			left, right = right, left
			// At an RTL-to-LTR boundary, placing the caret at g.end would jump to the LTR run.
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
		return r.prev(in.end) // Keep the caret on this wrapped row rather than the start of the next.
	}
	return at
}

// plainPrefix returns the length of the leading printable-ASCII prefix (up to n bytes)
// where each byte occupies one cell and cannot combine with the following byte.
// It never consumes the final byte of s.
func plainPrefix(s string, n int) int {
	n = min(n, len(s)-1)
	i := 0
	for i < n && plain(s[i]) && plain(s[i+1]) {
		i++
	}
	return i
}

func plain(c byte) bool { return c >= 0x20 && c < 0x7f }

// cellWidth returns the rendered cell width of cluster at column x under mask.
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

// shown returns the display text for cluster occupying width cells: the mask rune if set,
// spaces for tabs and line breaks, or the Unicode replacement character for control characters
// and invalid UTF-8 bytes.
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
