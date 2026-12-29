package screen

import (
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// Minimum blank run lengths where an erase sequence is shorter than printing spaces.
const (
	minErasedTail  = 4
	minErasedCells = 12 // Accounts for repositioning the cursor past the erased span.
)

// maxBridge is the maximum number of unchanged cells to re-emit instead of moving the cursor over them.
const maxBridge = 3

// row holds the working slices for a single row during diff emission.
type row struct {
	y     int
	back  []graphics.Cell // Target cells for this frame.
	front []graphics.Cell // Current terminal cells.
	tail  int             // Start column of trailing uniform-background blanks, or -1 if uncomputed.
}

func (w *Writer) rowAt(y int) row {
	from, to := y*w.front.W, (y+1)*w.front.W
	return row{y: y, back: w.back.Cells[from:to:to], front: w.front.Cells[from:to:to], tail: -1}
}

// findDirty marks each row where w.back differs from w.front.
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

// drawRow emits changes for row y and reports whether any cells were deferred by
// the glyph budget.
func (w *Writer) drawRow(y int) (held bool) {
	r := w.rowAt(y)
	var n int // Columns consumed in the current iteration.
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

// keyed reports whether the writer should erase blanks with ECH and rate-limit new
// glyphs. On KeyedGlyphs terminals, printing a space rasterizes a glyph for its
// (FG, BG) pair, whereas erasing fills the background without allocating a glyph.
func (w *Writer) keyed() bool {
	return w.term.KeyedGlyphs && !w.term.Screen
}

// put emits the n-column cell want at column x of r.
func (w *Writer) put(r *row, x, n int, want *graphics.Cell) {
	g := w.glyphOf(want.Text, n)
	w.goTo(r, x, g.binds)
	ink := w.inkFor(want)
	if other, ok := w.swapHalves(want, &ink); ok {
		g.text = other
	}
	w.setInk(ink)

	// If the terminal renders fewer columns than n, erase all n columns first so stale
	// cells cannot peek through. If it renders more and would cross the right margin,
	// disable auto-wrap to prevent scrolling onto the next row.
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
		const widest = 8 // Upper bound on columns any terminal advances for a single cluster.
		if w.at.X = -1; !w.inline && x+max(g.drawn, widest) > len(r.back) {
			w.at.Y = -1 // Uncertain cursor advance may have wrapped to the next row.
		}
	}
}

// putOther emits substitute cell other at column x of r unless front already shows it.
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

// overwrite invalidates the trailing cell of any wide character split at x+n.
// Overwriting the leading cell of a wide character causes the terminal to blank its second half.
func (r *row) overwrite(x, n int) {
	if end := x + n; end < len(r.front) && isWide(&r.front[end-1]) {
		r.front[end] = unknown
	}
}

// goTo positions the cursor at column x of r, re-emitting up to maxBridge
// unchanged cells when that is shorter than a cursor-move sequence.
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

// bridges reports whether cells in [from, to) can be re-emitted as plain ASCII
// using the current pen without altering screen content or touching images.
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

// swapHalves flips ▀ and ▄ and swaps ink.FG/ink.BG when the flipped colors match
// the current pen, avoiding an SGR color change.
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

// eraseBlanks emits EL or ECH for a run of uniform-background blanks starting at x
// when shorter than printing spaces, returning the number of cells erased.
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

// erase clears n cells starting at column x of r with background bg using ECH.
// The cursor remains at column x.
func (w *Writer) erase(r *row, x, n int, bg style.Color) {
	w.goTo(r, x, false)
	w.setInk(w.inkFor(&graphics.Cell{Ink: style.Ink{BG: bg}}))
	w.out = appendCSI(w.out, n, 'X')
	r.overwrite(x, n)
	copy(r.front[x:x+n], r.back[x:])
	w.touch(r.y, x, x+n)
}

// tailOf returns the start index of the trailing blank run sharing the last cell's background.
func (w *Writer) tailOf(cells []graphics.Cell) int {
	tail := len(cells)
	for tail > 0 && w.blankAt(cells, tail-1) && cells[tail-1].BG == cells[len(cells)-1].BG {
		tail--
	}
	return tail
}

// differing reports whether at least n cells in [from, to) differ between back and front.
func (r *row) differing(from, to, n int) bool {
	for x := from; x < to && n > 0; x++ {
		if r.back[x] != r.front[x] {
			n--
		}
	}
	return n <= 0
}

// repeat emits a CSI REP sequence for identical cells following column x when
// shorter than printing them again, returning the number of repeated cells.
func (w *Writer) repeat(r *row, x int) int {
	const most = 5 // Byte length of CSI <n> b for n < 100.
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
