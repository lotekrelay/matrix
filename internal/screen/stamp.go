package screen

import (
	"image"
	"slices"

	"github.com/lotekrelay/matrix/internal/gfx"
	"github.com/lotekrelay/matrix/style"
)

// defaultCell is the assumed cell size in pixels when the terminal does not report one.
var defaultCell = image.Pt(10, 20)

// stamp tracks a cell-resident image (Sixel or iTerm2), which subsequent text
// writes overwrite in place.
type stamp struct {
	rect   style.Rect
	hash   uint64
	source image.Rectangle
	opaque bool
}

func stampOf(p *place) stamp {
	return stamp{rect: p.Rect, hash: p.Hash, source: p.source(), opaque: p.Opaque}
}

// matchStamps reconciles previous and current cell-resident images, skipping cell
// updates under persistent opaque stamps and invalidating cells exposed by removed stamps.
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

// covers reports whether an opaque image will occupy r in the current frame.
// If fresh is true, the covering image must be new (so redrawing it overwrites old pixels).
func (w *Writer) covers(r style.Rect, fresh bool) bool {
	for next := range w.newStamps {
		if next.opaque && next.rect == r && !(fresh && w.stamps[next]) {
			return true
		}
	}
	return false
}

// skipCovered syncs front to back inside r so unchanged opaque stamps suppress
// redundant cell redraws underneath.
func (w *Writer) skipCovered(r style.Rect) {
	for y := r.Y; y < min(r.Bottom(), w.front.H); y++ {
		back, front := cellsOf(&w.back, y), cellsOf(&w.front, y)
		from, to := r.X, min(r.Right(), len(front))
		if from >= to || isWide(&back[to-1]) || isWide(&front[to-1]) ||
			from > 0 && (isWide(&back[from-1]) || isWide(&front[from-1])) {
			continue // Leave rows where r's edges split a wide character.
		}
		copy(front[from:to], back[from:to])
	}
}

// drawStamps emits Sixel or iTerm2 sequences for stamps that are new, forced,
// overlapped by cell writes, or overlapped by a newly drawn stamp below them.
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
