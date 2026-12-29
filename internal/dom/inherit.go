package dom

import "github.com/lotekrelay/matrix/style"

// appearance snapshots a node's visual inputs before a mutation to detect repaint needs
// and compute starting colors for transitions.
type appearance struct {
	style *style.Style
	state style.State
	theme *style.Theme
}

func (n *Node) appearance() appearance {
	return appearance{style: n.shown.style, state: n.State(), theme: n.inherits.theme}
}

// around returns the inherited values from n's logical parent, or the zero value if detached.
func (n *Node) around() inherited {
	switch {
	case n == n.tree.root:
		return inherited{theme: n.tree.theme, direction: style.DirLTR, align: style.Start}
	case n.logical == nil && n.portal != nil:
		return n.tree.root.inherits
	case n.logical == nil:
		return inherited{}
	}
	return n.logical.inherits
}

// inherit updates inherited theme and disabled state for n and its subtree, comparing
// against before. It reports whether any visual or layout change occurred.
func (n *Node) inherit(before appearance) (changed bool) {
	around := n.around()
	theme := around.theme
	if own := n.attrs.Theme; own != nil {
		theme = own
	}
	if was := n.inherits.theme; was != nil && theme != nil && *was == *theme {
		theme = was
	}
	disabled := around.disabled || n.attrs.Disabled()
	down := theme != n.inherits.theme || disabled != n.inherits.disabled
	if disabled != n.inherits.disabled {
		n.tree.focusChanged = true
	}
	n.inherits.theme, n.inherits.disabled = theme, disabled
	return n.refresh(before, down)
}

// restyle recomputes n's resolved style against before and reports whether appearance or layout changed.
func (n *Node) restyle(before appearance) (changed bool) {
	return n.refresh(before, false)
}

// refresh re-evaluates n's style cascade and invalidates layout or paint as needed.
// It recurses into children when down is true or inherited text properties change.
func (n *Node) refresh(before appearance, down bool) (changed bool) {
	n.room = n.fits
	n.look = n.cascade(n.room)
	apart := n.isApart() && n.look.box.absolute
	c := n.show(before)
	switch {
	case c&changesSize != 0:
		n.markSize(apart)
	case c&changesPlace != 0:
		n.markPlace()
	case c&changesReach != 0:
		n.markStale()
	}
	return n.passOn(down) || c != 0
}

// show commits n.look to n.shown, marks paint invalidations, and returns the resulting change flags.
func (n *Node) show(before appearance) (c change) {
	prev, next := n.shown, n.look
	if prev != next {
		c = compare(prev.style, next.style)
		if n.relative && prev.box != next.box {
			c |= changesSize // Relative margins or padding resolve differently at a new parent size.
		}
		if prev.style.Display == style.DisplayNone != (next.style.Display == style.DisplayNone) {
			n.tree.focusChanged = true
		}
		n.shown = next
	}
	if c&changesSize != 0 && n.attrs.Kind != Box {
		c |= changesPaint // Non-box content may redraw differently even if outer bounds match.
	}
	state, theme := n.State(), n.inherits.theme
	if state != before.state && n.drawsState() || theme != before.theme {
		c |= changesPaint
	}
	if theme != before.theme && n.attrs.Kind == Drawing {
		n.Paint.Redraw = true
	}
	if theme != before.theme && n.drawsOutside() && !sameReach(before.theme, theme) {
		c |= changesReach
	}
	if prev != next || state != before.state || theme != before.theme {
		c |= n.fade(before)
	}
	if c&changesPaint != 0 {
		n.markPaint()
	}
	return c
}

// passOn updates inherited text direction and alignment on n, then propagates changes
// to logical children and portals if either changed or down is true.
func (n *Node) passOn(down bool) (changed bool) {
	around := n.around()
	direction, align := around.direction, around.align
	if n.portal != nil {
		align = style.Start
	}
	if own := n.shown.style.TextDirection; own != style.DirInherit {
		direction = own
	}
	switch own := n.shown.style.TextAlign; own {
	case style.AlignAuto:
	case style.Center, style.End:
		align = own
	default:
		align = style.Start
	}
	if direction != n.inherits.direction || align != n.inherits.align {
		n.inherits.direction, n.inherits.align = direction, align
		down = true
		if n.attrs.Kind == Text {
			n.markPaint()
			changed = true
		}
	}
	if !down || n.inherits.theme == nil {
		return changed
	}
	for _, ch := range n.own {
		changed = ch.inherit(ch.appearance()) || changed
	}
	for _, p := range n.portals {
		changed = p.inherit(p.appearance()) || changed
	}
	return changed
}
