package dispatch

import (
	"slices"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/fiber"
	"github.com/lotekrelay/matrix/style"
)

// manner controls dispatch priority and disabled-node filtering.
type manner uint8

const (
	urgent manner = 1 << iota // Dispatch handlers with discrete (urgent) priority instead of continuous.
	user                      // Skip disabled nodes during tree propagation.
)

// listener represents an externally registered listener set (root-level or via Listen).
type listener struct {
	*event.Listeners
	owner   *fiber.Fiber
	nodes   func() []*dom.Node // Target node resolver for non-root listeners; nil for root listeners.
	removed bool
}

// outcome summarizes the result of dispatching an event.
type outcome struct {
	ran         bool      // True if at least one handler ran.
	stopped     bool      // True if a handler called StopPropagation.
	stoppedAt   *dom.Node // Node that stopped propagation, or nil if stopped by a root listener.
	prevented   bool      // True if a handler called PreventDefault.
	preventedAt *dom.Node // Node that first called PreventDefault, or nil if called by a root listener.
}

// answered reports whether a tree node handler stopped propagation or prevented default.
func (o outcome) answered() bool {
	return o.stopped && o.stoppedAt != nil || o.prevented && o.preventedAt != nil
}

// AddRoot registers root-level event listeners owned by owner and returns a removal function.
// Capture handlers run before tree propagation and bubble handlers run afterward,
// in LIFO registration order. Callers may mutate *l after registration.
// OnMouseEnter and OnMouseLeave do not fire on root listeners.
func (d *Dispatcher) AddRoot(owner *fiber.Fiber, l *event.Listeners) (remove func()) {
	added := &listener{Listeners: l, owner: owner}
	d.roots = append([]*listener{added}, d.roots...)
	return func() {
		added.removed = true
		d.roots = without(d.roots, added)
	}
}

// Listen attaches l to the nodes returned by nodes and returns a removal function.
// The nodes callback is re-evaluated after tree commits. Attached listeners run after each node's own prop listeners.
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

// without returns a copy of all excluding gone so in-flight dispatches iterate safely.
func without(all []*listener, gone *listener) []*listener {
	return slices.DeleteFunc(slices.Clone(all), func(l *listener) bool { return l == gone })
}

// lateListeners returns dynamic listeners attached to n, rebuilding the index when stale.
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

// hears reports whether n has a prop or attached handler matching pick.
func hears[E any](d *Dispatcher, n *dom.Node, pick func(h *event.Handlers) func(*E)) bool {
	has := func(l *event.Listeners) bool { return pick(&l.Handlers) != nil || pick(&l.Capture) != nil }
	if l := listenersOf(n); l != nil && has(l) {
		return true
	}
	return slices.ContainsFunc(d.lateListeners(n), func(l *listener) bool { return has(l.Listeners) })
}

// delivery holds state for a single in-flight event dispatch.
type delivery[E any] struct {
	d    *Dispatcher
	ev   *E
	p    *event.Propagation
	at   *event.Pointer // Pointer fields to update with local coordinates, or nil.
	pick func(h *event.Handlers) func(*E)
	how  manner
	outcome
}

// send dispatches ev through root capture, tree capture to target to, tree bubble,
// and root bubble phases. If to is nil, only root listeners run.
func send[E any](
	d *Dispatcher, to *dom.Node, ev *E, p *event.Propagation, at *event.Pointer,
	pick func(h *event.Handlers) func(*E), how manner,
) outcome {
	w := delivery[E]{d: d, ev: ev, p: p, at: at, pick: pick, how: how}
	p.Target = hostOf(to)
	if p.TimeStamp.IsZero() {
		p.TimeStamp = d.root.Now()
	}
	// Re-entrant dispatches append to d.path and may reallocate it, so track our slice range by index.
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

// sendOnly dispatches ev directly to n's capture and bubble handlers without tree propagation.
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

// call invokes the handler selected by w.pick from l for node n (or root if n is nil).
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

// invoke is split out so closure allocation happens only when a handler is present.
func invoke[E any](d *Dispatcher, owner *fiber.Fiber, how manner, fn func(*E), ev *E) {
	d.run(owner, how, func() { fn(ev) })
}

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

// Handler selectors passed to send.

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
