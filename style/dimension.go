package style

import (
	"slices"

	"github.com/lotekrelay/matrix/internal/pack"
)

// Dimension is a length along one axis of the layout.
//
// A plain number counts cells: Width: 40. [Pct], [Fr], [Clamp] and [MinMax] make the other lengths. Cells and
// percentages can be computed with, as in CSS calc(): Full - 4 is the length of the parent less four cells, and Full/3
// a third of it. The zero value is [Auto], so a length of no cells is written [Zero].
//
// Grid tracks are Dimensions too: 20 is a fixed track, and Fr(1) a flexible one.
type Dimension int64

// percent keeps percentages above the low 32 bits, which count cells, so that arithmetic works on both at once. Its
// factor has every number up to 16 as a divisor, so a percentage divided by one leaves no remainder among the cells.
const percent Dimension = 720_720 << 32

// Named lengths.
const (
	Auto Dimension = 0             // Not set: as long as the content asks for or the layout gives.
	Zero Dimension = 1 << 32       // No cells at all.
	Full Dimension = 100 * percent // As long as the parent.
)

// Cells returns a length of n cells, for an n that is not a constant. Cells(0) is [Zero]. Compute with n, not with the
// result: a Dimension that comes to 0 is [Auto].
func Cells(n int) Dimension {
	return Dimension(pack.Cells(n))
}

// Pct returns p percent of the length of the parent.
func Pct(p float64) Dimension {
	return Dimension(pack.Percent(p))
}

// Fr returns a share of the space left over in a grid, in proportion to weight.
func Fr(weight float64) Dimension {
	return Dimension(pack.Fr(weight))
}

// Clamp returns preferred, but no less than lo and no more than hi. [Auto] leaves a bound open.
func Clamp(lo, preferred, hi Dimension) Dimension {
	return Dimension(pack.Clamp(int64(lo), int64(preferred), int64(hi)))
}

// MinMax returns a grid track that is lo at the least and grows up to hi, which may be an [Fr].
func MinMax(lo, hi Dimension) Dimension {
	return Dimension(pack.MinMax(int64(lo), int64(hi)))
}

// AutoFit returns track repeated as often as it fits, with the empty ones collapsed.
func AutoFit(track Dimension) Dimension {
	return Dimension(pack.AutoRepeat(int64(track), false))
}

// AutoFill returns track repeated as often as it fits, with the empty ones kept.
func AutoFill(track Dimension) Dimension {
	return Dimension(pack.AutoRepeat(int64(track), true))
}

// Repeat returns tracks repeated count times.
func Repeat(count int, tracks ...Dimension) []Dimension {
	return slices.Repeat(tracks, max(count, 0))
}

// Resolve returns d in whole cells inside a parent of the given length, or false if d leaves it open.
func (d Dimension) Resolve(parent int) (cells int, ok bool) {
	return pack.CellsOf(int64(d), parent)
}

// String returns d in CSS notation, such as "40", "1fr" or "calc(100% - 4)".
func (d Dimension) String() string {
	return pack.DimString(int64(d))
}
