package dom

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/style"
)

// Node represents an element in the DOM tree or a portal container.
type Node struct {
	// Paint holds painter-owned state and dirty flags updated by the tree.
	Paint Paint

	tree  *Tree
	attrs *Attrs
	shell any // Public handle returned by NewShell.

	parent   *Node   // Layout parent.
	children []*Node // Layout children: own children followed by children of guests.
	own      []*Node // Direct children set via SetChildren.
	guests   []*Node // Portal containers projecting their children into this node.

	logical *Node   // Logical parent in the element tree.
	portals []*Node // Portal containers declared directly under this node.
	portal  *Portal // Portal target, non-nil only for portal containers.

	hidden   bool
	released bool
	states   style.State // Runtime-controlled states.
	inherits inherited

	base     *style.Style
	rules    []rule
	looks    []*look
	lastLook uint32
	look     *look      // Candidate resolved style used during measurement.
	room     style.Size // Container size used to resolve look.
	shown    *look      // Committed resolved style used for layout and painting.
	fits     style.Size // Container size used to resolve shown.
	relative bool       // Margins or padding depend on container size.
	roomy    bool       // Resolved style depends on container size.

	dirty bool // Requires full re-layout.
	stale bool // Subtree has a moved, scrolled, or dirty descendant.
	placement

	want   style.Point // Requested unclamped scroll offset.
	scroll style.Point // Clamped active scroll offset.

	measures
	text   textState
	motion *motion

	watched  bool
	changed  bool    // Queued in tree.touched for Tree.Changed.
	reported *Layout // Last layout reported by Tree.Changed.
}

// placement holds the geometry computed during the most recent layout pass.
type placement struct {
	laid  bool // Node participated in the last layout.
	slot  slot
	rel   style.Rect // Slot box relative to the node's parent origin.
	given style.Size // Maximum size the node's box could have occupied.

	bounds  style.Rect
	content style.Rect
	visible style.Rect
	stuck   style.Point // Offset applied by sticky positioning.

	flow      style.Size // Laid-out extent of in-flow children, excluding overflow.
	full      style.Size // Total scrollable extent, including in-flow overflow.
	run       style.Size // Unclipped overflowing text extent, or zero if none.
	overflows bool       // Node or a descendant paints outside bounds.
	truncated bool
	clipped   bool // Node clipped children on the previous layout (hosting sticky descendants).
}

// inherited holds properties cascaded from a node's logical parent.
type inherited struct {
	theme     *style.Theme
	disabled  bool
	direction style.TextDirection
	align     style.Align
}

// Layout describes a node's geometry and scroll state in terminal cells.
// Its fields match the Layout type in package element.
type Layout struct {
	Bounds    style.Rect  // Outer box including border and padding.
	Content   style.Rect  // Inner box excluding border and padding.
	Visible   style.Rect  // Intersection of Bounds with ancestor clip rects.
	Scroll    style.Point // Current scroll offset.
	ScrollMax style.Point // Maximum scroll offset.
	Truncated bool        // Whether text in the node or its children is truncated.
}

// Attrs returns the attributes from the most recent render. Portal containers only set FocusTrap.
func (n *Node) Attrs() *Attrs { return n.attrs }

// Kind returns n's node kind.
func (n *Node) Kind() Kind { return n.attrs.Kind }

// Parent returns n's layout parent, or nil for the root, layer containers, and unmounted nodes.
func (n *Node) Parent() *Node { return n.parent }

// LogicalParent returns n's parent in the element tree, which governs event
// bubbling and theme inheritance. For portal children this is the portal
// container; for a portal container it is the node where the portal is declared.
func (n *Node) LogicalParent() *Node { return n.logical }

// Children returns the nodes laid out inside n in tree order. Callers must not modify the returned slice.
func (n *Node) Children() []*Node { return n.children }

// Portals returns the portal containers declared directly under n. Callers must not modify the returned slice.
func (n *Node) Portals() []*Node { return n.portals }

// Portal returns the portal target if n is a portal container, or nil otherwise.
func (n *Node) Portal() *Portal { return n.portal }

// Hidden reports whether n is hidden.
func (n *Node) Hidden() bool { return n.hidden }

// Released reports whether n has been permanently released.
func (n *Node) Released() bool { return n.released }

// Shown reports whether n currently participates in layout.
func (n *Node) Shown() bool { return n.laid }

// State returns n's combined state from its attributes, runtime states, and inherited [style.Disabled].
func (n *Node) State() style.State {
	return n.attrs.state() | n.states | style.Disabled.If(n.inherits.disabled)
}

// Style returns n's resolved style. Callers must not modify the returned value.
func (n *Node) Style() *style.Style { return n.shown.style }

// Theme returns the active theme for n.
func (n *Node) Theme() *style.Theme { return n.inherits.theme }

// Bounds returns n's outer box including border and padding.
func (n *Node) Bounds() style.Rect { return n.bounds }

// Content returns n's inner box excluding border and padding.
func (n *Node) Content() style.Rect { return n.content }

// Visible returns the portion of n's bounds not clipped by ancestors.
func (n *Node) Visible() style.Rect { return n.visible }

// Clip returns the ancestor clip rect constraining n and any out-of-bounds drawing such as shadows.
func (n *Node) Clip() style.Rect { return n.slot.clip }

// Overflows reports whether n or a descendant paints outside n's bounds. For
// text nodes, this indicates lines extend past the content box up to [Node.Clip]
// inside a scrollable ancestor; other text is clipped to its content box.
func (n *Node) Overflows() bool { return n.overflows }

// Clips reports whether n clips its overflowing content.
func (n *Node) Clips() bool { return n.shown.box.clips }

// Layout returns n's computed layout, or the zero value if n is not laid out.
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

// Contains reports whether o is n or a layout descendant of n.
func (n *Node) Contains(o *Node) bool {
	for ; o != nil; o = o.parent {
		if o == n {
			return true
		}
	}
	return false
}

// TextContent concatenates visible text under n, joining text on overlapping
// rows with spaces and separate rows with newlines.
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

// Walk visits n and its layout descendants in pre-order, skipping hidden
// subtrees. Returning false from visit skips that node's children.
func (n *Node) Walk(visit func(n *Node) (deeper bool)) {
	if n.hidden || !visit(n) {
		return
	}
	for _, ch := range n.children {
		ch.Walk(visit)
	}
}

// Update applies attributes from a new render and reports whether the change affects painting or layout.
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
			// The current resolved style may match, yet differ for another offered container size during layout.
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

// SetState enables or disables runtime states on n. Only runtime states
// ([style.Hovered] through [style.Dragged]) are affected; prop-driven states
// are ignored. It reports whether the change affects painting or layout.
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

// SetHidden hides or shows n. Hidden nodes retain their attributes and children
// but take no space, do not paint, and receive no input.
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

// SetChildren replaces n's direct children in the element tree in the given
// order. Portal containers project their children to the portal's target. The slice is copied.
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

// arrange rebuilds n's layout children from its own children and active portal guests.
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

// leave detaches ch from n's layout children when ch moves to another parent.
func (n *Node) leave(ch *Node) {
	n.children = slices.DeleteFunc(slices.Clone(n.children), func(c *Node) bool { return c == ch })
	n.tree.collapse(ch)
	n.markSize(false)
}

// isReordered reports whether children retained from prev to next changed relative order.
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

// Watch enables or disables layout change reporting for n in [Tree.Changed], matching Attrs.OnLayout.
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

// report queues n for [Tree.Changed] if it is watched or has an OnLayout callback.
func (n *Node) report() {
	if (n.watched || n.attrs.OnLayout != nil) && !n.changed && !n.released {
		n.changed = true
		n.tree.touched = append(n.tree.touched, n)
	}
}
