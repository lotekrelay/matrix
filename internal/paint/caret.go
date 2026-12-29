package paint

import (
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/screen"
	"github.com/lotekrelay/matrix/style"
)

// caretOf computes the terminal caret for n. It returns a hidden caret if n is
// hidden, disabled, lacks a caret position, or is occluded by a later element.
func (b *brush) caretOf(t *dom.Tree, n *dom.Node, o *Options) (caret screen.Caret) {
	if n == nil || !n.Shown() || n.Attrs().CaretAt == nil || n.State().Has(style.Disabled) {
		return caret
	}
	scroll := n.Layout().Scroll
	at := n.Content().Add(*n.Attrs().CaretAt).Add(style.Point{X: -scroll.X, Y: -scroll.Y}).Point
	inside := n.Content().Intersect(n.Clip()).Contains(at) || runsOver(n, at, true)
	if !inside || b.isCovered(t, n, at, o) {
		return caret
	}
	look := n.Style().Caret
	return screen.Caret{
		Visible: true, At: at, Shape: look.Shape, Blink: look.Blink == style.On,
		Color: inCell(b.ink(look.Color, isDark(n.Theme()))),
	}
}

// isCovered reports whether any overlay, later sibling, or higher layer draws at p.
func (b *brush) isCovered(t *dom.Tree, n *dom.Node, p style.Point, o *Options) bool {
	for i := range o.Overlays {
		if o.Overlays[i].Bounds.Contains(p) {
			return true
		}
	}
	if len(b.orders) == 0 {
		b.orders = append(b.orders, nil)
	}
	top := n
	for up := n.Parent(); up != nil; top, up = up, up.Parent() {
		behind := true
		children := up.Stacked(b.orders[0])
		if &children[0] != &up.Children()[0] {
			b.orders[0] = children
		}
		for _, ch := range children {
			if ch == top {
				behind = false
			} else if !behind && b.drawsAt(ch, p) {
				return true
			}
		}
	}
	above := top == t.Root()
	for _, layer := range t.Layers() {
		if above && b.drawsAt(layer, p) {
			return true
		}
		above = above || layer == top
	}
	return false
}

// drawsAt reports whether n or any descendant draws non-shadow content at p.
func (b *brush) drawsAt(n *dom.Node, p style.Point) bool {
	if !n.Shown() {
		return false
	}
	inside := n.Visible().Contains(p)
	if !inside && !n.Overflows() {
		return false
	}
	if inside {
		st := n.Style()
		switch {
		case n.Kind() != dom.Box, hasMaterial(st), st.BG != style.NoColor && opacity(st.BG) > 0:
			return true
		case st.Border.Frame != "" && st.Border.Frame != style.FrameNone:
			r := b.rimOf(&st.Border)
			if r.at(n.Bounds(), p.X, p.Y) != 0 {
				return true
			}
		}
	}
	if n.Style().Material == style.Skeleton {
		return false // Skeleton surfaces suppress child rendering.
	}
	if runsOver(n, p, false) {
		return true
	}
	for _, ch := range n.Children() {
		if b.drawsAt(ch, p) {
			return true
		}
	}
	return false
}
