package dispatch

import (
	"strings"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// drag is something that is being dragged.
type drag struct {
	source []*dom.Node // The node with the Drag prop and what is around it.
	data   any
	last   event.Pointer // Where it is.
	over   *dom.Node     // What it is over.
	taken  bool          // It can be dropped there,
	taker  *dom.Node     // since this node, which is in style.DropTarget, or a listener at the root has said so.
}

// event returns an event for the drag at its last place.
func (g *drag) event(related *dom.Node) *event.DragEvent {
	ev := &event.DragEvent{Pointer: g.last, Data: g.data}
	ev.RelatedTarget = hostOf(related)
	return ev
}

// startDrag starts to drag what is pressed, unless a handler prevents it.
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

// dragOver takes what is dragged to the node hit, or to nothing.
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

// drop lets go of what is dragged over the node hit.
func (d *Dispatcher) drop(hit *dom.Node, at *event.MouseEvent) {
	g := d.drag
	if hit != g.over || at.Point != g.last.Point {
		// The terminal has not reported the last move.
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

// cancelDrag ends a drag without a drop, and reports whether there was one.
func (d *Dispatcher) cancelDrag() bool {
	if d.drag == nil {
		return false
	}
	d.endDrag(d.drag, nil)
	return true
}

// endDrag ends g, which was dropped on target if that is not nil. What it is over otherwise is told that it leaves.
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

// settleDrag forgets the nodes that are gone. What is dragged goes on without its source, which may have moved to
// another list already.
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

// Files deals with files that were dropped from outside of the terminal: at a cell, or if at is nil on the node with
// the focus. If there is no handler for OnDrop, it pastes text, which is how the terminal has put it, or if that is
// empty the paths. It reports whether there is a handler.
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

// Paste deals with text that was pasted. It is for the node with the focus, or without one for the only node on the
// screen that has an OnPaste.
func (d *Dispatcher) Paste(ev *event.ClipboardEvent) {
	d.noteInput()
	to := receiver(d, onPaste)
	if d.sendClipboard(to, ev, onPaste).answered() && to != nil && to == d.active {
		d.showFocus()
	}
}

// Copy tells the handlers around n that text is about to be copied. It returns the text to put on the clipboard, and
// false if that was prevented.
func (d *Dispatcher) Copy(n *dom.Node, text string) (final string, ok bool) {
	return d.take(n, text, onCopy)
}

// Cut is [Dispatcher.Copy] for text that is about to be cut. If it was prevented, the text should stay.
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

// receiver returns the node with the focus. If there is none, it returns the only node in sight with a handler of the
// kind that pick returns, or nil if there are several, since then nobody knows which one is meant.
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

// Arrived sends OnTransitionEnd for the nodes that the last step of the animations has brought to where they were
// going.
func (d *Dispatcher) Arrived(arrivals []dom.Arrival) {
	for _, a := range arrivals {
		if !a.Node.Released() {
			ev := &event.TransitionEvent{Elapsed: a.Elapsed}
			send(d, a.Node, ev, &ev.Propagation, nil, onTransitionEnd, 0)
		}
	}
}
