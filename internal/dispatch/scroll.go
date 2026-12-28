package dispatch

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/style"
)

const (
	notchRows    = 3 // Rows that a notch of the wheel scrolls.
	notchColumns = 4 // Columns that it scrolls sideways.
)

// Notches turns the Delta of ev from the notches that a terminal counts into cells. With Shift the wheel goes sideways.
func Notches(ev *event.WheelEvent) {
	by := ev.Delta
	if ev.Mod.Has(event.ModShift) && by.X == 0 {
		by = style.Point{X: by.Y}
	}
	ev.Delta = style.Point{X: by.X * notchColumns, Y: by.Y * notchRows}
}

// page returns how many rows a page key scrolls n. One row stays in view for context.
func page(n *dom.Node) int { return max(1, n.Content().H-1) }

// layOut brings the places and offsets of the nodes up to date with what was scrolled since the last layout.
func (d *Dispatcher) layOut() { d.tree.ScrollBy(nil, style.Point{}) }

// scrollAround scrolls the innermost node that can go that way, of n and those around it, by what the given function
// returns for it. It reports whether there was one.
func (d *Dispatcher) scrollAround(n *dom.Node, how manner, by func(n *dom.Node) style.Point) bool {
	d.layOut()
	for ; n != nil; n = n.Parent() {
		if d.scroll(n, by(n), how) {
			return true
		}
	}
	return false
}

// scroll scrolls n by the given cells, or as far as it goes, and reports whether that moves anything.
func (d *Dispatcher) scroll(n *dom.Node, by style.Point, how manner) (moved bool) {
	to, ok := scrolled(n, by)
	if !ok {
		return false
	}
	d.run(d.fiberOf(n), how, func() { moved = d.tree.ScrollTo(n, to) })
	if moved {
		d.invalidate()
	}
	return moved
}

// scrolled returns the offset that n has after scrolling it by the given cells, and whether that is another one.
func scrolled(n *dom.Node, by style.Point) (to style.Point, ok bool) {
	l := n.Layout()
	to = style.Point{
		X: min(max(l.Scroll.X+by.X, 0), l.ScrollMax.X),
		Y: min(max(l.Scroll.Y+by.Y, 0), l.ScrollMax.Y),
	}
	return to, to != l.Scroll
}

// ScrollToward scrolls the innermost node around n, or n itself, that the cell lies past the edge of and that can go
// that way, faster the further away it is. It is for a selection that is held past the edge, and to be called again
// and again. It reports whether there is such a node. If dry is true that is all it does.
func (d *Dispatcher) ScrollToward(n *dom.Node, cell style.Point, dry bool) bool {
	d.layOut()
	screen := d.tree.Root().Bounds()
	for ; n != nil; n = n.Parent() {
		r := n.Content()
		by := style.Point{
			X: past(cell.X, r.X, r.Right(), screen.W),
			Y: past(cell.Y, r.Y, r.Bottom(), screen.H),
		}
		if _, ok := scrolled(n, by); ok && (dry || d.scroll(n, by, 0)) {
			return true
		}
	}
	return false
}

// past returns how far at is outside of the range from lo up to hi, 4 at most. The mouse cannot leave the screen, so
// its outermost cells count as past an edge that is there.
func past(at, lo, hi, end int) int {
	switch {
	case at < lo:
		return max(at-lo, -4)
	case at >= hi:
		return min(at-hi+1, 4)
	case at == 0:
		return -1
	case at == end-1:
		return 1
	}
	return 0
}

// anchor is where the active node was when it was last looked at, counted from the outermost thing around it that
// scrolls, as if nothing were scrolled. So it changes when the node moves or the room for it does, but not when the
// user scrolls away from it.
type anchor struct {
	node  *dom.Node
	place style.Rect
	view  style.Size // The least room that anything around leaves.
	caret style.Point
}

// revealFocus scrolls the active node into view, if the keyboard was used on it or if it has moved.
func (d *Dispatcher) revealFocus() {
	if d.active == nil || !d.active.Shown() || d.active.Bounds().Empty() {
		d.anchor = anchor{}
		return
	}
	if d.root.Next() == fiber.PriorityUrgent || d.tree.NeedsLayout() {
		return // Where it is now is not where it is going to be.
	}
	n := d.active
	next, scrolls := anchorOf(n, d.tree.Root().Bounds().Size)
	prev, reveal := d.anchor, d.reveal
	d.anchor, d.reveal = next, false
	if !scrolls {
		return
	}
	// What the mouse has pressed must not move away from under it, but later on it is to stay in view.
	settled := d.visible || prev.node == n
	moved := false
	switch same := prev.node == n && prev.place == next.place && prev.view == next.view; {
	case reveal || settled && !same:
		d.run(nil, urgent, func() { moved = d.tree.ScrollIntoView(n, style.AlignAuto) })
	case settled && prev.caret != next.caret:
		cell, ok := caretOf(n)
		if !ok {
			return
		}
		part := style.Rect{Point: cell, Size: style.Size{W: 1, H: 1}}
		d.run(nil, urgent, func() { moved = d.tree.ScrollRectIntoView(n, part, style.AlignAuto) })
	}
	if moved {
		d.invalidate()
	}
}

// anchorOf returns the anchor of n on a screen of the given size, and whether anything around it scrolls.
func anchorOf(n *dom.Node, screen style.Size) (a anchor, scrolls bool) {
	a = anchor{node: n, place: n.Bounds(), view: screen}
	if at := n.Attrs().CaretAt; at != nil {
		a.caret = *at
	}
	var outer *dom.Node
	for ch, up := n, n.Parent(); up != nil; ch, up = up, up.Parent() {
		if up.Style().Overflow != style.OverflowScroll || ch.Style().Position == style.PositionAbsolute {
			continue
		}
		outer = up
		a.place = a.place.Add(up.Layout().Scroll)
		a.view.W, a.view.H = min(a.view.W, up.Content().W), min(a.view.H, up.Content().H)
	}
	if outer == nil {
		return a, false
	}
	corner := outer.Content().Point
	a.place = a.place.Add(style.Point{X: -corner.X, Y: -corner.Y})
	return a, true
}
