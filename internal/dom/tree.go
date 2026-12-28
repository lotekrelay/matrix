package dom

import (
	"cmp"
	"slices"
	"time"

	"github.com/lotekrelay/matrix/style"
)

// Tree is all that is on a screen: the nodes below the root, and above them the layers of portals.
type Tree struct {
	// Owner is whoever runs the tree, for those that only have a node to find it by.
	Owner any

	root   *Node
	layers []*Node // The containers of portals that are layers and not hidden, the topmost last.
	theme  *style.Theme

	viewport style.Size // Size of the last layout.
	inline   bool       // The last layout was one of LayoutInline.
	dirty    bool       // Something has to be laid out.

	focusChanged bool
	roomy        int    // How many nodes there are whose look depends on the room that they are offered.
	offers       bool   // There were some at the last layout.
	sticky       bool   // There has been a node that is sticky.
	portals      uint64 // How many portals there have been.
	generation   uint64 // Number of the layout.

	touched  []*Node // Nodes for Changed to go through.
	changed  []*Node
	orphans  []style.Rect
	released []*Node

	moving   []*Node // Nodes with a transition on its way.
	finished []Arrival

	met    []uint64      // Scratch space of the cascade,
	styles []style.Style // and for what it merges.
}

// Portal is where a portal shows its children. The zero Portal shows them nowhere, as long as it is not known where.
type Portal struct {
	Layer     bool  // In a layer of their own, above everything.
	Into      *Node // In a node, after its children, if Layer is false.
	ZIndex    int   // Place among the layers. Of the same ones, the later one is above.
	FocusTrap bool  // Keeps the focus inside. The mouse does not reach what is behind such a layer either.

	number uint64
}

var (
	rootStyle  = style.Style{}
	rootAttrs  = Attrs{Tag: "Root", Style: &rootStyle}
	plainTrap  = Attrs{Tag: "Portal", Style: &rootStyle, FocusTrap: true}
	plainLayer = Attrs{Tag: "Portal", Style: &rootStyle}
)

// New returns a tree with nothing in it but the root, which is under theme.
func New(theme *style.Theme) *Tree {
	t := &Tree{theme: theme, dirty: true}
	t.root = t.NewNode(&rootAttrs)
	t.root.inherit(t.root.appearance())
	return t
}

// NewNode returns a node with attrs. It is in the tree once it is among the children of a node that is.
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

// NewPortal returns the container of a portal that is declared in the node under, which can be nil for the root. It
// shows its children nowhere until [Tree.SetPortal] says where.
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

// SetPortal has the portal with the given container show its children in place.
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

// arrange puts the children of a portal where they are to be shown.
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

// dismiss takes the children of a portal out of n.
func (n *Node) dismiss(container *Node) {
	n.guests = slices.DeleteFunc(n.guests, func(g *Node) bool { return g == container })
	n.arrange()
}

// stack puts the layer of a portal among the others, or takes it out if it has none or is hidden.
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

// Release lets go of n, which is gone for good. It is no longer among the children of a node that stays.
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

// SetTheme puts the root under theme.
func (t *Tree) SetTheme(theme *style.Theme) {
	before := t.root.appearance()
	t.theme = theme
	t.root.inherit(before)
}

// Root returns the node at the top of the tree. It fills the screen and lays out what the program shows.
func (t *Tree) Root() *Node { return t.root }

// Layers returns the containers of the portals that are layers, the topmost last, without those that are hidden. The
// slice must not be changed, and is good until the next portal comes or goes.
func (t *Tree) Layers() []*Node { return t.layers }

// Walk calls visit for every node that is not hidden: those below the root, and then those of each layer. If visit
// returns false it goes no deeper from there.
func (t *Tree) Walk(visit func(n *Node) (deeper bool)) {
	t.root.Walk(visit)
	for _, layer := range t.layers {
		layer.Walk(visit)
	}
}

// Find returns the first node with the given ID that is not hidden, or nil. An empty ID finds nothing.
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

// NeedsLayout reports whether anything has changed that a layout has to deal with.
func (t *Tree) NeedsLayout() bool { return t.dirty }

// NeedsPaint reports whether anything has changed that has to be painted.
func (t *Tree) NeedsPaint() bool {
	return t.root.Paint.Pending || len(t.orphans) > 0 ||
		slices.ContainsFunc(t.layers, func(n *Node) bool { return n.Paint.Pending })
}

// Changed returns the nodes whose layout has changed since the last call, of those that have an OnLayout or are
// watched. The slice is good until the next call.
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

// TakeFocusChanged reports whether, since the last call, anything has changed that the order of the focus or what can
// have it depends on.
func (t *Tree) TakeFocusChanged() bool {
	changed := t.focusChanged
	t.focusChanged = false
	return changed
}

// TakeOrphans returns dst with the parts of the screen added that nodes were painted on which are gone or hidden now.
func (t *Tree) TakeOrphans(dst []style.Rect) []style.Rect {
	dst = append(dst, t.orphans...)
	t.orphans = t.orphans[:0]
	return dst
}

// TakeReleased returns dst with the nodes added that are gone for good and whose Paint.Data is set.
func (t *Tree) TakeReleased(dst []*Node) []*Node {
	dst = append(dst, t.released...)
	clear(t.released)
	t.released = t.released[:0]
	return dst
}

// Arrival is the end of a movement that a transition has caused.
type Arrival struct {
	Node    *Node
	Elapsed time.Duration // Time that it took.
}
