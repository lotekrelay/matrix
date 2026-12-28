package dom

import (
	"math"
	"slices"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// repeat says whether a track stands for as many as fit.
type repeat uint8

const (
	repeatNone repeat = iota
	repeatFit         // The empty ones collapse.
	repeatFill        // The empty ones stay.
)

// track is a grid track as a style defines it.
type track struct {
	min, max style.Dimension
	fr       float64 // Share of the free space, in place of max.
	repeat   repeat
}

// newTrack takes the track d apart.
func newTrack(d style.Dimension) track {
	switch u := pack.UnpackDim(int64(d)); u.Kind {
	case pack.DimFr:
		// Within these bounds a weight always counts as flexible, and sums stay finite.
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

// indefinite returns t for a grid whose size is not known yet.
func (t track) indefinite() track {
	t.min, t.max = indefinite(t.min), indefinite(t.max)
	return t
}

// sizedTrack is a track with its lengths in cells.
type sizedTrack struct {
	base      int     // Size before any content counts.
	baseLimit int     // Most that the minimum of an item can make of base.
	limit     int     // Most that content and, unless autoMax, free space can make of the track.
	fr        float64 // Share of the free space, in place of limit.
	autoMin   bool    // The minimum sizes of the items raise base.
	autoMax   bool    // The track is as large as its items like it to be.
	collapsed bool
}

// size measures t in a grid of avail cells. What is a share of the grid is not set unless avail is its definite size.
// Tracks that are nothing but a share are rounded together by shares, so that they fill what they should.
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

// roundLimit is roundCells with [math.MaxInt] for no limit.
func roundLimit(length float64) int {
	if math.IsInf(length, 1) {
		return math.MaxInt
	}
	return roundCells(length)
}

// repeatSize returns the size that t counts with when repeated tracks are fitted into the grid, which is its largest
// one if that is definite but no less than its smallest, and the least that it takes of the grid. Both are 0 without a
// definite size.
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

// maxTracks is the most columns or rows that a grid can have.
const maxTracks = 10000

// repeated is the tracks from start to end that one has been repeated as.
type repeated struct {
	start, end int
	fit        bool
}

// appendTracks adds the tracks of a template to dst, with one that repeats as often as it fits in avail.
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
		// A single track that is too large for the grid gives way rather than go over its end.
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

// growTracks divides free cells among the tracks below their limit by weight, and hands on what one has no space for.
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
