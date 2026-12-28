package dispatch

import (
	"slices"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/style"
)

// manner is how an event is sent.
type manner uint8

const (
	urgent manner = 1 << iota // What the handlers update is expected at once, not only in the next frame.
	user                      // It comes from the user, so that what is disabled does not get it.
)

// listener is a set of listeners that is not among the props of an element.
type listener struct {
	*event.Listeners
	owner   *fiber.Fiber
	nodes   func() []*dom.Node // Whose events it hears, unless it is at the root.
	removed bool
}

// outcome is what has come of sending an event.
type outcome struct {
	ran         bool      // A handler has got it.
	stopped     bool      // One has stopped it,
	stoppedAt   *dom.Node // that of this node, or one at the root if it is nil.
	prevented   bool      // One has prevented the default,
	preventedAt *dom.Node // that of this node, or one at the root if it is nil.
}

// answered reports whether a handler in the tree has stopped the event or prevented the default.
func (o outcome) answered() bool {
	return o.stopped && o.stoppedAt != nil || o.prevented && o.preventedAt != nil
}

// AddRoot adds listeners at the root, for the component owner. The handlers in Capture get events before they go
// through the tree, and the others those that have come back up. Those added last come first. What l points at may
// change. OnMouseEnter and OnMouseLeave are not called, as they are for a single element.
func (d *Dispatcher) AddRoot(owner *fiber.Fiber, l *event.Listeners) (remove func()) {
	added := &listener{Listeners: l, owner: owner}
	d.roots = append([]*listener{added}, d.roots...)
	return func() {
		added.removed = true
		d.roots = without(d.roots, added)
	}
}

// Listen adds listeners to the nodes that the given function returns, which is called again when the tree has changed.
// They come after those from the props of a node.
func (d *Dispatcher) Listen(nodes func() []*dom.Node, l *event.Listeners) (remove func()) {
	added := &listener{Listeners: l, nodes: nodes}
	d.late = append(slices.Clip(d.late), added)
	d.stale = true
	return func() {
		added.removed = true
		d.late = without(d.late, added)
		d.stale = true
	}
}

// without returns a new list, since an event may be on its way through the old one.
func without(all []*listener, gone *listener) []*listener {
	return slices.DeleteFunc(slices.Clone(all), func(l *listener) bool { return l == gone })
}

// lateListeners returns the listeners that were added to n.
func (d *Dispatcher) lateListeners(n *dom.Node) []*listener {
	if d.stale {
		d.stale = false
		clear(d.lateOn)
		for _, l := range d.late {
			for _, n := range l.nodes() {
				if n.Released() {
					continue
				}
				if d.lateOn == nil {
					d.lateOn = make(map[*dom.Node][]*listener)
				}
				d.lateOn[n] = append(d.lateOn[n], l)
			}
		}
	}
	return d.lateOn[n]
}

func listenersOf(n *dom.Node) *event.Listeners {
	l, _ := n.Attrs().Listeners.(*event.Listeners)
	return l
}

// hears reports whether n has a handler of the kind that pick returns.
func hears[E any](d *Dispatcher, n *dom.Node, pick func(h *event.Handlers) func(*E)) bool {
	has := func(l *event.Listeners) bool { return pick(&l.Handlers) != nil || pick(&l.Capture) != nil }
	if l := listenersOf(n); l != nil && has(l) {
		return true
	}
	return slices.ContainsFunc(d.lateListeners(n), func(l *listener) bool { return has(l.Listeners) })
}

// delivery is an event on its way.
type delivery[E any] struct {
	d    *Dispatcher
	ev   *E
	p    *event.Propagation
	at   *event.Pointer // The same for an event that has a place, otherwise nil.
	pick func(h *event.Handlers) func(*E)
	how  manner
	outcome
}

// send takes ev from the root down to the node to and back up again. With nil only the listeners at the root get it.
// The event is given by itself and by the parts of it that all events have, and pick returns its handler.
func send[E any](
	d *Dispatcher, to *dom.Node, ev *E, p *event.Propagation, at *event.Pointer,
	pick func(h *event.Handlers) func(*E), how manner,
) outcome {
	w := delivery[E]{d: d, ev: ev, p: p, at: at, pick: pick, how: how}
	p.Target = hostOf(to)
	if p.TimeStamp.IsZero() {
		p.TimeStamp = d.root.Now()
	}
	// A handler may send another event, which goes on behind this one and may move the list.
	start := len(d.path)
	for n := to; n != nil; n = n.LogicalParent() {
		if d.isElement(n) {
			d.path = append(d.path, n)
		}
	}
	end := len(d.path)
	roots := d.roots
	for _, l := range roots {
		w.call(nil, l, l.Listeners, true, event.PhaseCapture)
	}
	for i := end - 1; i >= start && !p.PropagationStopped(); i-- {
		w.visit(d.path[i], true, i == start)
	}
	for i := start; i < end && !p.PropagationStopped(); i++ {
		w.visit(d.path[i], false, i == start)
	}
	for _, l := range roots {
		w.call(nil, l, l.Listeners, false, event.PhaseBubble)
	}
	clear(d.path[start:end])
	d.path = d.path[:start]
	p.CurrentTarget, p.Phase = nil, event.PhaseNone
	return w.outcome
}

// sendOnly has only the handlers of n get ev, those for both ways.
func sendOnly[E any](
	d *Dispatcher, n *dom.Node, ev *E, p *event.Propagation, at *event.Pointer,
	pick func(h *event.Handlers) func(*E), how manner,
) {
	w := delivery[E]{d: d, ev: ev, p: p, at: at, pick: pick, how: how}
	p.Target = hostOf(n)
	if p.TimeStamp.IsZero() {
		p.TimeStamp = d.root.Now()
	}
	w.visit(n, true, true)
	w.visit(n, false, true)
	p.CurrentTarget, p.Phase = nil, event.PhaseNone
}

// visit calls the handlers of n for one way.
func (w *delivery[E]) visit(n *dom.Node, capture, target bool) {
	if w.how&user != 0 && isDisabled(n) {
		return
	}
	phase := event.PhaseBubble
	switch {
	case target:
		phase = event.PhaseTarget
	case capture:
		phase = event.PhaseCapture
	}
	if l := listenersOf(n); l != nil {
		w.call(n, nil, l, capture, phase)
	}
	for _, l := range w.d.lateListeners(n) {
		w.call(n, l, l.Listeners, capture, phase)
	}
}

// call calls the handler in l, which belongs to the node n or is at the root. Unless l is among the props of n, added
// is how it has come there.
func (w *delivery[E]) call(n *dom.Node, added *listener, l *event.Listeners, capture bool, phase event.Phase) {
	if w.p.PropagationStopped() || added != nil && added.removed {
		return
	}
	h := &l.Handlers
	if capture {
		h = &l.Capture
	}
	fn := w.pick(h)
	if fn == nil {
		return
	}
	w.p.CurrentTarget, w.p.Phase = hostOf(n), phase
	if w.at != nil {
		w.at.Local = w.at.Point
		if n != nil {
			corner := n.Bounds().Point
			w.at.Local = w.at.Add(style.Point{X: -corner.X, Y: -corner.Y})
		}
	}
	owner := w.d.fiberOf(n)
	if added != nil && added.owner != nil {
		owner = added.owner
	}
	was := w.p.DefaultPrevented()
	invoke(w.d, owner, w.how, fn, w.ev)
	w.ran = true
	if !was && w.p.DefaultPrevented() {
		w.prevented, w.preventedAt = true, n
	}
	if w.p.PropagationStopped() {
		w.stopped, w.stoppedAt = true, n
	}
}

// invoke is a function of its own so that only a handler that is there costs a closure.
func invoke[E any](d *Dispatcher, owner *fiber.Fiber, how manner, fn func(*E), ev *E) {
	d.run(owner, how, func() { fn(ev) })
}

// run runs a function of the program, for owner.
func (d *Dispatcher) run(owner *fiber.Fiber, how manner, fn func()) {
	if how&urgent != 0 {
		d.root.Discrete(owner, fn)
	} else {
		d.root.Continuous(owner, fn)
	}
}

func (d *Dispatcher) sendMouse(to *dom.Node, ev *event.MouseEvent, pick func(*event.Handlers) func(*event.MouseEvent),
	how manner,
) outcome {
	return send(d, to, ev, &ev.Propagation, &ev.Pointer, pick, how|user)
}

func (d *Dispatcher) sendDrag(to *dom.Node, ev *event.DragEvent, pick func(*event.Handlers) func(*event.DragEvent),
	how manner,
) outcome {
	return send(d, to, ev, &ev.Propagation, &ev.Pointer, pick, how|user)
}

func (d *Dispatcher) sendClipboard(to *dom.Node, ev *event.ClipboardEvent,
	pick func(*event.Handlers) func(*event.ClipboardEvent),
) outcome {
	return send(d, to, ev, &ev.Propagation, nil, pick, urgent|user)
}

// The handlers of each event, for send to pick.

func onClick(h *event.Handlers) func(*event.MouseEvent)       { return h.OnClick }
func onDoubleClick(h *event.Handlers) func(*event.MouseEvent) { return h.OnDoubleClick }
func onContextMenu(h *event.Handlers) func(*event.MouseEvent) { return h.OnContextMenu }
func onMouseDown(h *event.Handlers) func(*event.MouseEvent)   { return h.OnMouseDown }
func onMouseUp(h *event.Handlers) func(*event.MouseEvent)     { return h.OnMouseUp }
func onMouseMove(h *event.Handlers) func(*event.MouseEvent)   { return h.OnMouseMove }
func onMouseEnter(h *event.Handlers) func(*event.MouseEvent)  { return h.OnMouseEnter }
func onMouseLeave(h *event.Handlers) func(*event.MouseEvent)  { return h.OnMouseLeave }
func onWheel(h *event.Handlers) func(*event.WheelEvent)       { return h.OnWheel }

func onKeyDown(h *event.Handlers) func(*event.KeyEvent) { return h.OnKeyDown }
func onKeyUp(h *event.Handlers) func(*event.KeyEvent)   { return h.OnKeyUp }

func onFocus(h *event.Handlers) func(*event.FocusEvent) { return h.OnFocus }
func onBlur(h *event.Handlers) func(*event.FocusEvent)  { return h.OnBlur }

func onCopy(h *event.Handlers) func(*event.ClipboardEvent)  { return h.OnCopy }
func onCut(h *event.Handlers) func(*event.ClipboardEvent)   { return h.OnCut }
func onPaste(h *event.Handlers) func(*event.ClipboardEvent) { return h.OnPaste }

func onDragStart(h *event.Handlers) func(*event.DragEvent) { return h.OnDragStart }
func onDragEnd(h *event.Handlers) func(*event.DragEvent)   { return h.OnDragEnd }
func onDragEnter(h *event.Handlers) func(*event.DragEvent) { return h.OnDragEnter }
func onDragOver(h *event.Handlers) func(*event.DragEvent)  { return h.OnDragOver }
func onDragLeave(h *event.Handlers) func(*event.DragEvent) { return h.OnDragLeave }
func onDrop(h *event.Handlers) func(*event.DragEvent)      { return h.OnDrop }

func onTransitionEnd(h *event.Handlers) func(*event.TransitionEvent) { return h.OnTransitionEnd }
