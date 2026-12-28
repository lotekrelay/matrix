package dom

import "github.com/lotekrelay/matrix/style"

// PaintState is what has to be painted of a node.
type PaintState uint8

// Paint states.
const (
	PaintClean   PaintState = iota // Nothing, unless its place has changed.
	PaintChanged                   // It looks different, so all that it covers is to be painted.
	PaintFresh                     // It has not been painted yet.
)

// Paint is what there is to know about a node for painting only what has changed. The tree sets the first four fields
// when something changes, and the painter resets them when it has dealt with that. The others belong to the painter.
type Paint struct {
	State   PaintState // What has changed about the node itself.
	Pending bool       // It, its place, or something inside of it has changed. If not, there is nothing to do in it.
	Stale   bool       // A picture of it and of what is in it is out of date. Its place does not matter to that.
	Redraw  bool       // A [Drawing] has to be drawn again, since its revision, its size or its theme has changed.

	Bounds style.Rect // The bounds that it was painted at.
	Own    style.Rect // The part of the screen that its own drawing then covered, which is empty if it draws nothing.
	Data   any        // Whatever the painter keeps about it. [Tree.TakeReleased] returns nodes that go with it.
}

// fresh returns p for a node that is not on the screen any longer.
func (p *Paint) fresh() {
	*p = Paint{State: PaintFresh, Pending: true, Stale: true, Redraw: p.Redraw, Data: p.Data}
}

// markPaint notes that n looks different.
func (n *Node) markPaint() {
	if n.Paint.State == PaintClean {
		n.Paint.State = PaintChanged
	}
	for up := n; up != nil; up = up.parent {
		up.Paint.Pending, up.Paint.Stale = true, true
	}
}

// markStale notes that n may be in another place inside of its parent, or that what is in it has scrolled. Nothing else
// is to be laid out again for that.
func (n *Node) markStale() {
	n.stale, n.Paint.Pending = true, true
	for up := n.parent; up != nil; up = up.parent {
		up.stale, up.Paint.Pending, up.Paint.Stale = true, true, true
	}
	n.tree.dirty = true
}

// markPlace notes that the parent of n has to place it anew, at the size that it has.
func (n *Node) markPlace() {
	if n.parent != nil {
		n.parent.dirty = true
	}
	n.markStale()
}

// isApart reports whether the size of n is of no concern to its parent. Of a node that is absolute only in some of the
// space that it can be offered, it is.
func (n *Node) isApart() bool { return n.shown.box.absolute && !n.roomy }

// markSize notes that n may take up another size, and so may all that is around it. If n is apart, that ends at its
// parent.
func (n *Node) markSize(apart bool) {
	n.dirty, n.measured = true, false
	if apart {
		n.markPlace()
		return
	}
	n.markStale()
	for up := n.parent; up != nil; up = up.parent {
		up.dirty, up.measured = true, false
		if up.isApart() {
			if up.parent != nil {
				up.parent.dirty = true
			}
			return
		}
	}
}

// mark notes what the content of n changes.
func (n *Node) mark(c change) {
	if c&changesPaint != 0 {
		n.markPaint()
	}
	if c&changesSize != 0 {
		n.markSize(n.isApart())
	}
}

// DrawsItself reports whether anything of n itself can be seen, apart from what is in it. A node that has just lost its
// fill can still be seen while that fades out.
func (n *Node) DrawsItself() bool {
	s := n.shown.style
	return n.isFading() || n.attrs.Kind != Box || hasMaterial(s) || s.BG != 0 || hasFrame(&s.Border) ||
		s.Shadow == style.On || s.Layer == style.On || n.attrs.CaretAt != nil
}

// drawsState reports whether the state of n shows in how it is drawn, even if no style depends on it.
func (n *Node) drawsState() bool {
	s := n.shown.style
	return n.attrs.Kind != Box || hasMaterial(s) || hasFrame(&s.Border) || n.attrs.CaretAt != nil
}

func hasMaterial(s *style.Style) bool {
	return s.Material != style.MaterialAuto && s.Material != style.Plain
}

func hasFrame(b *style.Border) bool { return b.Frame != "" && b.Frame != style.FrameNone }

// drawsOutside reports whether n has a shadow, or anything else that [Node.Extent] adds to its bounds.
func (n *Node) drawsOutside() bool {
	s := n.shown.style
	return s.Shadow == style.On || s.Pixel.Ripple == style.RippleOut
}

// sameReach reports whether shadows fall on the same cells under a and b, either of which can be nil.
func sameReach(a, b *style.Theme) bool {
	return a == b || a != nil && b != nil && a.Light == b.Light && a.Render == b.Render
}

// Extent returns the bounds of n together with the cells around them that its shadow falls on. In Text Mode that is one
// more cell on the sides away from the light, and in Pixel Mode one on every side. The lines of a text that
// [Node.Overflows] are in it as well.
func (n *Node) Extent() style.Rect { return n.shadowed().Union(n.running()) }

// shadowed returns the bounds of n with the cells that its shadow falls on.
func (n *Node) shadowed() style.Rect {
	s, r := n.shown.style, n.bounds
	if r.Empty() {
		return r
	}
	theme := n.inherits.theme
	pixels := theme != nil && theme.Render == style.PixelMode
	switch {
	case pixels && (s.Shadow == style.On || s.Pixel.Ripple == style.RippleOut):
		return style.Rect{
			Point: style.Point{X: r.X - 1, Y: r.Y - 1},
			Size:  style.Size{W: r.W + 2, H: r.H + 2},
		}
	case pixels || s.Shadow != style.On:
		return r
	}
	light := style.Top | style.Left
	if theme != nil && theme.Light != 0 {
		light = theme.Light
	}
	if !light.Has(style.Left) {
		r.X--
		r.W++
	}
	if !light.Has(style.Right) {
		r.W++
	}
	if !light.Has(style.Top) {
		r.Y--
		r.H++
	}
	if !light.Has(style.Bottom) {
		r.H++
	}
	return r
}

// forget returns out with the places of the screen that n and what is in it were painted at, and has them painted anew
// when they are back.
func (n *Node) forget(out []style.Rect) []style.Rect {
	if !n.Paint.Own.Empty() {
		out = append(out, n.Paint.Own)
	}
	n.Paint.fresh()
	return out
}
