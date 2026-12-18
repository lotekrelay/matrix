package matrix

import "math"

// trackRounder snaps cumulative boundaries instead of rounding children
// independently. Each boundary stays within half a cell of its ideal position,
// including across long runs of equally sized items. Integer insets and frozen
// tracks can be handled separately without shifting the fractional remainder.
type trackRounder struct {
	unit, position, compensation float64
	edge                         int
}

func makeTrackRounder(cells int, totalWeight float64) trackRounder {
	if cells <= 0 || !(totalWeight > 0) {
		return trackRounder{}
	}
	return trackRounder{unit: float64(cells) / totalWeight}
}

func (r *trackRounder) take(weight float64) int {
	ideal := weight * r.unit
	if !(ideal > 0) {
		return 0
	}
	// Compensated addition keeps exact half-cell ties consistent between
	// flex and grid, which compute the same ideal sizes in different orders.
	delta := ideal - r.compensation
	next := r.position + delta
	r.compensation = (next - r.position) - delta
	r.position = next
	prev := r.edge
	if next >= float64(math.MaxInt) {
		r.edge = math.MaxInt
	} else {
		r.edge = int(math.Round(next + 1e-9))
	}
	return r.edge - prev
}
