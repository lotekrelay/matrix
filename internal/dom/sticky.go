package dom

import "github.com/lotekrelay/matrix/style"

// stickyOffsets holds the edge insets for a sticky node relative to its clipping container.
type stickyOffsets struct {
	sides                    style.Side // Active sticky edges.
	top, right, bottom, left int
}

// stickyOffsets resolves n's sticky edge insets within view, defaulting to [style.Top] if none are specified.
func (n *Node) stickyOffsets(view style.Size) (o stickyOffsets) {
	b := &n.shown.box
	set := func(d style.Dimension, length int, side style.Side) int {
		if d == style.Auto {
			return 0
		}
		o.sides |= side
		return signed(d, length)
	}
	o.top, o.bottom = set(b.y.start, view.H, style.Top), set(b.y.end, view.H, style.Bottom)
	o.left, o.right = set(b.x.start, view.W, style.Left), set(b.x.end, view.W, style.Right)
	if o.sides == 0 {
		o.sides = style.Top
	}
	return o
}

// stick positions sticky descendants within clipping container n.
func (n *Node) stick() {
	if len(n.children) == 0 {
		return
	}
	around := style.Rect{
		Point: style.Point{X: n.content.X - n.scroll.X, Y: n.content.Y - n.scroll.Y},
		Size:  style.Size{W: max(n.content.W, n.full.W), H: max(n.content.H, n.full.H)},
	}
	n.stickIn(n, around)
}

func (n *Node) stickIn(up *Node, around style.Rect) {
	for _, ch := range up.children {
		if !ch.laid {
			continue
		}
		if b := &ch.shown.box; b.sticky {
			within := around
			if up != n {
				within = up.content
			}
			ch.hold(n, within)
		}
		if !ch.shown.box.clips && len(ch.children) > 0 {
			n.stickIn(ch, around)
		}
	}
}

// hold shifts sticky node n so it stays within port's content box while remaining inside around.
func (n *Node) hold(port *Node, around style.Rect) {
	view, flow := port.content, n.unstuck()
	o := n.stickyOffsets(view.Size)
	to := style.Point{
		X: holdAlong(flow.X, flow.W, view.X, view.W, around.X, around.W,
			o.sides.Has(style.Left), o.sides.Has(style.Right), o.left, o.right),
		Y: holdAlong(flow.Y, flow.H, view.Y, view.H, around.Y, around.H,
			o.sides.Has(style.Top), o.sides.Has(style.Bottom), o.top, o.bottom),
	}
	n.shiftTo(style.Point{X: to.X - flow.X, Y: to.Y - flow.Y}, port)
}

// shiftTo updates n's sticky offset within port, moving its subtree and refreshing ancestor overflow.
func (n *Node) shiftTo(stuck style.Point, port *Node) {
	by := style.Point{X: stuck.X - n.stuck.X, Y: stuck.Y - n.stuck.Y}
	if by == (style.Point{}) {
		return
	}
	n.stuck = stuck
	n.move(by, n.slot.clip)
	for up := n.parent; up != nil; up = up.parent {
		up.Paint.Pending, up.Paint.Stale = true, true
	}
	for up := n.parent; up != nil && up != port; up = up.parent {
		up.findOverflow()
	}
}

// holdAlong computes a sticky box's clamped coordinate along one axis within
// [view, view+viewSize] and containing bounds [around, around+aroundSize].
// When both atStart and atEnd are set, start takes precedence.
func holdAlong(pos, size, view, viewSize, around, aroundSize int, atStart, atEnd bool, start, end int) int {
	if atStart {
		if least := view + start; pos < least {
			pos = max(pos, min(least, around+aroundSize-size))
		}
	}
	if atEnd {
		most := view + viewSize - size - end
		if atStart {
			most = max(most, view+start)
		}
		if pos > most {
			pos = min(pos, max(most, around))
		}
	}
	return pos
}

// unstick resets sticky offsets for descendants under up when port stops clipping.
func unstick(up, port *Node) {
	for _, ch := range up.children {
		if !ch.laid {
			continue
		}
		if ch.shown.box.sticky {
			ch.shiftTo(style.Point{}, port)
		}
		if !ch.shown.box.clips {
			unstick(ch, port)
		}
	}
}
