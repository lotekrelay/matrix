package dispatch

import (
	"strings"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// drag tracks an in-progress pointer drag operation.
type drag struct {
	source []*dom.Node // Dragged node followed by its logical ancestors.
	data   any
	last   event.Pointer
	over   *dom.Node // Current node under the pointer.
	taken  bool      // True when OnDragOver prevented default to accept a drop.
	taker  *dom.Node // Node whose OnDragOver accepted the drop (styled with style.DropTarget), or nil for a root listener.
}

func (g *drag) event(related *dom.Node) *event.DragEvent {
	ev := &event.DragEvent{Pointer: g.last, Data: g.data}
	ev.RelatedTarget = hostOf(related)
	return ev
}

// startDrag initiates a drag from p unless OnDragStart prevents default.
func (d *Dispatcher) startDrag(p *press) {
	source := p.source
	p.source = nil
	if source[0].Released() || source[0].Attrs().Drag == nil || isDisabled(source[0]) {
		return
	}
	g := &drag{source: source, data: source[0].Attrs().Drag, last: pointerAt(p.cell, p.button)}
	g.last.Mod = p.mod
	start := g.event(nil)
	d.sendDrag(source[0], start, onDragStart, urgent)
	if start.DefaultPrevented() || d.pressOf(p.button) < 0 {
		return
	}
	d.drag, p.drags = g, true
	d.letGo(p)
	if !source[0].Released() {
		d.setState(source[0], style.Dragged, true)
	}
}

// dragOver updates the active drag's hover target and dispatches enter, leave, and over events.
func (d *Dispatcher) dragOver(hit *dom.Node, at *event.MouseEvent) {
	g := d.drag
	g.last = pointerAt(at.Point, at.Button)
	g.last.Mod, g.last.TimeStamp = at.Mod, at.TimeStamp
	if from := g.over; hit != from {
		g.over = hit
		if from != nil && !from.Released() {
			d.sendDrag(from, g.event(hit), onDragLeave, urgent)
		}
		if hit != nil && !hit.Released() {
			d.sendDrag(hit, g.event(from), onDragEnter, urgent)
		}
	}
	if d.drag != g || hit != nil && hit.Released() {
		return
	}
	over := g.event(g.source[0])
	out := d.sendDrag(hit, over, onDragOver, 0)
	if d.drag == g {
		g.taken = over.DefaultPrevented()
		d.setTaker(g, out.preventedAt)
	}
}

func (d *Dispatcher) setTaker(g *drag, n *dom.Node) {
	if g.taker == n {
		return
	}
	if g.taker != nil {
		d.setState(g.taker, style.DropTarget, false)
	}
	g.taker = n
	if n != nil {
		d.setState(n, style.DropTarget, true)
	}
}

// drop finishes the active drag over hit, firing OnDrop if the target accepted it.
func (d *Dispatcher) drop(hit *dom.Node, at *event.MouseEvent) {
	g := d.drag
	if hit != g.over || at.Point != g.last.Point {
		// Synthesize a final dragOver if the terminal skipped the last move event.
		if d.dragOver(hit, at); d.drag != g {
			return
		}
	}
	var target *dom.Node
	if g.taken && (g.over == nil || !g.over.Released()) {
		target = g.over
		d.sendDrag(target, g.event(g.source[0]), onDrop, urgent)
		g.over = nil
	}
	d.endDrag(g, target)
}

// cancelDrag aborts any active drag without dropping and reports whether a drag was active.
func (d *Dispatcher) cancelDrag() bool {
	if d.drag == nil {
		return false
	}
	d.endDrag(d.drag, nil)
	return true
}

// endDrag cleans up drag state, firing OnDragLeave when canceled and OnDragEnd on the surviving source.
func (d *Dispatcher) endDrag(g *drag, target *dom.Node) {
	if d.drag != g {
		return
	}
	d.drag = nil
	d.setTaker(g, nil)
	d.setState(g.source[0], style.Dragged, false)
	if g.over != nil && !g.over.Released() {
		d.sendDrag(g.over, g.event(nil), onDragLeave, urgent)
	}
	if source := surviving(g.source); source != nil {
		d.sendDrag(source, g.event(target), onDragEnd, urgent)
	}
}

// settleDrag clears released nodes from the active drag. The drag continues even if
// its source node unmounted (for example, after moving to another list).
func (d *Dispatcher) settleDrag() {
	g := d.drag
	if g == nil {
		return
	}
	if g.over != nil && g.over.Released() {
		g.over, g.taken = nil, false
		d.setTaker(g, nil)
	}
	if g.taker != nil && g.taker.Released() {
		g.taken = false
		d.setTaker(g, nil)
	}
	if g.source[0].Released() {
		d.setState(g.source[0], style.Dragged, false)
	}
}

// Files dispatches files dropped from outside the terminal at cell at, or on the
// focused node (or sole OnDrop target) when at is nil. If no OnDrop handler runs,
// it dispatches text via [Dispatcher.Paste] (or the space-joined file paths if
// text is empty). It reports whether an OnDrop handler ran.
func (d *Dispatcher) Files(files []event.File, at *style.Point, text string) (handled bool) {
	d.noteInput()
	var to *dom.Node
	ev := &event.DragEvent{Files: files}
	if at != nil {
		ev.Point = *at
		to = d.hit(*at)
	} else if to = receiver(d, onDrop); to != nil {
		ev.Point = middle(to)
	}
	if d.sendDrag(to, ev, onDrop, urgent).ran {
		return true
	}
	if text == "" {
		paths := make([]string, len(files))
		for i, f := range files {
			paths[i] = f.Path
		}
		text = strings.Join(paths, " ")
	}
	d.Paste(&event.ClipboardEvent{Text: text})
	return false
}

// Paste dispatches a paste event to the focused node, or to the sole visible
// node with an OnPaste handler when no node is focused.
func (d *Dispatcher) Paste(ev *event.ClipboardEvent) {
	d.noteInput()
	to := receiver(d, onPaste)
	if d.sendClipboard(to, ev, onPaste).answered() && to != nil && to == d.active {
		d.showFocus()
	}
}

// Copy dispatches an OnCopy event on n with the proposed text.
// It returns the resulting text and false if a handler prevented the copy.
func (d *Dispatcher) Copy(n *dom.Node, text string) (final string, ok bool) {
	return d.take(n, text, onCopy)
}

// Cut dispatches an OnCut event on n with the proposed text.
// It returns the resulting text and false if a handler prevented the cut.
func (d *Dispatcher) Cut(n *dom.Node, text string) (final string, ok bool) {
	return d.take(n, text, onCut)
}

func (d *Dispatcher) take(
	n *dom.Node, text string, pick func(*event.Handlers) func(*event.ClipboardEvent),
) (final string, ok bool) {
	ev := &event.ClipboardEvent{Text: text}
	d.sendClipboard(n, ev, pick)
	return ev.Text, !ev.DefaultPrevented()
}

// receiver returns the focused node, or the unique visible enabled node listening
// for pick when nothing is focused. It returns nil if multiple candidates match.
func receiver[E any](d *Dispatcher, pick func(h *event.Handlers) func(*E)) (only *dom.Node) {
	if d.active != nil {
		return d.active
	}
	d.look()
	several := false
	visit := func(n *dom.Node) bool {
		if d.trap != nil && !inTrap(d.trap, n) || n.Visible().Empty() || isDisabled(n) || !hears(d, n, pick) {
			return true
		}
		several = several || only != nil
		only = n
		return !several
	}
	if d.trap != nil {
		d.tree.Walk(visit)
	} else {
		d.tree.Root().Walk(visit)
	}
	if several {
		return nil
	}
	return only
}

// Arrived dispatches OnTransitionEnd for each live node whose transition completed.
func (d *Dispatcher) Arrived(arrivals []dom.Arrival) {
	for _, a := range arrivals {
		if !a.Node.Released() {
			ev := &event.TransitionEvent{Elapsed: a.Elapsed}
			send(d, a.Node, ev, &ev.Propagation, nil, onTransitionEnd, 0)
		}
	}
}
