package overlay

import "github.com/lotekrelay/matrix/style"

// leastRoom is how many cells there have to be beside an anchor for a panel to go there. It takes a frame and a line.
const leastRoom = 3

// spot is where a panel goes.
type spot struct {
	at   style.Point
	most style.Size // Room that it can take up.
}

// span is the anchor or the screen in one direction.
type span struct{ from, to int }

// beside returns where a panel of the given size goes on a screen of the size area, next to anchor. It is on the given
// side if it has room there, or if there is even less on the other one. A corner is the side above or below, flush with
// the other end of the anchor. While the size is not known yet it can be zero.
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

// next returns where size cells go before or after a, and how many there can be. That is the room on the side that has
// more of it: what does not fit on the side it is meant for has to be able to outgrow that, or it could not be told.
func next(a span, length, size int, before bool) (at, most int) {
	ahead, behind := a.from, length-a.to
	if most = max(ahead, behind); most < leastRoom {
		return min(max(a.to, 0), max(length-size, 0)), length // It has to cover the anchor.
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

// along returns where size cells go that begin where a does, or end where it does, as far as the screen lets them.
func along(a span, length, size int, end bool) int {
	at := a.from
	if end {
		at = a.to - size
	}
	return max(min(at, length-size), 0)
}
