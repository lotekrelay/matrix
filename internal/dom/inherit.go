package dom

import "github.com/lotekrelay/matrix/style"

// appearance is what the look of a node comes from. One is taken before a change, to tell afterwards what to repaint
// and which colors to fade from.
type appearance struct {
	style *style.Style
	state style.State
	theme *style.Theme
}

func (n *Node) appearance() appearance {
	return appearance{style: n.shown.style, state: n.State(), theme: n.inherits.theme}
}

// around returns what n inherits. A node that is not in the tree yet inherits nothing.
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

// inherit brings n and what is inside of it up to date with what is around it. The node looked like before, ahead of
// whatever has changed. It reports whether anything can be seen of that or changes the layout.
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

// restyle brings the look of n up to date with its state. It reports whether that can be seen or changes the layout.
func (n *Node) restyle(before appearance) (changed bool) {
	return n.refresh(before, false)
}

// refresh applies the cascade to n. If down is true, or if it turns out that they inherit something else, it goes on to
// the nodes inside.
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

// show makes the look that n has been given the one on the screen, and returns what that changes. Only what has to be
// painted is marked.
func (n *Node) show(before appearance) (c change) {
	prev, next := n.shown, n.look
	if prev != next {
		c = compare(prev.style, next.style)
		if n.relative && prev.box != next.box {
			c |= changesSize // The same shares of another length are other margins or another padding.
		}
		if prev.style.Display == style.DisplayNone != (next.style.Display == style.DisplayNone) {
			n.tree.focusChanged = true
		}
		n.shown = next
	}
	if c&changesSize != 0 && n.attrs.Kind != Box {
		c |= changesPaint // Its content can look different inside of the same bounds.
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

// passOn brings the direction and the alignment of the text in n up to date, and then what is inside of n if either
// has changed or down is true.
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
