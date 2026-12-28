package screen

import (
	"slices"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/style"
)

// span is the columns from one up to another.
type span struct{ from, to int }

// findImages notes where the images are, in this frame and in the last.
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

// hasImage reports whether there is or was an image between two columns of row y.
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

// touch notes that the cells of row y between two columns were written to. Rows come in their order.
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

// touched reports whether any cell of r was written to in this frame.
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

// forget marks the cells of r as unknown.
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
