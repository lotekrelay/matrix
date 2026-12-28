package dom

import (
	"math"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// exact returns d as the length of a box inside a parent of the given length, before it is rounded, or false if d
// leaves it open. A box is never shorter than nothing.
func exact(d style.Dimension, parent int) (float64, bool) {
	if d == style.Auto {
		return 0, false
	}
	length, ok := pack.ResolveDim(int64(d), parent)
	return min(max(length, 0), math.MaxInt32), ok
}

// whole is exact in whole cells.
func whole(d style.Dimension, parent int) (int, bool) {
	length, ok := exact(d, parent)
	return pack.RoundDim(length), ok
}

// signed returns d in whole cells, which can be below zero, or 0 if d is not set.
func signed(d style.Dimension, parent int) int {
	if d == style.Auto {
		return 0
	}
	n, _ := pack.CellsOf(int64(d), parent)
	return n
}

// roundCells returns a length that is not negative in whole cells.
func roundCells(length float64) int {
	if length >= math.MaxInt32 {
		return math.MaxInt32
	}
	return pack.RoundDim(length)
}

// isOpen reports whether d leaves the length to the content and sets no bounds for it either.
func isOpen(d style.Dimension) bool {
	if d == style.Auto {
		return true
	}
	kind := pack.UnpackDim(int64(d)).Kind
	return kind != pack.DimLength && kind != pack.DimClamp
}

// isRelative reports whether d depends on the length of the parent.
func isRelative(d style.Dimension) bool {
	if d == style.Auto {
		return false
	}
	switch u := pack.UnpackDim(int64(d)); u.Kind {
	case pack.DimLength:
		return u.Percent != 0
	case pack.DimClamp, pack.DimMinMax:
		return isRelative(style.Dimension(u.Lo)) || isRelative(style.Dimension(u.Pref)) ||
			isRelative(style.Dimension(u.Hi))
	case pack.DimAutoFit, pack.DimAutoFill:
		return isRelative(style.Dimension(u.Pref))
	}
	return false
}

// fixedCells returns the cells of d if they are the same inside of every parent.
func fixedCells(d style.Dimension) (int, bool) {
	if d == style.Auto || isRelative(d) {
		return 0, false
	}
	return whole(d, 0)
}

// indefinite returns d for a parent whose length is not known yet: what depends on that is not set.
func indefinite(d style.Dimension) style.Dimension {
	if !isRelative(d) {
		return d
	}
	u := pack.UnpackDim(int64(d))
	if u.Kind != pack.DimClamp {
		return style.Auto
	}
	return style.Clamp(indefinite(style.Dimension(u.Lo)), indefinite(style.Dimension(u.Pref)),
		indefinite(style.Dimension(u.Hi)))
}

// openBounds returns the bounds that d sets for a length it leaves to the content: those of a [style.Clamp] around
// [style.Auto], and otherwise zero and infinity.
func openBounds(d style.Dimension, parent int) (lo, hi float64) {
	lo, hi = 0, math.Inf(1)
	if d == style.Auto {
		return lo, hi
	}
	u := pack.UnpackDim(int64(d))
	if u.Kind != pack.DimClamp {
		return lo, hi
	}
	if _, ok := exact(style.Dimension(u.Pref), parent); ok {
		return lo, hi
	}
	lo, hi = openBounds(style.Dimension(u.Pref), parent)
	if most, ok := exact(style.Dimension(u.Hi), parent); ok {
		hi = min(hi, most)
	}
	if least, ok := exact(style.Dimension(u.Lo), parent); ok {
		lo = least
	}
	return lo, max(lo, hi)
}

// within returns v, but no less than lo and no more than hi. The lower bound wins.
func within(v, lo, hi float64) float64 {
	return max(min(v, hi), lo)
}

// rounder rounds a run of lengths to whole cells by the edges between them instead of one by one, so that lengths that
// add up to a whole fill it, and no edge is off by more than half a cell.
type rounder struct {
	unit, position, compensation float64
	edge                         int
}

// roundCellsIn returns a rounder that divides cells by weights that add up to total.
func roundCellsIn(cells int, total float64) rounder {
	if cells <= 0 || total <= 0 {
		return rounder{}
	}
	return rounder{unit: float64(cells) / total}
}

// take returns the cells of the next length, which is weight units long.
func (r *rounder) take(weight float64) int {
	ideal := weight * r.unit
	if ideal <= 0 {
		return 0
	}
	// Compensated addition keeps edges halfway between two cells on the same side, whatever the order in which flex
	// and grid add the same lengths up.
	delta := ideal - r.compensation
	next := r.position + delta
	r.compensation = (next - r.position) - delta
	r.position = next
	before := r.edge
	r.edge = roundCells(next + 1e-9)
	return r.edge - before
}
