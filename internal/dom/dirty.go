package dom

import "github.com/lotekrelay/matrix/style"

// PaintState describes whether a [Node] needs to be repainted.
type PaintState uint8

// PaintState values.
const (
	PaintClean   PaintState = iota // Node appearance is unchanged unless moved.
	PaintChanged                   // Node appearance changed and its area must be repainted.
	PaintFresh                     // Node has not been painted yet.
)

// Paint tracks per-node dirty state and cached paint geometry for incremental rendering.
// The tree updates the first four fields on mutation and the painter clears them after
// painting. The remaining fields are owned by the painter.
type Paint struct {
	State   PaintState // Dirty state of this node's own rendering.
	Pending bool       // True if this node, its position, or a descendant changed.
	Stale   bool       // True if a cached rendering of this subtree is out of date.
	Redraw  bool       // True if a [Drawing] node must re-render due to a revision, size, or theme change.

	Bounds style.Rect // Bounds at which the node was last painted.
	Own    style.Rect // Screen region last covered by this node's own drawing, or empty.
	Data   any        // Opaque painter state; freed nodes are returned by [Tree.TakeReleased].
}

// fresh resets p to unpainted state while preserving Redraw and painter Data.
func (p *Paint) fresh() {
	*p = Paint{State: PaintFresh, Pending: true, Stale: true, Redraw: p.Redraw, Data: p.Data}
}

// markPaint marks n for repaint and propagates Pending and Stale up to the root.
func (n *Node) markPaint() {
	if n.Paint.State == PaintClean {
		n.Paint.State = PaintChanged
	}
	for up := n; up != nil; up = up.parent {
		up.Paint.Pending, up.Paint.Stale = true, true
	}
}

// markStale marks n and its ancestors for repositioning or scroll updates without invalidating sizes.
func (n *Node) markStale() {
	n.stale, n.Paint.Pending = true, true
	for up := n.parent; up != nil; up = up.parent {
		up.stale, up.Paint.Pending, up.Paint.Stale = true, true, true
	}
	n.tree.dirty = true
}

// markPlace marks n's parent dirty so n is repositioned without recomputing sizes.
func (n *Node) markPlace() {
	if n.parent != nil {
		n.parent.dirty = true
	}
	n.markStale()
}

// isApart reports whether n's size cannot affect its parent's layout.
// Nodes that are only conditionally absolute (roomy) still affect their parent.
func (n *Node) isApart() bool { return n.shown.box.absolute && !n.roomy }

// markSize invalidates measurements and layout for n and its ancestors.
// If apart is true, invalidation stops at n's parent.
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

// mark applies paint and size invalidations from c to n.
func (n *Node) mark(c change) {
	if c&changesPaint != 0 {
		n.markPaint()
	}
	if c&changesSize != 0 {
		n.markSize(n.isApart())
	}
}

// DrawsItself reports whether n renders visible output itself, excluding children.
// It remains true while a removed background fill is still fading out.
func (n *Node) DrawsItself() bool {
	s := n.shown.style
	return n.isFading() || n.attrs.Kind != Box || hasMaterial(s) || s.BG != 0 || hasFrame(&s.Border) ||
		s.Shadow == style.On || s.Layer == style.On || n.attrs.CaretAt != nil
}

// drawsState reports whether n's rendering can depend on its state even without conditional style rules.
func (n *Node) drawsState() bool {
	s := n.shown.style
	return n.attrs.Kind != Box || hasMaterial(s) || hasFrame(&s.Border) || n.attrs.CaretAt != nil
}

func hasMaterial(s *style.Style) bool {
	return s.Material != style.MaterialAuto && s.Material != style.Plain
}

func hasFrame(b *style.Border) bool { return b.Frame != "" && b.Frame != style.FrameNone }

// drawsOutside reports whether n paints outside its bounds (for example, a shadow or outward ripple).
func (n *Node) drawsOutside() bool {
	s := n.shown.style
	return s.Shadow == style.On || s.Pixel.Ripple == style.RippleOut
}

// sameReach reports whether themes a and b produce the same shadow extent; either may be nil.
func sameReach(a, b *style.Theme) bool {
	return a == b || a != nil && b != nil && a.Light == b.Light && a.Render == b.Render
}

// Extent returns n's bounds expanded to include its shadow and any overflowing text lines
// (see [Node.Overflows]). Shadows extend by one cell away from the light in Text Mode and
// by one cell on all sides in Pixel Mode.
func (n *Node) Extent() style.Rect { return n.shadowed().Union(n.running()) }

// shadowed returns n's bounds expanded to cover its shadow or outward ripple.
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

// forget appends n's last painted region to out and resets n.Paint so it repaints if shown again.
func (n *Node) forget(out []style.Rect) []style.Rect {
	if !n.Paint.Own.Empty() {
		out = append(out, n.Paint.Own)
	}
	n.Paint.fresh()
	return out
}
