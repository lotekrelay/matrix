package screen

import (
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Fewest cells that it takes for a sequence to be shorter than printing them.
const (
	minErasedTail  = 4
	minErasedCells = 12 // With the move to the cell after them.
)

// maxBridge is the most cells to print again in place of a move across them.
const maxBridge = 3

// row is a row that is being drawn.
type row struct {
	y     int
	back  []graphics.Cell // What it is to show.
	front []graphics.Cell // What it shows.
	tail  int             // First of the blanks at its end that have one background.
}

func (w *Writer) rowAt(y int) row {
	from, to := y*w.front.W, (y+1)*w.front.W
	return row{y: y, back: w.back.Cells[from:to:to], front: w.front.Cells[from:to:to], tail: -1}
}

// findDirty finds the rows in which back differs from front.
func (w *Writer) findDirty() {
	w.dirty = slices.Grow(w.dirty[:0], w.front.H)[:w.front.H]
	for y := range w.dirty {
		r := w.rowAt(y)
		w.dirty[y] = false
		for x := range r.back {
			if r.back[x] != r.front[x] {
				w.dirty[y] = true
				break
			}
		}
	}
}

// drawRow sends the cells of row y that differ from what the terminal shows. It reports whether it has held some back.
func (w *Writer) drawRow(y int) (held bool) {
	r := w.rowAt(y)
	var n int // Cells that have been dealt with.
	for x := 0; x < len(r.back); x += n {
		c := &r.back[x]
		n = 1
		if isWide(c) && x+1 < len(r.back) {
			n = 2
		}
		if *c == r.front[x] {
			copy(r.front[x+1:x+n], r.back[x+1:])
			continue
		}
		want := w.look(r.back, x)
		if r.front[x] != unknown && want == w.look(r.front, x) {
			copy(r.front[x:x+n], r.back[x:])
			continue
		}
		if isBlank(&want) {
			if run := w.eraseBlanks(&r, x, want.BG); run > 0 {
				n = run
				continue
			}
		}
		if w.keyed() && w.term.Profile == ProfileTrueColor {
			if key, ok := pictureKey(&want); ok && !w.glyphs.known(key) {
				if other, exact := w.glyphs.place(&want, key, style.Point{X: x, Y: y}); !exact {
					w.putOther(&r, x, other)
					held = true
					continue
				}
			}
		}
		w.put(&r, x, n, &want)
		if w.term.Repeat && n == 1 && w.at.X == x+1 {
			n += w.repeat(&r, x)
		}
	}
	return held
}

// keyed reports whether blanks are erased and new glyphs are rationed, for a terminal that draws a glyph anew for every
// pair of colors. A printed blank would be one, in its background and whichever foreground there was, but an erased one
// is no glyph at all.
func (w *Writer) keyed() bool {
	return w.term.KeyedGlyphs && !w.term.Screen
}

// put draws the n cells of r from x on, which look like want.
func (w *Writer) put(r *row, x, n int, want *graphics.Cell) {
	g := w.glyphOf(want.Text, n)
	w.goTo(r, x, g.binds)
	ink := w.inkFor(want)
	if other, ok := w.swapHalves(want, &ink); ok {
		g.text = other
	}
	w.setInk(ink)

	// Where the terminal takes fewer cells for the text than it should have, nothing old may show beside it. Where it
	// takes more, they are drawn again afterwards, and there must be no new line at the end of the row.
	if g.drawn < n {
		w.out = appendCSI(w.out, n, 'X')
	}
	if wraps := x+g.drawn > len(r.back); wraps {
		w.out = append(w.out, wrapOff...)
		w.out = append(w.out, g.text...)
		w.out = append(w.out, wrapOn...)
	} else {
		w.out = append(w.out, g.text...)
	}
	r.overwrite(x, max(n, g.drawn))
	copy(r.front[x:x+n], r.back[x:])
	for i := x + n; i < min(x+g.drawn, len(r.front)); i++ {
		r.front[i] = unknown
	}
	w.touch(r.y, x, x+max(n, g.drawn))

	w.at.X = x + n
	if !g.sure {
		const widest = 8 // More cells than any terminal takes for one cluster of a few characters.
		if w.at.X = -1; !w.inline && x+max(g.drawn, widest) > len(r.back) {
			w.at.Y = -1 // It may be in the next row.
		}
	}
}

// putOther draws other in place of the cell at x, if it is not there already.
func (w *Writer) putOther(r *row, x int, other graphics.Cell) {
	if r.front[x] != unknown && w.look(r.front, x) == other {
		return
	}
	if other.Text == "" {
		w.erase(r, x, 1, other.BG)
	} else {
		w.put(r, x, 1, &other)
	}
	r.front[x] = other
}

// overwrite notes that n cells from x on are drawn anew. A terminal blanks the second half of a wide character with
// the first.
func (r *row) overwrite(x, n int) {
	if end := x + n; end < len(r.front) && isWide(&r.front[end-1]) {
		r.front[end] = unknown
	}
}

// goTo moves the cursor to column x of r. It prints the cells before x again if that is shorter.
func (w *Writer) goTo(r *row, x int, settle bool) {
	from := w.at.X
	if !settle && w.at.Y == r.y && from >= 0 && from < x && x-from <= maxBridge && w.bridges(r, from, x) {
		for i := from; i < x; i++ {
			if text := r.back[i].Text; text != "" {
				w.out = append(w.out, text...)
			} else {
				w.out = append(w.out, ' ')
			}
		}
		w.at.X = x
		return
	}
	w.moveTo(x, r.y, settle)
}

// bridges reports whether printing the cells of r between two columns in the ink of the pen leaves them as they are.
func (w *Writer) bridges(r *row, from, to int) bool {
	if !w.penKnown || w.hasImage(r.y, from, to) {
		return false
	}
	for x := from; x < to; x++ {
		c := &r.back[x]
		if c.Width > 1 || len(c.Text) > 1 || c.Text != "" && (c.Text[0] < ' ' || c.Text[0] >= 0x7f) {
			return false
		}
		want := w.look(r.back, x)
		if want.Text == "" && w.keyed() || w.inkFor(&want) != w.pen {
			return false
		}
	}
	return true
}

// swapHalves returns the other half block for want if the pen has its colors the other way around, with ink changed to
// match.
func (w *Writer) swapHalves(want *graphics.Cell, ink *style.Ink) (text string, ok bool) {
	switch want.Text {
	case "▀":
		text = "▄"
	case "▄":
		text = "▀"
	default:
		return "", false
	}
	pen := &w.pen
	if w.keyed() || !w.penKnown || ink.Attrs|pen.Attrs != 0 || ink.Underline|pen.Underline != 0 ||
		ink.FG == style.NoColor || ink.BG == style.NoColor || ink.FG == pen.FG || ink.BG == pen.BG ||
		ink.FG != pen.BG && ink.BG != pen.FG {
		return "", false
	}
	ink.FG, ink.BG = ink.BG, ink.FG
	return text, true
}

// eraseBlanks erases the blanks of r from x on, if that is shorter than printing them, and returns how many. All of
// them have the background bg.
func (w *Writer) eraseBlanks(r *row, x int, bg style.Color) int {
	if w.term.Screen && bg != style.NoColor {
		return 0
	}
	if r.tail < 0 {
		r.tail = w.tailOf(r.back)
	}
	if x >= r.tail && !w.hasImage(r.y, x, len(r.back)) && r.differing(x, len(r.back), minErasedTail) {
		w.goTo(r, x, false)
		w.setInk(w.inkFor(&graphics.Cell{Ink: style.Ink{BG: bg}}))
		w.out = append(w.out, eraseLine...)
		copy(r.front[x:], r.back[x:])
		return len(r.back) - x
	}

	end, last := x, x
	for ; end < len(r.back) && w.blankAt(r.back, end) && r.back[end].BG == r.back[x].BG; end++ {
		if r.back[end] != r.front[end] {
			last = end
		} else if w.keyed() {
			break
		}
	}
	n := last - x + 1
	if !w.keyed() && (n < minErasedCells || w.term.Repeat || !r.differing(x, last+1, minErasedCells)) {
		return 0
	}
	w.erase(r, x, n, bg)
	return n
}

// erase makes n cells of r blank from x on. The cursor stays at the first.
func (w *Writer) erase(r *row, x, n int, bg style.Color) {
	w.goTo(r, x, false)
	w.setInk(w.inkFor(&graphics.Cell{Ink: style.Ink{BG: bg}}))
	w.out = appendCSI(w.out, n, 'X')
	r.overwrite(x, n)
	copy(r.front[x:x+n], r.back[x:])
	w.touch(r.y, x, x+n)
}

// tailOf returns the first of the blanks at the end of cells that all have the same background.
func (w *Writer) tailOf(cells []graphics.Cell) int {
	tail := len(cells)
	for tail > 0 && w.blankAt(cells, tail-1) && cells[tail-1].BG == cells[len(cells)-1].BG {
		tail--
	}
	return tail
}

// differing reports whether at least n cells between two columns are not what the terminal shows.
func (r *row) differing(from, to, n int) bool {
	for x := from; x < to && n > 0; x++ {
		if r.back[x] != r.front[x] {
			n--
		}
	}
	return n <= 0
}

// repeat has the terminal repeat the character it has just printed at x of r for the cells after it that are the same,
// if that is shorter, and returns for how many.
func (w *Writer) repeat(r *row, x int) int {
	const most = 5 // Bytes of the sequence, for less than 100 cells.
	end, last := x+1, x
	for ; end < len(r.back) && r.back[end] == r.back[x]; end++ {
		if r.back[end] != r.front[end] {
			last = end
		}
	}
	n := last - x
	if n == 0 || n*max(len(r.back[x].Text), 1) <= most {
		return 0
	}
	w.out = appendCSI(w.out, n, 'b')
	r.overwrite(x+1, n)
	copy(r.front[x+1:x+1+n], r.back[x+1:])
	w.touch(r.y, x+1, x+1+n)
	w.at.X += n
	return n
}
