package dom

import "github.com/lotekrelay/matrix/style"

// scrollTo has n scroll to the given offset at the next layout, or as close to it as it goes.
func (n *Node) scrollTo(offset style.Point) {
	n.want = offset
	n.markStale()
}

// clampOffset returns offset, or the closest one that n can be scrolled to.
func (n *Node) clampOffset(offset style.Point) style.Point {
	most := n.scrollMax()
	return style.Point{X: min(max(offset.X, 0), most.X), Y: min(max(offset.Y, 0), most.Y)}
}

// scroll takes n to an offset that it can have, or asks whoever has the offset to do that. It reports whether there was
// anything to do.
func (t *Tree) scroll(n *Node, to style.Point) (moved bool) {
	a := n.attrs
	if to == n.scroll || a.Scroll != nil && a.OnScroll == nil {
		return false
	}
	if a.Scroll == nil {
		n.scrollTo(to)
	}
	if a.OnScroll != nil {
		a.OnScroll(to)
	}
	return true
}

// ScrollTo scrolls the content of n to offset, or as close to it as it goes. It reports whether that moves anything. A
// node whose offset someone else has is not scrolled, but its OnScroll is called.
func (t *Tree) ScrollTo(n *Node, offset style.Point) (moved bool) {
	t.settle()
	return t.scroll(n, n.clampOffset(offset))
}

// ScrollBy scrolls the innermost node by the given cells that can go that way, of n and those around it. It returns the
// node, or nil if there is none.
func (t *Tree) ScrollBy(n *Node, by style.Point) *Node {
	t.settle()
	for ; n != nil; n = n.parent {
		if to := n.clampOffset(n.scroll.Add(by)); to != n.scroll && t.scroll(n, to) {
			return n
		}
	}
	return nil
}

// Scroller returns the innermost node around n that scrolls its content, or nil.
func (n *Node) Scroller() *Node {
	for up := n.parent; up != nil; up = up.parent {
		if up.shown.box.scrolls {
			return up
		}
	}
	return nil
}

// ScrollIntoView scrolls everything around n so that it shows, and reports whether anything moves. With align it goes
// to the start, the center or the end of the rows of what scrolls. Otherwise, and among the columns, it goes no further
// than it takes.
func (t *Tree) ScrollIntoView(n *Node, align style.Align) (moved bool) {
	t.settle()
	return t.reveal(n, n.bounds, align)
}

// ScrollRectIntoView is [Tree.ScrollIntoView] for a part of n, such as the text caret, in cells of the screen.
func (t *Tree) ScrollRectIntoView(n *Node, part style.Rect, align style.Align) (moved bool) {
	t.settle()
	return t.reveal(n, part, align)
}

// reveal scrolls from the inside out. What it has scrolled already has not moved on the screen yet, so it takes goal
// along by hand.
func (t *Tree) reveal(n *Node, goal style.Rect, align style.Align) (moved bool) {
	var caret style.Rect
	searched := false
	shift := style.Point{}
	for ch, up := n, n.parent; up != nil && !goal.Empty(); ch, up = up, up.parent {
		if up.shown.box.scrolls && !ch.shown.box.absolute {
			view := up.viewFor(ch, goal)
			if view.Empty() {
				return moved
			}
			// What does not fit is shown where the text caret is, if there is one.
			if goal.W > view.W || goal.H > view.H {
				if !searched {
					caret, searched = n.caret(), true
				}
				if goal.W > view.W && !caret.Empty() {
					goal.X, goal.W = caret.X+shift.X, 1
				}
				if goal.H > view.H && !caret.Empty() {
					goal.Y, goal.H = caret.Y+shift.Y, 1
				}
			}
			was := up.scroll
			to := up.clampOffset(style.Point{
				X: was.X + revealAlong(style.AlignAuto, goal.X, goal.W, view.X, view.W),
				Y: was.Y + revealAlong(align, goal.Y, goal.H, view.Y, view.H),
			})
			if t.scroll(up, to) {
				moved = true
				by := style.Point{X: was.X - to.X, Y: was.Y - to.Y}
				goal, shift = goal.Add(by), shift.Add(by)
			}
		}
		if up.shown.box.clips && !ch.shown.box.absolute {
			goal = goal.Intersect(up.content)
		}
	}
	return moved
}

// revealAlong returns how far to scroll for a box at pos to be where align has it in a view.
func revealAlong(align style.Align, pos, size, view, viewSize int) int {
	atStart, atEnd := pos-view, pos+size-view-viewSize
	switch align {
	case style.Start:
		return atStart
	case style.End:
		return atEnd
	case style.Center:
		return pos + size/2 - view - viewSize/2
	}
	return max(min(atStart, atEnd), min(0, max(atStart, atEnd)))
}

// caret returns the cell of the text caret in n, or an empty box if there is none.
func (n *Node) caret() (cell style.Rect) {
	n.Walk(func(n *Node) bool {
		if at := n.attrs.CaretAt; at != nil && n.laid && cell.Empty() {
			p := n.content.Add(*at).Add(style.Point{X: -n.scroll.X, Y: -n.scroll.Y}).Point
			if n.content.Union(n.running()).Contains(p) {
				cell = style.Rect{Point: p, Size: style.Size{W: 1, H: 1}}
			}
		}
		return cell.Empty()
	})
	return cell
}

// viewFor returns the part of the content of n in which goal, something in its child ch, can be seen: what other sticky
// children leave free.
func (n *Node) viewFor(ch *Node, goal style.Rect) style.Rect {
	view := n.content
	if !n.tree.sticky {
		return view
	}
	var taken sides
	for _, other := range n.children {
		if other == ch || !other.laid || !other.shown.box.sticky {
			continue
		}
		o, r := other.stickyOffsets(view.Size), other.bounds
		if r.X < goal.Right() && r.Right() > goal.X {
			if o.sides.Has(style.Top) && r.Y <= view.Y+o.top {
				taken.top = max(taken.top, r.Bottom()-view.Y)
			}
			if o.sides.Has(style.Bottom) && r.Bottom() >= view.Bottom()-o.bottom {
				taken.bottom = max(taken.bottom, view.Bottom()-r.Y)
			}
		}
		if r.Y < goal.Bottom() && r.Bottom() > goal.Y {
			if o.sides.Has(style.Left) && r.X <= view.X+o.left {
				taken.left = max(taken.left, r.Right()-view.X)
			}
			if o.sides.Has(style.Right) && r.Right() >= view.Right()-o.right {
				taken.right = max(taken.right, view.Right()-r.X)
			}
		}
	}
	return style.Rect{
		Point: style.Point{X: view.X + taken.left, Y: view.Y + taken.top},
		Size:  style.Size{W: max(0, view.W-taken.across()), H: max(0, view.H-taken.down())},
	}
}
