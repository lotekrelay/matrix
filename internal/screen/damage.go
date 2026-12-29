package screen

import (
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// span represents a half-open column range [from, to).
type span struct{ from, to int }

// findImages records per-row column spans covered by images in the current and previous frames.
func (w *Writer) findImages() {
	w.runs = w.runs[:0]
	if len(w.places) == 0 && len(w.stamps) == 0 && len(w.kitty.shown) == 0 {
		w.spans, w.runStart = w.spans[:0], w.runStart[:0]
		return
	}
	height := w.front.H
	w.runStart = slices.Grow(w.runStart[:0], height+1)[:height+1]
	clear(w.runStart)
	w.spans = slices.Grow(w.spans[:0], height)[:height]
	for y := range w.spans {
		w.spans[y] = w.spans[y][:0]
	}
	mark := func(r style.Rect) {
		for y := r.Y; y < min(r.Bottom(), height); y++ {
			w.spans[y] = append(w.spans[y], span{r.X, r.Right()})
		}
	}
	for i := range w.places {
		mark(w.places[i].Rect)
	}
	for s := range w.stamps {
		mark(s.rect)
	}
	for _, s := range w.kitty.shown {
		mark(s.rect)
	}
}

// hasImage reports whether row y overlaps any current or previous image in [from, to).
func (w *Writer) hasImage(y, from, to int) bool {
	if len(w.spans) == 0 {
		return false
	}
	for _, s := range w.spans[y] {
		if s.from < to && s.to > from {
			return true
		}
	}
	return false
}

// touch records that cells in [from, to) on row y were written, if that range overlaps an image.
// Callers must invoke touch in ascending row order.
func (w *Writer) touch(y, from, to int) {
	if !w.hasImage(y, from, to) {
		return
	}
	if last := len(w.runs) - 1; last >= w.runStart[y] && w.runs[last].to == from {
		w.runs[last].to = to
		return
	}
	w.runs = append(w.runs, span{from, to})
}

// touched reports whether any cell in r was written during the current frame.
func (w *Writer) touched(r style.Rect) bool {
	if len(w.runs) == 0 {
		return false
	}
	for y := r.Y; y < r.Bottom(); y++ {
		for _, run := range w.runs[w.runStart[y]:w.runStart[y+1]] {
			if run.from < r.Right() && run.to > r.X {
				return true
			}
		}
	}
	return false
}

// forget marks all cells in r as unknown in the front buffer, expanding to include
// any wide characters split by r's horizontal edges.
func (w *Writer) forget(r style.Rect) {
	r = r.Intersect(style.Rect{Size: w.front.Size})
	for y := r.Y; y < r.Bottom(); y++ {
		row := cellsOf(&w.front, y)
		from, to := r.X, r.Right()
		if from > 0 && isWide(&row[from-1]) {
			from--
		}
		if isWide(&row[to-1]) && to < len(row) {
			to++
		}
		fill(row[from:to], unknown)
	}
}

func fill(cells []graphics.Cell, c graphics.Cell) {
	for i := range cells {
		cells[i] = c
	}
}
