package dom

import (
	"math"
	"slices"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// repeat specifies the auto-repetition mode of a grid track template entry.
type repeat uint8

const (
	repeatNone repeat = iota
	repeatFit         // Collapse empty repeated tracks (auto-fit).
	repeatFill        // Preserve empty repeated tracks (auto-fill).
)

// track is a parsed grid track definition from a style template.
type track struct {
	min, max style.Dimension
	fr       float64 // Flexible weight replacing max when > 0.
	repeat   repeat
}

// newTrack unpacks style dimension d into a track definition.
func newTrack(d style.Dimension) track {
	switch u := pack.UnpackDim(int64(d)); u.Kind {
	case pack.DimFr:
		// Clamp weights so flexible tracks stay positive and sums remain finite.
		return track{fr: min(max(u.Weight, 1e-9), 1e9)}
	case pack.DimMinMax:
		lo, hi := newTrack(style.Dimension(u.Lo)), newTrack(style.Dimension(u.Hi))
		return track{min: lo.min, max: hi.max, fr: hi.fr}
	case pack.DimAutoFit:
		t := newTrack(style.Dimension(u.Pref))
		t.repeat = repeatFit
		return t
	case pack.DimAutoFill:
		t := newTrack(style.Dimension(u.Pref))
		t.repeat = repeatFill
		return t
	}
	return track{min: d, max: d}
}

func (t *track) isRelative() bool { return isRelative(t.min) || isRelative(t.max) }

// indefinite converts percentage bounds on t to indefinite dimensions for unsized grids.
func (t track) indefinite() track {
	t.min, t.max = indefinite(t.min), indefinite(t.max)
	return t
}

// sizedTrack holds a grid track's resolved sizing constraints in cells.
type sizedTrack struct {
	base      int     // Initial size before content sizing.
	baseLimit int     // Maximum base size driven by item minimums.
	limit     int     // Maximum size from content (and free space unless autoMax).
	fr        float64 // Flexible weight replacing limit when > 0.
	autoMin   bool    // Minimum track size grows from item minimums.
	autoMax   bool    // Maximum track size grows to fit item preferred sizes.
	collapsed bool
}

// size resolves t's sizing constraints within avail cells. Percentage bounds
// are treated as indefinite unless definite is true. Pure percentage tracks
// share rounding error via shares so they sum cleanly.
func (t track) size(avail int, definite bool, shares *rounder) sizedTrack {
	if !definite {
		t = t.indefinite()
	}
	if length, ok := exact(t.min, avail); ok && t.min == t.max && isRelative(t.min) {
		cells := shares.take(length)
		return sizedTrack{base: cells, baseLimit: cells, limit: cells}
	}
	st := sizedTrack{fr: t.fr}
	least, most := openBounds(t.min, avail)
	base, fixed := whole(t.min, avail)
	if !fixed {
		base = roundCells(least)
	}
	st.base, st.baseLimit, st.autoMin = base, roundLimit(most), !fixed
	limit, fixed := whole(t.max, avail)
	switch {
	case t.fr > 0:
		limit = base
	case !fixed:
		_, most = openBounds(t.max, avail)
		limit, st.autoMax = roundLimit(most), true
	}
	st.limit = max(base, limit)
	return st
}

// roundLimit converts length to cells, mapping +Inf to [math.MaxInt].
func roundLimit(length float64) int {
	if math.IsInf(length, 1) {
		return math.MaxInt
	}
	return roundCells(length)
}

// repeatSize returns t's sizing contributions for auto-repeat count calculation:
// size is the larger of t's definite min and max bounds, and least is its
// definite min (or size if min is indefinite). Both are 0 when neither is definite.
func (t track) repeatSize(avail int, definite bool) (size, least int) {
	if !definite {
		t = t.indefinite()
	}
	least, hasMin := whole(t.min, avail)
	size, _ = whole(t.max, avail)
	size = max(size, least)
	if !hasMin {
		least = size
	}
	return size, least
}

// maxTracks caps the number of columns or rows a grid can expand to.
const maxTracks = 10000

// repeated records the expanded index range [start, end) of an auto-repeated track.
type repeated struct {
	start, end int
	fit        bool
}

// appendTracks appends parsed template tracks to dst, expanding any auto-repeat
// track to fit within avail cells.
func appendTracks(dst []track, template []style.Dimension, avail, gap int, definite bool) ([]track, repeated) {
	for _, d := range template {
		dst = append(dst, newTrack(d))
	}
	at := slices.IndexFunc(dst, func(t track) bool { return t.repeat != repeatNone })
	if at < 0 {
		return dst, repeated{}
	}

	room := avail - (len(dst)-1)*gap
	most := room
	for i, t := range dst {
		if i != at {
			size, least := t.repeatSize(avail, definite)
			room -= size
			most -= least
		}
	}
	room, most = max(0, room), max(0, most)
	t := dst[at]
	count := 1
	if size, _ := t.repeatSize(avail, definite); avail > 0 && size > 0 {
		count = min(maxTracks, max(1, (room+gap)/(size+gap)))
	}
	r := repeated{start: at, end: at + count, fit: t.repeat == repeatFit}
	if least, ok := whole(t.min, avail); ok && definite && avail > 0 && count == 1 && least > most {
		// Shrink a single oversized repeat track to fit the remaining definite space.
		if t.max == t.min {
			t.max = style.Cells(most)
		}
		t.min = style.Cells(most)
	}
	was := len(dst)
	dst = slices.Grow(dst, count-1)[:was+count-1]
	copy(dst[at+count:], dst[at+1:was])
	for i := range count {
		dst[at+i] = t
	}
	for i := range dst {
		dst[i].repeat = repeatNone
	}
	return dst, r
}

// growTracks distributes free cells proportionally by weight among tracks below their limit,
// redistributing any remainder capped by a track's limit.
func growTracks(sizes []int, free int, rule func(i int) (limit int, weight float64)) {
	for free > 0 {
		total := 0.0
		for i := range sizes {
			if limit, weight := rule(i); sizes[i] < limit {
				total += weight
			}
		}
		if total <= 0 {
			return
		}
		round := roundCellsIn(free, total)
		for i := range sizes {
			if limit, weight := rule(i); sizes[i] < limit {
				add := min(round.take(weight), limit-sizes[i], free)
				sizes[i] += add
				free -= add
			}
		}
	}
}
