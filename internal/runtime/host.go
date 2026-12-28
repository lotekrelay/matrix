package runtime

import (
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/internal/runtime/handle"
)

// host puts on the screen what the fibers ask for. An instance is a [*dom.Node].
type host struct {
	root    *Root
	fibers  map[*dom.Node]*fiber.Fiber
	portals []*portal    // In the order in which they came.
	inside  *fiber.Fiber // The innermost of what the root puts around the tree of the program.
	scratch []*dom.Node
}

// portal is a portal with the place that its props ask for.
type portal struct {
	node  *dom.Node
	props element.PortalProps
}

func newHost(r *Root) *host { return &host{root: r, fibers: make(map[*dom.Node]*fiber.Fiber)} }

// FiberOf returns the element that has put n in the tree, or nil if n is gone. It belongs to the goroutine of r.
func (r *Root) FiberOf(n *dom.Node) *fiber.Fiber { return r.host.fibers[n] }

func (h *host) Create(f *fiber.Fiber, el *fiber.Elem) any {
	n := h.root.tree.NewNode(el.Props.(*dom.Attrs))
	h.fibers[n] = f
	return n
}

func (h *host) Update(instance any, _, next *fiber.Elem) (changed bool) {
	return instance.(*dom.Node).Update(next.Props.(*dom.Attrs))
}

func (h *host) CreatePortal(f *fiber.Fiber, props any) any {
	under, _ := f.HostParent().(*dom.Node)
	n := h.root.tree.NewPortal(under)
	h.fibers[n] = f
	p := &portal{node: n, props: props.(element.PortalProps)}
	h.portals = append(h.portals, p)
	h.place(p)
	return n
}

func (h *host) UpdatePortal(instance, props any) {
	for _, p := range h.portals {
		if p.node == instance {
			p.props = props.(element.PortalProps)
			h.place(p)
		}
	}
}

// place has the tree show a portal where its props say, if that is on the screen by now.
func (h *host) place(p *portal) {
	place := dom.Portal{Layer: p.props.Into == nil, ZIndex: p.props.ZIndex, FocusTrap: p.props.FocusTrap}
	if !place.Layer {
		if into := handle.NodeOf(p.props.Into.Current); into != nil && !into.Released() {
			place.Into = into
		}
	}
	h.root.tree.SetPortal(p.node, place)
}

// placePortals finds the places of the portals again. A ref can hold something else after every commit.
func (h *host) placePortals() {
	for _, p := range h.portals {
		if p.props.Into != nil {
			h.place(p)
		}
	}
}

func (h *host) SetChildren(parent any, children []any) {
	n := h.root.tree.Root()
	if parent != nil {
		n = parent.(*dom.Node)
	}
	for _, ch := range children {
		h.scratch = append(h.scratch, ch.(*dom.Node))
	}
	n.SetChildren(h.scratch)
	clear(h.scratch)
	h.scratch = h.scratch[:0]
}

func (h *host) SetHidden(instance any, hidden bool) { instance.(*dom.Node).SetHidden(hidden) }

func (h *host) Release(instance any) {
	n := instance.(*dom.Node)
	if n.Portal() != nil {
		for i, p := range h.portals {
			if p.node == n {
				h.portals = append(h.portals[:i:i], h.portals[i+1:]...)
				break
			}
		}
	}
	h.root.tree.Release(n)
	delete(h.fibers, n)
}

func (h *host) Layout() {
	h.root.layout()
	h.root.unsettled = true
}

func (h *host) BeforeViews(v *fiber.Views) { h.root.views.before(v) }

func (h *host) AfterViews(v *fiber.Views) { h.root.views.after(h.root, v) }
