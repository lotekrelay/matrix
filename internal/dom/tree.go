package dom

import (
	"cmp"
	"slices"
	"time"

	"github.com/lotekrelay/matrix/style"
)

// Tree manages the root layout tree and overlay portal layers for a screen.
type Tree struct {
	// Owner holds an opaque reference to the tree's controller for callers that
	// only have a [Node].
	Owner any

	root   *Node
	layers []*Node // Visible layer portal containers ordered bottom to top.
	theme  *style.Theme

	viewport style.Size // Viewport size from the last layout.
	inline   bool       // Last layout used LayoutInline.
	dirty    bool       // Tree needs layout.

	focusChanged bool
	roomy        int    // Count of nodes with container-size-dependent styles.
	offers       bool   // Whether roomy > 0 during the last layout.
	sticky       bool   // Whether any sticky node has been styled in this tree.
	portals      uint64 // Monotonic counter for portal creation order.
	generation   uint64 // Incremented on each layout or ContentHeight pass.

	touched  []*Node // Candidate nodes queued for Changed.
	changed  []*Node
	orphans  []style.Rect
	released []*Node

	moving   []*Node // Nodes with active transitions.
	finished []Arrival

	met    []uint64      // Scratch buffer for matched cascade rules.
	styles []style.Style // Scratch buffer for merged cascade styles.
}

// Portal configures where a portal container renders its children.
// The zero Portal renders children nowhere until configured via [Tree.SetPortal].
type Portal struct {
	Layer     bool  // Render in an overlay layer above the main tree.
	Into      *Node // Render appended inside this node when Layer is false.
	ZIndex    int   // Layer stacking order; ties break by creation order (later on top).
	FocusTrap bool  // Trap keyboard focus inside and block pointer hits to lower layers.

	number uint64
}

var (
	rootStyle  = style.Style{}
	rootAttrs  = Attrs{Tag: "Root", Style: &rootStyle}
	plainTrap  = Attrs{Tag: "Portal", Style: &rootStyle, FocusTrap: true}
	plainLayer = Attrs{Tag: "Portal", Style: &rootStyle}
)

// New returns a new [Tree] containing only a root node styled under theme.
func New(theme *style.Theme) *Tree {
	t := &Tree{theme: theme, dirty: true}
	t.root = t.NewNode(&rootAttrs)
	t.root.inherit(t.root.appearance())
	return t
}

// NewNode creates a detached [Node] with attrs. It enters layout when attached as a child of a mounted node.
func (t *Tree) NewNode(attrs *Attrs) *Node {
	n := &Node{tree: t, attrs: attrs, dirty: true}
	n.want = attrs.StartScroll
	if attrs.Scroll != nil {
		n.want = *attrs.Scroll
	}
	n.Paint.fresh()
	n.Paint.Redraw = attrs.Kind == Drawing
	n.setBase(attrs.Style)
	n.look = n.cascade(style.Size{})
	n.shown = n.look
	if attrs.OnLayout != nil {
		n.report()
	}
	return n
}

// NewPortal creates a portal container declared under the given logical parent
// (or the root if under is nil). Its children are not rendered until configured
// with [Tree.SetPortal].
func (t *Tree) NewPortal(under *Node) *Node {
	if under == nil {
		under = t.root
	}
	n := t.NewNode(&plainLayer)
	t.portals++
	n.portal = &Portal{number: t.portals}
	n.logical = under
	under.portals = append(slices.Clone(under.portals), n)
	n.inherit(n.appearance())
	return n
}

// SetPortal sets place as the target where portal container renders its children.
func (t *Tree) SetPortal(container *Node, place Portal) {
	place.number = container.portal.number
	if place.Layer {
		place.Into = nil
	}
	if *container.portal == place {
		return
	}
	prev := *container.portal
	*container.portal = place
	container.attrs = &plainLayer
	if place.FocusTrap {
		container.attrs = &plainTrap
	}
	if prev.Into != nil && prev.Into != place.Into {
		prev.Into.dismiss(container)
	}
	t.focusChanged = true
	t.arrange(container)
}

// arrange attaches or detaches a portal container's children at its configured target.
func (t *Tree) arrange(container *Node) {
	place := container.portal
	if place.Layer && !container.released {
		container.arrange()
	} else if len(container.children) > 0 {
		for _, ch := range container.children {
			if ch.parent == container {
				ch.parent = nil
				t.collapse(ch)
			}
		}
		container.children = nil
	}
	t.stack(container)
	if place.Into != nil && !place.Into.released && !container.released {
		if !slices.Contains(place.Into.guests, container) {
			place.Into.guests = append(place.Into.guests, container)
		}
		place.Into.arrange()
	}
}

// dismiss removes container from n's portal guests and rebuilds n's layout children.
func (n *Node) dismiss(container *Node) {
	n.guests = slices.DeleteFunc(n.guests, func(g *Node) bool { return g == container })
	n.arrange()
}

// stack inserts or updates container in t.layers by ZIndex and creation order, or removes it if not a visible layer.
func (t *Tree) stack(container *Node) {
	at := slices.Index(t.layers, container)
	if at >= 0 {
		t.layers = slices.Delete(t.layers, at, at+1)
	}
	if !container.portal.Layer || container.hidden || container.released {
		t.collapse(container)
		return
	}
	t.layers = append(t.layers, container)
	slices.SortStableFunc(t.layers, func(a, b *Node) int {
		return cmp.Or(cmp.Compare(a.portal.ZIndex, b.portal.ZIndex), cmp.Compare(a.portal.number, b.portal.number))
	})
	if now := slices.Index(t.layers, container); at >= 0 && now != at {
		container.markPaint()
	}
	container.markStale()
}

// Release permanently disposes of n after it has been detached from any retained parent.
func (t *Tree) Release(n *Node) {
	if n.released {
		return
	}
	n.released = true
	if n.portal != nil {
		into := n.portal.Into
		t.arrange(n)
		if into != nil && !into.released {
			into.dismiss(n)
		}
		if under := n.logical; under != nil && !under.released {
			under.portals = slices.DeleteFunc(slices.Clone(under.portals), func(p *Node) bool { return p == n })
		}
	} else if n.parent != nil && n.laid {
		t.collapse(n)
	}
	for _, guest := range n.guests {
		guest.portal.Into = nil
	}
	n.halt()
	if n.roomy {
		n.roomy = false
		t.roomy--
	}
	if n.Paint.Data != nil {
		t.released = append(t.released, n)
	}
	t.focusChanged = true
}

// SetTheme sets the tree's root theme and propagates inherited changes.
func (t *Tree) SetTheme(theme *style.Theme) {
	before := t.root.appearance()
	t.theme = theme
	t.root.inherit(before)
}

// Root returns the root node of the tree.
func (t *Tree) Root() *Node { return t.root }

// Layers returns visible layer portal containers ordered from bottom to top.
// Callers must not modify the slice, which remains valid until portals change.
func (t *Tree) Layers() []*Node { return t.layers }

// Walk visits every visible node in the root tree followed by each layer in
// pre-order. Returning false from visit skips that node's children.
func (t *Tree) Walk(visit func(n *Node) (deeper bool)) {
	t.root.Walk(visit)
	for _, layer := range t.layers {
		layer.Walk(visit)
	}
}

// Find returns the first visible node with the given ID, or nil if none matches or id is empty.
func (t *Tree) Find(id string) (found *Node) {
	if id == "" {
		return nil
	}
	t.Walk(func(n *Node) bool {
		if found == nil && n.attrs.ID == id {
			found = n
		}
		return found == nil
	})
	return found
}

// NeedsLayout reports whether the tree has pending layout changes.
func (t *Tree) NeedsLayout() bool { return t.dirty }

// NeedsPaint reports whether the tree has pending paint changes.
func (t *Tree) NeedsPaint() bool {
	return t.root.Paint.Pending || len(t.orphans) > 0 ||
		slices.ContainsFunc(t.layers, func(n *Node) bool { return n.Paint.Pending })
}

// Changed returns watched nodes and nodes with OnLayout callbacks whose
// [Layout] changed since the previous call. The returned slice is valid until
// the next call to Changed.
func (t *Tree) Changed() []*Node {
	clear(t.changed)
	t.changed = t.changed[:0]
	for i, n := range t.touched {
		t.touched[i] = nil
		n.changed = false
		if n.released || !n.watched && n.attrs.OnLayout == nil {
			continue
		}
		if !n.laid && n.reported == nil {
			continue
		}
		now := n.Layout()
		if n.reported == nil {
			n.reported = new(Layout)
		} else if *n.reported == now {
			continue
		}
		*n.reported = now
		t.changed = append(t.changed, n)
	}
	t.touched = t.touched[:0]
	return t.changed
}

// TakeFocusChanged reports whether focusability or focus order changed since
// the previous call and resets the flag.
func (t *Tree) TakeFocusChanged() bool {
	changed := t.focusChanged
	t.focusChanged = false
	return changed
}

// TakeOrphans appends screen rects previously occupied by hidden or removed nodes to dst and clears the queue.
func (t *Tree) TakeOrphans(dst []style.Rect) []style.Rect {
	dst = append(dst, t.orphans...)
	t.orphans = t.orphans[:0]
	return dst
}

// TakeReleased appends released nodes that hold non-nil Paint.Data to dst and clears the queue.
func (t *Tree) TakeReleased(dst []*Node) []*Node {
	dst = append(dst, t.released...)
	clear(t.released)
	t.released = t.released[:0]
	return dst
}

// Arrival records a completed transition reported by [Tree.Finished].
type Arrival struct {
	Node    *Node
	Elapsed time.Duration // Total duration of the transition.
}
