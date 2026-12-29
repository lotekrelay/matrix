package dispatch

import (
	"slices"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

const (
	// waitingKept is how many nodes that have asked for the focus behind a trap are remembered.
	waitingKept = 8

	// maxFocusMoves is how often handlers may answer a move of the focus with another one.
	maxFocusMoves = 100
)

// focus is which node has the focus, and what is to become of it.
type focus struct {
	active   *dom.Node
	around   []*dom.Node // The active node and those around it, which are in style.FocusWithin.
	visible  bool        // The focus is to be seen, as opposed to one that the mouse has placed.
	keyboard bool        // The user last pressed a key and not a button of the mouse.

	order
	outdated  bool   // The order is that of an earlier tree.
	unsettled bool   // The focus has not been checked against the order yet.
	vacant    bool   // Nothing has the focus because nothing could, and not because it was taken away.
	placed    uint64 // How often something has asked to place the focus.

	asks    []*dom.Node // Nodes that ask for the focus as they mount, the most pressing last.
	wish    *dom.Node   // Node that the focus was asked for while a trap or a commit was in the way.
	waiting []*dom.Node // Nodes whose turn may come when the last trap closes, the newest last.
	traps   []trapped
	restore *dom.Node   // Where the focus is to return to, as the trap around it has gone.
	line    []*dom.Node // What came before the active node in the last order that had it.

	moves   []focusMove // Moves that handlers have still to be told about.
	telling bool

	reveal bool // The active node is to be scrolled into view.
	anchor anchor
}

// trapped is a trap that has taken the focus.
type trapped struct {
	trap   *dom.Node // Nil once it has gone under a newer one, whose target may be in it.
	target *dom.Node // What had the focus before.
}

type focusMove struct{ from, to *dom.Node }

func (f *focus) init() {
	f.visible, f.keyboard, f.vacant, f.outdated = true, true, true, true
}

// Active returns the node that has the focus, or nil.
func (d *Dispatcher) Active() *dom.Node { return d.active }

// Focus moves the focus to n, and reports whether it has it. If a trap keeps it away, or a commit is under way, n gets
// the focus when that is over, unless something else has done so by then.
func (d *Dispatcher) Focus(n *dom.Node) bool {
	if n == nil || n.Released() {
		return false
	}
	d.placed++
	if !d.look() {
		d.wish, d.unsettled = n, true
		return false
	}
	if !canFocus(n) {
		return d.active == n
	}
	if !d.reachable(n) {
		d.wish, d.unsettled = n, true
		return false
	}
	// A node under the mouse must not move away from it.
	d.place(n, d.keyboard, d.keyboard || !d.isHovered(n))
	d.tellFocus()
	return d.active == n
}

// FocusIn moves the focus to the first node in nodes that can have it, or with last to the last one, and reports
// whether there is one.
func (d *Dispatcher) FocusIn(nodes []*dom.Node, last bool) bool {
	d.look()
	var able []*dom.Node
	for _, n := range nodes {
		n.Walk(func(n *dom.Node) bool {
			if canFocus(n) {
				able = append(able, n)
			}
			return true
		})
	}
	if last {
		slices.Reverse(able)
	}
	if i := slices.IndexFunc(able, d.reachable); i >= 0 {
		return d.Focus(able[i])
	}
	return len(able) > 0 && d.Focus(able[0])
}

// Blur takes the focus away from n, if it has it.
func (d *Dispatcher) Blur(n *dom.Node) {
	if n == nil || n != d.active {
		return
	}
	d.placed++
	d.activate(nil, d.visible)
	d.tellFocus()
}

// BlurIn takes the focus away from whatever has it in nodes.
func (d *Dispatcher) BlurIn(nodes []*dom.Node) {
	if slices.ContainsFunc(nodes, func(n *dom.Node) bool { return n.Contains(d.active) || within(n, d.active) }) {
		d.Blur(d.active)
	}
}

// look brings the order up to date, and reports whether that was possible. It is not in the middle of a commit, when
// the tree has changed but is not laid out yet.
func (d *Dispatcher) look() bool {
	d.outdated = d.tree.TakeFocusChanged() || d.outdated
	if !d.outdated {
		return true
	}
	if d.tree.NeedsLayout() {
		return false
	}
	d.outdated, d.unsettled = false, true
	d.survey()
	d.followTraps()
	return true
}

// followTraps notes which traps have opened and closed, before the focus moves. A trap that hands over to another, such
// as a palette that opens a dialog, leaves it the place to return to.
func (d *Dispatcher) followTraps() {
	if d.trap == nil {
		if len(d.traps) > 0 {
			d.restore = d.traps[0].target
			d.traps = nil
		}
		return
	}
	for i := range d.traps {
		if t := &d.traps[i]; t.trap != nil && !holds(t.trap) {
			t.trap = nil
		}
	}
	at := slices.IndexFunc(d.traps, func(t trapped) bool { return t.trap == d.trap })
	switch {
	case at < 0:
		d.traps = append(d.traps, trapped{trap: d.trap, target: d.active})
	case at+1 < len(d.traps):
		d.restore = d.traps[at+1].target
		d.traps = slices.Delete(d.traps, at+1, len(d.traps))
	}
}

// holds reports whether trap still keeps the focus inside.
func holds(trap *dom.Node) bool {
	if trap.Released() || !trap.Attrs().FocusTrap || trap.Hidden() {
		return false
	}
	if p := trap.Portal(); p != nil && !p.Layer {
		return p.Into != nil && p.Into.Shown()
	}
	return trap.Shown()
}

// place gives the focus to n because something has asked for that, which is the end of all that was to become of it.
func (d *Dispatcher) place(n *dom.Node, visible, reveal bool) {
	d.placed++
	d.waiting = nil
	d.activate(n, visible)
	d.reveal = d.reveal || reveal
}

// activate makes n, which may be nil, the active node.
func (d *Dispatcher) activate(n *dom.Node, visible bool) {
	d.asks, d.wish, d.restore, d.line = nil, nil, nil, nil
	d.vacant, d.visible = false, visible
	if n == d.active {
		d.showActive()
		return
	}
	prev, was := d.active, d.around
	d.active, d.around = n, ancestry(n)
	d.reveal = false
	if prev != nil {
		d.setState(prev, style.Focused|style.FocusVisible|style.Editing, false)
	}
	for _, up := range was {
		if !slices.Contains(d.around, up) {
			d.setState(up, style.FocusWithin, false)
		}
	}
	for _, up := range d.around {
		d.setState(up, style.FocusWithin, true)
	}
	d.showActive()
	d.endKey()
	d.tooltip.hushFocus = false
	d.settleTooltip()
	d.moves = append(d.moves, focusMove{prev, n})
	if d.config.FocusChanged != nil {
		d.config.FocusChanged()
	}
}

// showActive brings the states of the active node up to date.
func (d *Dispatcher) showActive() {
	if d.active == nil {
		return
	}
	d.setState(d.active, style.Focused, true)
	d.setState(d.active, style.FocusVisible, d.visible)
	d.setState(d.active, style.Editing, d.active.Attrs().CaretAt != nil && !isDisabled(d.active))
}

// showFocus has the focus show after the user has used the keyboard on the active node, even if the mouse has put it
// there.
func (d *Dispatcher) showFocus() {
	if d.active != nil {
		d.visible, d.reveal = true, true
		d.showActive()
	}
}

// tellFocus sends the events for the moves of the focus. Moves that handlers make in answer to one come after it.
func (d *Dispatcher) tellFocus() {
	if d.telling {
		return
	}
	d.telling = true
	for i := 0; i < len(d.moves); i++ {
		if i == maxFocusMoves {
			panic("matrix: OnFocus and OnBlur keep moving the focus")
		}
		m := d.moves[i]
		d.sendFocus(m.from, m.to, onBlur)
		d.sendFocus(m.to, m.from, onFocus)
	}
	clear(d.moves)
	d.moves, d.telling = d.moves[:0], false
}

// sendFocus sends an event to the node to, unless that is gone.
func (d *Dispatcher) sendFocus(to, related *dom.Node, pick func(*event.Handlers) func(*event.FocusEvent)) {
	if to == nil || to.Released() {
		return
	}
	ev := new(event.FocusEvent)
	ev.RelatedTarget = hostOf(related)
	send(d, to, ev, &ev.Propagation, nil, pick, urgent)
}

// repairFocus finds another node for the focus if the active one cannot have it any longer, and gives it to those that
// have asked for it.
func (d *Dispatcher) repairFocus() {
	if d.look() && d.unsettled {
		d.unsettled = false
		d.settleFocus()
	}
	d.showActive()
	d.tellFocus()
}

func (d *Dispatcher) settleFocus() {
	asks, restore := d.asks, d.restore
	if d.wish != nil {
		asks = append(asks, d.wish)
	}
	d.asks, d.wish, d.restore = nil, nil, nil

	if n := d.newestOf(asks); n != nil {
		d.place(n, d.keyboard, true)
		return
	}
	if d.trap != nil {
		// What mounts under a dialog cannot take the focus from it, but may get it when that closes.
		for _, n := range asks {
			d.waiting = append(slices.DeleteFunc(d.waiting, func(w *dom.Node) bool { return w == n }), n)
		}
		d.waiting = d.waiting[max(0, len(d.waiting)-waitingKept):]
	}
	if d.reachable(restore) {
		d.waiting = nil
		d.moveTo(restore)
		return
	}
	if d.trap == nil {
		waiting := d.waiting
		d.waiting = nil
		if n := d.newestOf(waiting); n != nil && !d.keeps(d.active) {
			d.place(n, d.keyboard, true)
			return
		}
	}
	if d.keeps(d.active) || d.active == nil && d.trap == nil && !d.vacant {
		return
	}
	next := d.nextInLine()
	d.moveTo(next)
	d.vacant = next == nil
}

// moveTo moves the focus without anyone having asked for it, so whether it shows stays as it is.
func (d *Dispatcher) moveTo(n *dom.Node) {
	d.activate(n, d.visible)
	d.reveal = d.visible
}

// newestOf returns the last of nodes that can have the focus, or nil.
func (d *Dispatcher) newestOf(nodes []*dom.Node) *dom.Node {
	for _, n := range slices.Backward(nodes) {
		if d.reachable(n) {
			return n
		}
	}
	return nil
}

// nextInLine returns the stop that is now where the active node was, or the one before that if it was the last.
func (d *Dispatcher) nextInLine() *dom.Node {
	if d.trap == nil {
		for _, n := range slices.Backward(d.line) {
			if i := slices.Index(d.stops, n); i >= 0 {
				return d.stops[min(i+1, len(d.stops)-1)]
			}
		}
	}
	return d.first()
}
