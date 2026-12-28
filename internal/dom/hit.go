package dom

import (
	"cmp"
	"slices"

	"github.com/lotekrelay/matrix/style"
)

// Stacked returns the children of n in the order in which they are painted, those in front last: by their ZIndex, then
// what is sticky after the others, and then in the order of the tree. Some of them may not be [Node.Shown]. The result
// is the list of children itself if that is in this order, and otherwise it is put into buf. It must not be changed.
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

// HitTest returns the innermost node at the cell p that the mouse can hit, or nil. It goes through the layers from the
// top down and then to the root. A layer without anything there lets the mouse through, unless it traps the focus: then
// the result is the container of its portal.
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

// hit returns the innermost node in n at p. The mouse goes through n if through is true, unless its style says
// otherwise.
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
