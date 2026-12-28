package screen

import (
	"image"
	"slices"

	"github.com/lotekrelay/matrix/internal/gfx"
	"github.com/lotekrelay/matrix/style"
)

// defaultCell is the size of a cell in pixels where the terminal does not tell.
var defaultCell = image.Pt(10, 20)

// stamp is an image that was drawn into the cells of the terminal, as Sixel and iTerm2 do. Text that is printed there
// replaces it.
type stamp struct {
	rect   style.Rect
	hash   uint64
	source image.Rectangle
	opaque bool
}

func stampOf(p *place) stamp {
	return stamp{rect: p.Rect, hash: p.Hash, source: p.source(), opaque: p.Opaque}
}

// matchStamps compares the images in the cells with those that are to be there, and has the cells printed again that
// have one to get rid of.
func (w *Writer) matchStamps() {
	clear(w.newStamps)
	if w.Graphics() > GraphicsKitty {
		for i := range w.places {
			if w.newStamps == nil {
				w.newStamps = make(map[stamp]bool)
			}
			w.newStamps[stampOf(&w.places[i])] = true
		}
	}
	for old := range w.stamps {
		if old.opaque && w.covers(old.rect, false) {
			w.skipCovered(old.rect)
		}
	}
	for old := range w.stamps {
		if !w.newStamps[old] && !w.covers(old.rect, true) {
			w.forget(old.rect)
		}
	}
}

// covers reports whether there is to be an opaque image at r, and one that was not there before if fresh is true. Drawn
// anew, it leaves nothing of what was there.
func (w *Writer) covers(r style.Rect, fresh bool) bool {
	for next := range w.newStamps {
		if next.opaque && next.rect == r && !(fresh && w.stamps[next]) {
			return true
		}
	}
	return false
}

// skipCovered takes the cells of r for shown, since the image that is over them stays there.
func (w *Writer) skipCovered(r style.Rect) {
	for y := r.Y; y < min(r.Bottom(), w.front.H); y++ {
		back, front := cellsOf(&w.back, y), cellsOf(&w.front, y)
		from, to := r.X, min(r.Right(), len(front))
		if from >= to || isWide(&back[to-1]) || isWide(&front[to-1]) ||
			from > 0 && (isWide(&back[from-1]) || isWide(&front[from-1])) {
			continue // A wide character may be cut by the edge.
		}
		copy(front[from:to], back[from:to])
	}
}

// drawStamps draws the images into the cells that are new, or that something was drawn over.
func (w *Writer) drawStamps() {
	protocol := w.Graphics()
	cell := w.term.Cell
	if cell.X <= 0 || cell.Y <= 0 {
		cell = defaultCell
	}
	w.stamped = w.stamped[:0]
	for i := range w.places {
		p := &w.places[i]
		below := func(r style.Rect) bool { return !r.Intersect(p.Rect).Empty() }
		if w.stamps[stampOf(p)] && !w.restamp && !w.touched(p.Rect) && !slices.ContainsFunc(w.stamped, below) {
			continue
		}
		w.stamped = append(w.stamped, p.Rect)
		if w.inline {
			w.moveTo(p.Rect.X, p.Rect.Y, false)
			w.out = append(w.out, saveCursor...)
			w.shared.parked.Store(false)
		}
		start := len(w.out)
		if !w.inline {
			w.at = style.Point{X: -1, Y: -1}
			w.moveTo(p.Rect.X, p.Rect.Y, false)
		}
		if protocol == GraphicsSixel {
			w.out = gfx.AppendSixel(w.out, p.crop(), image.Pt(p.Rect.W*cell.X, p.Rect.H*cell.Y))
		} else {
			w.out = gfx.AppendITerm2(w.out, p.crop(), p.Rect.Size)
			if w.term.Tmux {
				w.out = gfx.WrapTmux(w.out, start)
			}
		}
		if w.inline {
			w.out = append(w.out, restoreCursor...)
		} else {
			w.at = style.Point{X: -1, Y: -1}
		}
	}
}
