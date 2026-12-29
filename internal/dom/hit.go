package dom

import (
	"cmp"
	"slices"

	"github.com/lotekrelay/matrix/style"
)

// Stacked returns n's children in back-to-front paint order: sorted by ZIndex,
// with sticky nodes after non-sticky ones, preserving tree order on ties.
// The returned slice may include nodes for which [Node.Shown] is false.
// If n's children are already ordered, Stacked returns the underlying slice directly;
// otherwise it writes into buf. Callers must not modify the returned slice.
func (n *Node) Stacked(buf []*Node) []*Node {
	inOrder := true
	for i := 1; i < len(n.children) && inOrder; i++ {
		inOrder = compareStacking(n.children[i-1], n.children[i]) <= 0
	}
	if inOrder {
		return n.children
	}
	buf = append(buf[:0], n.children...)
	slices.SortStableFunc(buf, compareStacking)
	return buf
}

func compareStacking(a, b *Node) int {
	return cmp.Or(
		cmp.Compare(a.shown.style.ZIndex, b.shown.style.ZIndex),
		compareBool(a.shown.box.sticky, b.shown.box.sticky),
	)
}

// HitTest returns the deepest pointer-hittable node at cell p, or nil.
// It searches portal layers from top to bottom before checking the root.
// If a portal layer misses p but has FocusTrap enabled, HitTest returns the portal container.
func (t *Tree) HitTest(p style.Point) *Node {
	for _, layer := range slices.Backward(t.layers) {
		if hit := layer.hit(p, false); hit != nil {
			return hit
		}
		if layer.portal.FocusTrap && layer.laid {
			return layer
		}
	}
	return t.root.hit(p, false)
}

// hit returns the deepest hittable node in n's subtree at p.
// When through is true, pointer events pass through unless overridden by PointerEvents.
func (n *Node) hit(p style.Point, through bool) *Node {
	if !n.laid {
		return nil
	}
	inside := n.visible.Contains(p) || n.slot.clip.Contains(p) && n.running().Contains(p)
	if !inside && !n.overflows {
		return nil
	}
	switch n.shown.style.PointerEvents {
	case style.PointerNone:
		through = true
	case style.PointerHit:
		through = false
	}
	if len(n.children) > 0 {
		var few [16]*Node
		for _, ch := range slices.Backward(n.Stacked(few[:0])) {
			if hit := ch.hit(p, through); hit != nil {
				return hit
			}
		}
	}
	if !inside || through || n.portal != nil {
		return nil
	}
	return n
}
