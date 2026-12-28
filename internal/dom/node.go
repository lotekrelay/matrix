package dom

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/style"
)

// Node is an element on the screen, or the container of a portal.
type Node struct {
	// Paint is what the painter keeps about the node. The tree marks in it what has to be painted again.
	Paint Paint

	tree  *Tree
	attrs *Attrs
	shell any // What NewShell has made of it.

	parent   *Node   // In the layout.
	children []*Node // In the layout: own, and those of the portals in guests.
	own      []*Node // The children that SetChildren was given.
	guests   []*Node // Portals that show their children in here.

	logical *Node   // Around it in the tree of elements.
	portals []*Node // Portals that are declared in here.
	portal  *Portal // Where it shows its children, if it is the container of a portal.

	hidden   bool
	released bool
	states   style.State // Those that the runtime has set.
	inherits inherited

	base     *style.Style
	rules    []rule
	looks    []*look
	lastLook uint32
	look     *look      // The look that sizes are tried out with.
	room     style.Size // The room that look is for.
	shown    *look      // The look on the screen.
	fits     style.Size // The room that shown is for.
	relative bool       // Its margins or its padding depend on the room.
	roomy    bool       // Its look depends on the room.

	dirty bool // It has to be laid out again.
	stale bool // It, or something in it, has another place or scroll offset, or has to be laid out again.
	placement

	want   style.Point // The offset to scroll to, which may be further than it goes.
	scroll style.Point // The offset that it is scrolled to.

	measures
	text   textState
	motion *motion

	watched  bool
	changed  bool    // It is in the list that Tree.Changed returns.
	reported *Layout // The layout that Tree.Changed last returned it with.
}

// placement is what the last layout has found out about a node.
type placement struct {
	laid  bool // It has a place.
	slot  slot
	rel   style.Rect // The box of the slot, counted from the origin of the node.
	given style.Size // Most that its box could have had.

	bounds  style.Rect
	content style.Rect
	visible style.Rect
	stuck   style.Point // How far it is moved from its place because it is sticky.

	flow      style.Size // Extent of what is inside, without what sticks out of that.
	full      style.Size // Extent of what can be scrolled to.
	run       style.Size // Extent of its text, if that goes on outside of the content box, and zero otherwise.
	overflows bool       // Something in it paints outside of its bounds.
	truncated bool
	clipped   bool // It clipped its children, so that they stuck to it.
}

// inherited is what a node takes from the one around it.
type inherited struct {
	theme     *style.Theme
	disabled  bool
	direction style.TextDirection
	align     style.Align
}

// Layout is the place and size of a node in cells of the terminal. Its fields are those of the type in package element.
type Layout struct {
	Bounds    style.Rect  // The node with border and padding.
	Content   style.Rect  // The space inside border and padding.
	Visible   style.Rect  // The part of Bounds that nothing around the node cuts off.
	Scroll    style.Point // How far the content is scrolled.
	ScrollMax style.Point // How far it can be scrolled.
	Truncated bool        // Text in it is cut short.
}

// Attrs returns the attributes of the last render. The container of a portal has none but its FocusTrap.
func (n *Node) Attrs() *Attrs { return n.attrs }

// Kind returns what n is.
func (n *Node) Kind() Kind { return n.attrs.Kind }

// Parent returns the node that n is laid out in, or nil for the root, for a layer, and for what is not on the screen.
func (n *Node) Parent() *Node { return n.parent }

// LogicalParent returns the node around n in the tree of elements, which is what events and themes follow. For the
// children of a portal that is its container, and for the container the node that the portal is declared in.
func (n *Node) LogicalParent() *Node { return n.logical }

// Children returns the nodes that are laid out in n, in the order of the tree. The slice must not be changed.
func (n *Node) Children() []*Node { return n.children }

// Portals returns the containers of the portals that are declared directly in n. The slice must not be changed.
func (n *Node) Portals() []*Node { return n.portals }

// Portal returns where n shows its children if it is the container of a portal, and nil otherwise.
func (n *Node) Portal() *Portal { return n.portal }

// Hidden reports whether n itself is hidden.
func (n *Node) Hidden() bool { return n.hidden }

// Released reports whether n is gone for good.
func (n *Node) Released() bool { return n.released }

// Shown reports whether n takes part in the layout: neither it nor anything around it is hidden, not displayed, or
// still without a place.
func (n *Node) Shown() bool { return n.laid }

// State returns the states that n is in: those of its props, those of the runtime, and [style.Disabled] if anything
// around it is.
func (n *Node) State() style.State {
	return n.attrs.state() | n.states | style.Disabled.If(n.inherits.disabled)
}

// Style returns the styles that apply to n, laid over each other. They must not be changed.
func (n *Node) Style() *style.Style { return n.shown.style }

// Theme returns the theme that n is under.
func (n *Node) Theme() *style.Theme { return n.inherits.theme }

// Bounds returns the box of n with border and padding.
func (n *Node) Bounds() style.Rect { return n.bounds }

// Content returns the box of n inside border and padding.
func (n *Node) Content() style.Rect { return n.content }

// Visible returns the part of the bounds that nothing around n cuts off.
func (n *Node) Visible() style.Rect { return n.visible }

// Clip returns what everything around n leaves of the screen. What n draws outside of its bounds, such as its shadow,
// and what is in it stays inside of that.
func (n *Node) Clip() style.Rect { return n.slot.clip }

// Overflows reports whether something in n paints outside of its bounds. Of a text it means that the lines go on past
// its content box, as far as [Node.Clip] lets them, because something around it scrolls to them. The lines of any other
// text are cut off at that box.
func (n *Node) Overflows() bool { return n.overflows }

// Clips reports whether n cuts off what does not fit into it.
func (n *Node) Clips() bool { return n.shown.box.clips }

// Layout returns the place and size of n, which are zero while it has none.
func (n *Node) Layout() Layout {
	return Layout{
		Bounds: n.bounds, Content: n.content, Visible: n.visible,
		Scroll: n.scroll, ScrollMax: n.scrollMax(), Truncated: n.truncated,
	}
}

func (n *Node) scrollMax() style.Point {
	if !n.laid || !n.shown.box.scrolls {
		return style.Point{}
	}
	return style.Point{X: max(0, n.full.W-n.content.W), Y: max(0, n.full.H-n.content.H)}
}

// Contains reports whether o is n or inside of it in the layout.
func (n *Node) Contains(o *Node) bool {
	for ; o != nil; o = o.parent {
		if o == n {
			return true
		}
	}
	return false
}

// TextContent returns the text in n. Texts in different rows are lines, and those beside each other are words.
func (n *Node) TextContent() string {
	var sb strings.Builder
	var last *Node
	n.Walk(func(n *Node) bool {
		if n.attrs.Kind != Text || len(n.attrs.Text) == 0 {
			return true
		}
		if last != nil {
			if n.laid && last.laid && n.bounds.Y < last.bounds.Bottom() && last.bounds.Y < n.bounds.Bottom() {
				sb.WriteByte(' ')
			} else {
				sb.WriteByte('\n')
			}
		}
		for i := range n.attrs.Text {
			sb.WriteString(n.attrs.Text[i].Text)
		}
		last = n
		return true
	})
	return sb.String()
}

// Walk calls visit for n and all that is laid out in it, parents first, but not for what is hidden. If visit returns
// false it goes no deeper from there.
func (n *Node) Walk(visit func(n *Node) (deeper bool)) {
	if n.hidden || !visit(n) {
		return
	}
	for _, ch := range n.children {
		ch.Walk(visit)
	}
}

// Update gives n the attributes of a later render. It reports whether that can be seen or changes the layout.
func (n *Node) Update(next *Attrs) (changed bool) {
	prev := n.attrs
	if prev == next {
		return false
	}
	t := n.tree
	before := n.appearance()
	n.attrs = next
	if prev.ID != next.ID || prev.Focusable != next.Focusable || prev.FocusTrap != next.FocusTrap ||
		prev.TabIndex != next.TabIndex {
		t.focusChanged = true
	}
	if prev.OnLayout == nil && next.OnLayout != nil {
		n.reported = nil
		n.report()
	}

	var c change
	switch next.Kind {
	case Text:
		c = n.updateText(prev.Text)
	case Drawing:
		c = n.updatePicture(prev.Drawing)
	}
	if !samePoint(prev.CaretAt, next.CaretAt) {
		c |= changesPaint
	}
	if next.Scroll != nil && *next.Scroll != n.want {
		n.scrollTo(*next.Scroll)
		changed = true
	}
	if prev.Style != next.Style && !sameStyle(prev.Style, next.Style) {
		was := n.roomy
		n.setBase(next.Style)
		if was || n.roomy {
			// What applies now may be the same, and still be something else in the room that a layout tries out.
			n.markSize(false)
			changed = true
		}
	}
	n.mark(c)
	return n.inherit(before) || c != 0 || changed
}

func (n *Node) updatePicture(prev *Picture) (c change) {
	next := n.attrs.Drawing
	if prev == next {
		return 0
	}
	if prev == nil || next == nil {
		n.Paint.Redraw = true
		return changesSize | changesPaint
	}
	if prev.Revision != next.Revision || prev.Fit != next.Fit || prev.Detail != next.Detail ||
		(prev.Cells == nil) != (next.Cells == nil) || (prev.Pixels == nil) != (next.Pixels == nil) {
		n.Paint.Redraw = true
		c |= changesPaint
	}
	if prev.Size != next.Size || (prev.Image == nil) != (next.Image == nil) {
		c |= changesSize
	}
	return c
}

// SetState puts n into states, or takes it out of them. Only those from [style.Hovered] to [style.Dragged] count, since
// the others are for the props. It reports whether that can be seen or changes the layout.
func (n *Node) SetState(states style.State, on bool) (changed bool) {
	next := n.states &^ states
	if on {
		next = n.states | states&runtimeStates
	}
	if next == n.states {
		return false
	}
	before := n.appearance()
	n.states = next
	return n.restyle(before)
}

// SetHidden hides n, or shows it again. While it is hidden it keeps its attributes and its children, but takes no
// space, draws nothing and gets no input.
func (n *Node) SetHidden(hidden bool) {
	if n.hidden == hidden {
		return
	}
	n.hidden = hidden
	n.tree.focusChanged = true
	switch {
	case n.portal != nil:
		n.tree.arrange(n)
	default:
		n.markSize(n.isApart())
	}
}

// SetChildren makes children, in this order, all that is directly in n in the tree of elements. The container of a
// portal shows them where the portal says. The slice is not kept.
func (n *Node) SetChildren(children []*Node) (changed bool) {
	if slices.Equal(n.own, children) {
		return false
	}
	for _, ch := range n.own {
		if ch.logical == n {
			ch.logical = nil
		}
	}
	for _, ch := range children {
		ch.logical = n
	}
	n.own = append(n.own[:0:0], children...)
	n.tree.focusChanged = true
	if n.portal != nil {
		n.tree.arrange(n)
	} else {
		n.arrange()
	}
	if n.inherits.theme != nil {
		for _, ch := range n.own {
			ch.inherit(ch.appearance())
		}
	}
	return true
}

// arrange puts together what is laid out in n: its own children and those of the portals that show them here.
func (n *Node) arrange() {
	next := n.own
	if len(n.guests) > 0 {
		next = slices.Clone(n.own)
		for _, guest := range n.guests {
			if !guest.hidden {
				next = append(next, guest.own...)
			}
		}
	}
	prev := n.children
	if slices.Equal(prev, next) {
		n.children = next
		return
	}
	reordered := isReordered(prev, next, n)
	for _, ch := range prev {
		if ch.parent == n {
			ch.parent = nil
		}
	}
	for _, ch := range next {
		if ch.parent != nil {
			ch.parent.leave(ch)
		}
		ch.parent = n
	}
	for _, ch := range prev {
		if ch.parent != n {
			n.tree.collapse(ch)
		}
	}
	n.children = next
	if reordered {
		n.markPaint()
	}
	n.markSize(false)
}

// leave takes ch, which goes to another parent, out of the layout of n.
func (n *Node) leave(ch *Node) {
	n.children = slices.DeleteFunc(slices.Clone(n.children), func(c *Node) bool { return c == ch })
	n.tree.collapse(ch)
	n.markSize(false)
}

// isReordered reports whether the children of parent that are both in prev and in next change their order.
func isReordered(prev, next []*Node, parent *Node) bool {
	at := 0
	for _, ch := range next {
		if ch.parent != parent {
			continue
		}
		for at < len(prev) && prev[at] != ch {
			at++
		}
		if at == len(prev) {
			return true
		}
		at++
	}
	return false
}

// Watch has [Tree.Changed] report n whenever its layout is another one, as Attrs.OnLayout does, or stops that.
func (n *Node) Watch(on bool) {
	if n.watched == on {
		return
	}
	n.watched = on
	if on {
		n.reported = nil
		n.report()
	}
}

// report puts n into the list that [Tree.Changed] goes through, if anyone wants to know about its layout.
func (n *Node) report() {
	if (n.watched || n.attrs.OnLayout != nil) && !n.changed && !n.released {
		n.changed = true
		n.tree.touched = append(n.tree.touched, n)
	}
}
