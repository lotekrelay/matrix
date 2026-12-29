package dom

import (
	"math"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// exact resolves d against parent length in unrounded cells, clamped to [0, math.MaxInt32].
// It returns false if d is auto or content-sized.
func exact(d style.Dimension, parent int) (float64, bool) {
	if d == style.Auto {
		return 0, false
	}
	length, ok := pack.ResolveDim(int64(d), parent)
	return min(max(length, 0), math.MaxInt32), ok
}

// whole resolves d against parent length and rounds to whole cells.
func whole(d style.Dimension, parent int) (int, bool) {
	length, ok := exact(d, parent)
	return pack.RoundDim(length), ok
}

// signed resolves d against parent length in whole cells, allowing negative values; auto returns 0.
func signed(d style.Dimension, parent int) int {
	if d == style.Auto {
		return 0
	}
	n, _ := pack.CellsOf(int64(d), parent)
	return n
}

// roundCells rounds a non-negative cell length to int, saturating at math.MaxInt32.
func roundCells(length float64) int {
	if length >= math.MaxInt32 {
		return math.MaxInt32
	}
	return pack.RoundDim(length)
}

// isOpen reports whether d delegates sizing to content without fixed or clamped bounds.
func isOpen(d style.Dimension) bool {
	if d == style.Auto {
		return true
	}
	kind := pack.UnpackDim(int64(d)).Kind
	return kind != pack.DimLength && kind != pack.DimClamp
}

// isRelative reports whether d depends on the parent's length.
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

// fixedCells resolves d in whole cells if it is non-auto and independent of parent size.
func fixedCells(d style.Dimension) (int, bool) {
	if d == style.Auto || isRelative(d) {
		return 0, false
	}
	return whole(d, 0)
}

// indefinite strips parent-relative components from d, replacing them with [style.Auto].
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

// openBounds returns the [lo, hi] bounds imposed by a [style.Clamp] whose preferred value is indefinite,
// or (0, +Inf) otherwise.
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

// within clamps v to [lo, hi], with lo taking precedence over hi.
func within(v, lo, hi float64) float64 {
	return max(min(v, hi), lo)
}

// rounder distributes fractional cell lengths across a sequence by rounding cumulative
// boundaries rather than individual lengths, so totals sum accurately and no edge drifts by
// more than half a cell.
type rounder struct {
	unit, position, compensation float64
	edge                         int
}

// roundCellsIn returns a rounder that distributes cells proportionally to weights summing to total.
func roundCellsIn(cells int, total float64) rounder {
	if cells <= 0 || total <= 0 {
		return rounder{}
	}
	return rounder{unit: float64(cells) / total}
}

// take returns the rounded cell count for the next segment of length weight*unit.
func (r *rounder) take(weight float64) int {
	ideal := weight * r.unit
	if ideal <= 0 {
		return 0
	}
	// Kahan summation keeps half-cell boundaries consistent regardless of addition order.
	delta := ideal - r.compensation
	next := r.position + delta
	r.compensation = (next - r.position) - delta
	r.position = next
	before := r.edge
	r.edge = roundCells(next + 1e-9)
	return r.edge - before
}
