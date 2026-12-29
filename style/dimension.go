package style

import (
	"slices"

	"github.com/lotekrelay/matrix/internal/pack"
)

// Dimension represents a layout length along one axis.
//
// Plain integer values specify cell counts (for example, Width: 40). [Pct], [Fr], [Clamp], and [MinMax] construct
// relative, flexible, and bounded lengths. Cells and percentages support arithmetic like CSS calc(): Full - 4 is four
// cells narrower than the parent, and Full / 3 is one third of the parent. Because zero represents [Auto], use [Zero]
// for an explicit zero-cell length.
//
// Grid track definitions also use Dimension: plain numbers specify fixed tracks and [Fr] specifies flexible tracks.
type Dimension int64

// percent stores percentages in the upper 32 bits above the cell count so arithmetic works across both components.
// The multiplier 720_720 is divisible by every integer from 1 through 16, avoiding remainder leakage into the cell bits.
const percent Dimension = 720_720 << 32

// Named dimensions.
const (
	Auto Dimension = 0             // Unset: sized by content or layout defaults.
	Zero Dimension = 1 << 32       // Explicit zero-cell length.
	Full Dimension = 100 * percent // 100% of the parent dimension.
)

// Cells returns a length of n cells for dynamic values, mapping 0 to [Zero]. Perform arithmetic on n before calling
// Cells, because a resulting Dimension of 0 represents [Auto].
func Cells(n int) Dimension {
	return Dimension(pack.Cells(n))
}

// Pct returns p percent of the parent's length.
func Pct(p float64) Dimension {
	return Dimension(pack.Percent(p))
}

// Fr returns a flexible grid track receiving remaining space proportional to weight.
func Fr(weight float64) Dimension {
	return Dimension(pack.Fr(weight))
}

// Clamp bounds preferred between lo and hi. Passing [Auto] leaves the corresponding bound unrestricted.
func Clamp(lo, preferred, hi Dimension) Dimension {
	return Dimension(pack.Clamp(int64(lo), int64(preferred), int64(hi)))
}

// MinMax returns a grid track with minimum size lo and maximum size hi (which may be an [Fr]).
func MinMax(lo, hi Dimension) Dimension {
	return Dimension(pack.MinMax(int64(lo), int64(hi)))
}

// AutoFit repeats track as many times as fit in the container, collapsing empty tracks.
func AutoFit(track Dimension) Dimension {
	return Dimension(pack.AutoRepeat(int64(track), false))
}

// AutoFill repeats track as many times as fit in the container, preserving empty tracks.
func AutoFill(track Dimension) Dimension {
	return Dimension(pack.AutoRepeat(int64(track), true))
}

// Repeat returns tracks repeated count times.
func Repeat(count int, tracks ...Dimension) []Dimension {
	return slices.Repeat(tracks, max(count, 0))
}

// Resolve converts d to whole cells within a parent of length parent. It returns ok=false when d is unconstrained.
func (d Dimension) Resolve(parent int) (cells int, ok bool) {
	return pack.CellsOf(int64(d), parent)
}

// String formats d in CSS notation, such as "40", "1fr", or "calc(100% - 4)".
func (d Dimension) String() string {
	return pack.DimString(int64(d))
}
