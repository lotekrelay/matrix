package overlay

import "github.com/lotekrelay/matrix/style"

// leastRoom is the minimum cells required beside an anchor to place a panel
// there (a border frame plus one content line).
const leastRoom = 3

// spot describes a placed panel's origin and maximum available bounds.
type spot struct {
	at   style.Point
	most style.Size
}

// span represents a 1D interval [from, to) along an axis.
type span struct{ from, to int }

// beside computes placement for a panel of the given size within area adjacent
// to anchor on side, flipping to the opposite side if the preferred side lacks
// room and the opposite side has more. Corner sides place above or below anchor,
// aligned to its matching horizontal edge. size may be zero before initial
// measurement.
func beside(anchor style.Rect, area, size style.Size, side style.Side) (s spot) {
	x, y := span{anchor.X, anchor.Right()}, span{anchor.Y, anchor.Bottom()}
	if side&(style.Top|style.Bottom) == 0 && side&(style.Left|style.Right) != 0 {
		s.at.X, s.most.W = next(x, area.W, size.W, side.Has(style.Left))
		s.at.Y, s.most.H = along(y, area.H, size.H, false), area.H
		return s
	}
	s.at.Y, s.most.H = next(y, area.H, size.H, side.Has(style.Top))
	s.at.X, s.most.W = along(x, area.W, size.W, side.Has(style.Right)), area.W
	return s
}

// next places a span of length size before or after a within [0, length),
// returning the origin and the maximum available extent. It returns the larger
// side's space as most so a panel can measure past the preferred side's limit
// and trigger flipping to the roomier side.
func next(a span, length, size int, before bool) (at, most int) {
	ahead, behind := a.from, length-a.to
	if most = max(ahead, behind); most < leastRoom {
		return min(max(a.to, 0), max(length-size, 0)), length // Neither side has enough room; overlap the anchor.
	}
	if before && ahead < size && behind > ahead {
		before = false
	} else if !before && behind < size && ahead > behind {
		before = true
	}
	if before {
		return max(min(a.from, length)-size, 0), most
	}
	return max(a.to, 0), most
}

// along aligns a span of length size to the start (or end, when end is true) of
// a, clamped to [0, length-size].
func along(a span, length, size int, end bool) int {
	at := a.from
	if end {
		at = a.to - size
	}
	return max(min(at, length-size), 0)
}
