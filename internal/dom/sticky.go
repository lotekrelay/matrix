package dom

import "github.com/lotekrelay/matrix/style"

// stickyOffsets are the cells that a sticky node keeps from the sides of what it sticks to.
type stickyOffsets struct {
	sides                    style.Side // The sides that it is held at.
	top, right, bottom, left int
}

// stickyOffsets returns the offsets of n inside a view of the given size. Without any it is held at the top.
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

// stick moves what is sticky in n, which clips it, to where it is held.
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

// hold keeps n inside the view of port, as long as it stays inside of around.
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

// shiftTo sets how far n is moved for being sticky inside of port.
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

// holdAlong returns where a box at pos goes along one axis to stay inside of a view, and of the box around it. It is
// held at the start, at the end, or at both, in which case the start wins.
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

// unstick puts what is sticky in up back in its place, since port, which it stuck to, does not clip any longer.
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
