package dispatch

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/style"
)

const (
	notchRows    = 3 // Vertical cells scrolled per wheel notch.
	notchColumns = 4 // Horizontal cells scrolled per wheel notch.
)

// Notches converts ev.Delta from terminal wheel notches into cells.
// When Shift is held and ev.Delta.X is zero, vertical notches map to horizontal scrolling.
func Notches(ev *event.WheelEvent) {
	by := ev.Delta
	if ev.Mod.Has(event.ModShift) && by.X == 0 {
		by = style.Point{X: by.Y}
	}
	ev.Delta = style.Point{X: by.X * notchColumns, Y: by.Y * notchRows}
}

// page returns the vertical scroll step for PageUp/PageDown, keeping one row for context.
func page(n *dom.Node) int { return max(1, n.Content().H-1) }

// layOut flushes pending scroll offsets into node geometry without moving any node.
func (d *Dispatcher) layOut() { d.tree.ScrollBy(nil, style.Point{}) }

// scrollAround scrolls the innermost ancestor of n (including n) that can move
// using the delta returned by by, and reports whether scrolling occurred.
func (d *Dispatcher) scrollAround(n *dom.Node, how manner, by func(n *dom.Node) style.Point) bool {
	d.layOut()
	for ; n != nil; n = n.Parent() {
		if d.scroll(n, by(n), how) {
			return true
		}
	}
	return false
}

// scroll clamps and applies a scroll delta to n and reports whether its offset changed.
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

// scrolled returns n's clamped scroll offset after applying delta by, and reports whether it changed.
func scrolled(n *dom.Node, by style.Point) (to style.Point, ok bool) {
	l := n.Layout()
	to = style.Point{
		X: min(max(l.Scroll.X+by.X, 0), l.ScrollMax.X),
		Y: min(max(l.Scroll.Y+by.Y, 0), l.ScrollMax.Y),
	}
	return to, to != l.Scroll
}

// ScrollToward auto-scrolls the innermost scrollable ancestor of n (including n)
// when cell lies past its content edge, scaling speed with distance from the edge.
// Callers invoke it repeatedly while dragging a selection past an edge.
// It reports whether a scrollable target exists; when dry is true it performs no scrolling.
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

// past returns the signed distance of at outside [lo, hi), clamped to [-4, 4].
// Because the pointer cannot move past the screen boundary, cells at 0 or end-1
// still trigger a 1-cell scroll.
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

// anchor snapshots the active node's unscrolled position relative to its outermost
// scroll ancestor, so layout or viewport changes trigger revealFocus while manual
// scrolling away from the node does not.
type anchor struct {
	node  *dom.Node
	place style.Rect
	view  style.Size // Minimum content dimensions across enclosing scroll containers.
	caret style.Point
}

// revealFocus scrolls the active node or its caret into view after keyboard focus or layout movement.
func (d *Dispatcher) revealFocus() {
	if d.active == nil || !d.active.Shown() || d.active.Bounds().Empty() {
		d.anchor = anchor{}
		return
	}
	if d.root.Next() == fiber.PriorityUrgent || d.tree.NeedsLayout() {
		return // Wait for pending urgent renders and layout to settle.
	}
	n := d.active
	next, scrolls := anchorOf(n, d.tree.Root().Bounds().Size)
	prev, reveal := d.anchor, d.reveal
	d.anchor, d.reveal = next, false
	if !scrolls {
		return
	}
	// Do not scroll a newly mouse-focused node out from under the pointer, but track later moves.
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

// anchorOf computes n's scroll-invariant anchor and reports whether n has any scroll ancestor.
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
