// Package pack is how style.Dimension and style.Color keep their values in a single number. Package style packs them,
// and the packages that lay out and draw take them apart again.
package pack

import (
	"math"
	"sync"
)

// A dimension is an int64. A length keeps its cells in the low 32 bits and its share of the parent above them, in
// units of 1/PercentUnit percent, so that lengths can be added, subtracted and divided as the numbers they are. One
// unit alone marks a length of no cells, which a plain 0 cannot say, since that is a dimension that is not set.
//
// Everything else has one of the tags below in its top byte, which no length reaches, and its value in the low 32 bits:
// the weight of a fraction as a float32, or the index of an entry in the table.
const (
	PercentUnit = 720_720 // Units of one percent. Every number up to 16 divides it.

	tagShift          = 56
	tagFr       int64 = 0x40
	tagClamp    int64 = 0x41
	tagMinMax   int64 = 0x42
	tagAutoFit  int64 = 0x43
	tagAutoFill int64 = 0x44
)

// DimKind is what a dimension is.
type DimKind uint8

// Kinds of dimensions.
const (
	DimAuto     DimKind = iota // Not set.
	DimLength                  // Cells plus a share of the parent.
	DimFr                      // A share of the space left over.
	DimClamp                   // Pref between Lo and Hi.
	DimMinMax                  // A grid track from Lo to Hi.
	DimAutoFit                 // The track Pref as often as it fits, empty ones collapsed.
	DimAutoFill                // The track Pref as often as it fits, empty ones kept.
)

// Dim is a dimension taken apart.
type Dim struct {
	Kind    DimKind
	Cells   int     // Cells of a DimLength.
	Percent float64 // Percent of the parent of a DimLength.
	Weight  float64 // Weight of a DimFr.
	Lo      int64   // Lower bound of a DimClamp or a DimMinMax, itself a dimension.
	Pref    int64   // Preferred length of a DimClamp, or the track of a DimAutoFit or a DimAutoFill.
	Hi      int64   // Upper bound of a DimClamp or a DimMinMax.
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

// maxPercent is how far percentages go before they would run into the tags.
const maxPercent = 1400

// zero is the mark of a length of no cells.
const zero int64 = 1 << 32

// Cells returns the dimension of n cells.
func Cells(n int) int64 {
	if n == 0 {
		return zero
	}
	return int64(min(max(n, math.MinInt32), math.MaxInt32))
}

// Percent returns the dimension of p percent of the parent.
func Percent(p float64) int64 {
	if d := int64(math.Round(min(max(p, -maxPercent), maxPercent)*PercentUnit)) << 32; d != 0 {
		return d
	}
	return zero
}

// Fr returns the dimension of a share of the space left over.
func Fr(weight float64) int64 {
	return tagFr<<tagShift | int64(math.Float32bits(float32(max(weight, 0))))
}

// Clamp returns the dimension of pref between lo and hi.
func Clamp(lo, pref, hi int64) int64 {
	return internDim(dimEntry{tag: tagClamp, lo: lo, pref: pref, hi: hi})
}

// MinMax returns the dimension of a grid track from lo to hi.
func MinMax(lo, hi int64) int64 {
	return internDim(dimEntry{tag: tagMinMax, lo: lo, hi: hi})
}

// AutoRepeat returns the dimension of track repeated as often as it fits, with the empty ones kept if fill is true.
func AutoRepeat(track int64, fill bool) int64 {
	if fill {
		return internDim(dimEntry{tag: tagAutoFill, pref: track})
	}
	return internDim(dimEntry{tag: tagAutoFit, pref: track})
}

// UnpackDim takes d apart.
func UnpackDim(d int64) Dim {
	if d == 0 {
		return Dim{}
	}
	tag := d >> tagShift
	if tag < tagFr || tag > tagAutoFill {
		cells := int32(d)
		units := (d - int64(cells)) >> 32
		if units == 1 { // The mark of a length without a share of the parent.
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

// ResolveDim returns d as a length inside a parent of the given length, before it is rounded to cells. It is false for
// a dimension that leaves the length open: one that is not set, a track, or a DimClamp whose Pref does. The bounds of a
// DimClamp that are set apply either way, so [ClampDim] is for the lengths that ResolveDim does not resolve.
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

// ClampDim returns length within the bounds of d, if d is a DimClamp, and as it is otherwise. The lower bound wins over
// the upper one.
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

// RoundDim returns a length in whole cells.
func RoundDim(length float64) int {
	return int(math.Floor(length + 0.5))
}

// CellsOf returns d in whole cells inside a parent of the given length, or false if d leaves it open.
func CellsOf(d int64, parent int) (cells int, ok bool) {
	length, ok := ResolveDim(d, parent)
	return RoundDim(length), ok
}

// Inset returns the box at x and y with the width w and the height h with a dimension taken off each side. One that
// is not set takes nothing.
func Inset(x, y, w, h int, top, right, bottom, left int64) (insetX, insetY, insetW, insetH int) {
	t, _ := CellsOf(top, h)
	r, _ := CellsOf(right, w)
	b, _ := CellsOf(bottom, h)
	l, _ := CellsOf(left, w)
	return x + l, y + t, max(0, w-l-r), max(0, h-t-b)
}
