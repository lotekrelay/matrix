// Package pack defines the compact integer encodings used by style.Dimension
// and style.Color, along with helpers to construct, unpack, and resolve them.
package pack

import (
	"math"
	"sync"
)

// PercentUnit is the fixed-point scale for one percent (divisible by every
// integer from 1 through 16).
//
// Packed dimensions are stored in an int64. Lengths store a signed cell count
// in the low 32 bits and a percentage in units of 1/PercentUnit above it,
// allowing direct integer arithmetic; a single unit (1<<32) represents an
// explicit zero length distinct from an unset 0 ([DimAuto]). Non-length
// dimensions store a tag in the high byte (outside the valid percentage range)
// and either a float32 weight or an interned table index in the low 32 bits.
const (
	PercentUnit = 720_720

	tagShift          = 56
	tagFr       int64 = 0x40
	tagClamp    int64 = 0x41
	tagMinMax   int64 = 0x42
	tagAutoFit  int64 = 0x43
	tagAutoFill int64 = 0x44
)

// DimKind identifies the kind of a packed dimension.
type DimKind uint8

// Supported [DimKind] values.
const (
	DimAuto     DimKind = iota // Unset / automatic dimension.
	DimLength                  // Fixed cells plus a percentage of the parent.
	DimFr                      // Fractional share of remaining space.
	DimClamp                   // Preferred length clamped between Lo and Hi.
	DimMinMax                  // Grid track bounded between Lo and Hi.
	DimAutoFit                 // Repeated Pref tracks with empty tracks collapsed.
	DimAutoFill                // Repeated Pref tracks with empty tracks preserved.
)

// Dim is the unpacked representation of a packed dimension.
type Dim struct {
	Kind    DimKind
	Cells   int     // Cell count for DimLength.
	Percent float64 // Parent percentage for DimLength.
	Weight  float64 // Weight for DimFr.
	Lo      int64   // Packed lower bound for DimClamp or DimMinMax.
	Pref    int64   // Packed preferred length for DimClamp, or track size for DimAutoFit/DimAutoFill.
	Hi      int64   // Packed upper bound for DimClamp or DimMinMax.
}

type dimEntry struct {
	tag          int64
	lo, pref, hi int64
}

var dims struct {
	sync.RWMutex
	entries []dimEntry
	index   map[dimEntry]int64
}

func internDim(e dimEntry) int64 {
	dims.RLock()
	i, ok := dims.index[e]
	dims.RUnlock()
	if !ok {
		dims.Lock()
		if i, ok = dims.index[e]; !ok {
			if dims.index == nil {
				dims.index = make(map[dimEntry]int64)
			}
			i = int64(len(dims.entries))
			dims.entries = append(dims.entries, e)
			dims.index[e] = i
		}
		dims.Unlock()
	}
	return e.tag<<tagShift | i
}

// maxPercent bounds packed percentages so their high byte never collides with dimension tags.
const maxPercent = 1400

// zero is the sentinel encoding for an explicit zero-cell length (distinct from DimAuto 0).
const zero int64 = 1 << 32

// Cells packs a fixed length of n cells.
func Cells(n int) int64 {
	if n == 0 {
		return zero
	}
	return int64(min(max(n, math.MinInt32), math.MaxInt32))
}

// Percent packs a length of p percent of the parent.
func Percent(p float64) int64 {
	if d := int64(math.Round(min(max(p, -maxPercent), maxPercent)*PercentUnit)) << 32; d != 0 {
		return d
	}
	return zero
}

// Fr packs a fractional grid/flex weight.
func Fr(weight float64) int64 {
	return tagFr<<tagShift | int64(math.Float32bits(float32(max(weight, 0))))
}

// Clamp packs a dimension that clamps pref between lo and hi.
func Clamp(lo, pref, hi int64) int64 {
	return internDim(dimEntry{tag: tagClamp, lo: lo, pref: pref, hi: hi})
}

// MinMax packs a grid track sized between lo and hi.
func MinMax(lo, hi int64) int64 {
	return internDim(dimEntry{tag: tagMinMax, lo: lo, hi: hi})
}

// AutoRepeat packs a repeating grid track, keeping empty tracks when fill is true (auto-fill) or collapsing them when false (auto-fit).
func AutoRepeat(track int64, fill bool) int64 {
	if fill {
		return internDim(dimEntry{tag: tagAutoFill, pref: track})
	}
	return internDim(dimEntry{tag: tagAutoFit, pref: track})
}

// UnpackDim decodes a packed dimension into a [Dim].
func UnpackDim(d int64) Dim {
	if d == 0 {
		return Dim{}
	}
	tag := d >> tagShift
	if tag < tagFr || tag > tagAutoFill {
		cells := int32(d)
		units := (d - int64(cells)) >> 32
		if units == 1 { // Explicit zero sentinel (no percentage component).
			units = 0
		}
		return Dim{Kind: DimLength, Cells: int(cells), Percent: float64(units) / PercentUnit}
	}
	if tag == tagFr {
		return Dim{Kind: DimFr, Weight: float64(math.Float32frombits(uint32(d)))}
	}
	dims.RLock()
	e := dims.entries[uint32(d)]
	dims.RUnlock()
	switch tag {
	case tagClamp:
		return Dim{Kind: DimClamp, Lo: e.lo, Pref: e.pref, Hi: e.hi}
	case tagMinMax:
		return Dim{Kind: DimMinMax, Lo: e.lo, Hi: e.hi}
	case tagAutoFit:
		return Dim{Kind: DimAutoFit, Pref: e.pref}
	default:
		return Dim{Kind: DimAutoFill, Pref: e.pref}
	}
}

// ResolveDim evaluates d against parent before rounding to whole cells. It
// returns false for dimensions without a definite length (unset, grid tracks,
// or a [DimClamp] with an indefinite Pref). Use [ClampDim] to apply a
// [DimClamp]'s bounds to an externally computed length.
func ResolveDim(d int64, parent int) (length float64, ok bool) {
	switch u := UnpackDim(d); u.Kind {
	case DimLength:
		return float64(u.Cells) + u.Percent*float64(parent)/100, true
	case DimClamp:
		pref, ok := ResolveDim(u.Pref, parent)
		if !ok {
			return 0, false
		}
		return ClampDim(d, pref, parent), true
	}
	return 0, false
}

// ClampDim clamps length to the bounds of d when d is a [DimClamp], returning
// length unchanged otherwise. When bounds conflict, Lo takes precedence over Hi.
func ClampDim(d int64, length float64, parent int) float64 {
	u := UnpackDim(d)
	if u.Kind != DimClamp {
		return length
	}
	if hi, ok := ResolveDim(u.Hi, parent); ok {
		length = min(length, hi)
	}
	if lo, ok := ResolveDim(u.Lo, parent); ok {
		length = max(length, lo)
	}
	return length
}

// RoundDim rounds a floating-point length to the nearest integer cell count.
func RoundDim(length float64) int {
	return int(math.Floor(length + 0.5))
}

// CellsOf resolves d against parent and rounds it to whole cells, returning false if d is indefinite.
func CellsOf(d int64, parent int) (cells int, ok bool) {
	length, ok := ResolveDim(d, parent)
	return RoundDim(length), ok
}

// Inset shrinks the rectangle (x, y, w, h) by the resolved top, right, bottom,
// and left dimensions. Unset or indefinite sides inset by 0.
func Inset(x, y, w, h int, top, right, bottom, left int64) (insetX, insetY, insetW, insetH int) {
	t, _ := CellsOf(top, h)
	r, _ := CellsOf(right, w)
	b, _ := CellsOf(bottom, h)
	l, _ := CellsOf(left, w)
	return x + l, y + t, max(0, w-l-r), max(0, h-t-b)
}
