package dispatch

import (
	"slices"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

const (
	// waitingKept caps the queue of nodes that requested focus while blocked by a trap.
	waitingKept = 8

	// maxFocusMoves limits chained focus changes triggered by OnFocus/OnBlur handlers.
	maxFocusMoves = 100
)

// focus holds the active focus target, focus-trap stack, and pending focus transitions.
type focus struct {
	active   *dom.Node
	around   []*dom.Node // Active node and its logical ancestors holding style.FocusWithin.
	visible  bool        // Whether style.FocusVisible is active (true for keyboard, false for mouse).
	keyboard bool        // True when the last input was a key rather than a mouse button.

	order
	outdated  bool   // True when order needs rebuilding from the current tree.
	unsettled bool   // True when focus must be revalidated against order.
	vacant    bool   // True when no node holds focus because no focusable node existed, not because of Blur.
	placed    uint64 // Monotonic counter of explicit focus/blur calls.

	asks    []*dom.Node // Newly mounted AutoFocus nodes, highest priority last.
	wish    *dom.Node   // Explicit Focus target deferred by an active trap or pending layout.
	waiting []*dom.Node // Deferred focus requests eligible once all focus traps close, newest last.
	traps   []trapped
	restore *dom.Node   // Target to restore focus to after a trap closes.
	line    []*dom.Node // Focusable nodes preceding active in the last order that contained it.

	moves   []focusMove // Queued focus transitions waiting for OnBlur/OnFocus dispatch.
	telling bool

	reveal bool // Scroll the active node into view on the next commit.
	anchor anchor
}

// trapped records an active focus trap and the node focused before it opened.
type trapped struct {
	trap   *dom.Node // Cleared if this trap closes while superseded by a newer trap.
	target *dom.Node // Node to restore focus to when this trap closes.
}

type focusMove struct{ from, to *dom.Node }

func (f *focus) init() {
	f.visible, f.keyboard, f.vacant, f.outdated = true, true, true, true
}

// Active returns the currently focused node, or nil if no node has focus.
func (d *Dispatcher) Active() *dom.Node { return d.active }

// Focus moves focus to n and reports whether n now has focus.
// If a focus trap or pending layout blocks immediate focus, n is queued to
// receive focus once the blocker clears unless another focus call supersedes it.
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
	// Avoid scrolling a hovered node out from under the pointer.
	d.place(n, d.keyboard, d.keyboard || !d.isHovered(n))
	d.tellFocus()
	return d.active == n
}

// FocusIn moves focus to the first focusable descendant in nodes (or the last
// when last is true) and reports whether focus moved.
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

// Blur removes focus from n if it is currently focused.
func (d *Dispatcher) Blur(n *dom.Node) {
	if n == nil || n != d.active {
		return
	}
	d.placed++
	d.activate(nil, d.visible)
	d.tellFocus()
}

// BlurIn removes focus if the active node lies within any subtree in nodes.
func (d *Dispatcher) BlurIn(nodes []*dom.Node) {
	if slices.ContainsFunc(nodes, func(n *dom.Node) bool { return n.Contains(d.active) || within(n, d.active) }) {
		d.Blur(d.active)
	}
}

// look refreshes the focus order if needed and reports whether it is up to date.
// It returns false while a commit is pending layout.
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

// followTraps updates the stack of open focus traps and records the restore target
// when a trap closes. When one trap hands off to another (such as a command palette
// opening a dialog), the original focus target is preserved.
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

// holds reports whether trap is still active and visible.
func holds(trap *dom.Node) bool {
	if trap.Released() || !trap.Attrs().FocusTrap || trap.Hidden() {
		return false
	}
	if p := trap.Portal(); p != nil && !p.Layer {
		return p.Into != nil && p.Into.Shown()
	}
	return trap.Shown()
}

// place assigns focus to n in response to an explicit focus request, discarding
// any queued waiting targets.
func (d *Dispatcher) place(n *dom.Node, visible, reveal bool) {
	d.placed++
	d.waiting = nil
	d.activate(n, visible)
	d.reveal = d.reveal || reveal
}

// activate sets n (which may be nil) as the active node, updates focus states,
// and queues the transition for OnBlur/OnFocus dispatch.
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

// showActive synchronizes Focused, FocusVisible, and Editing states on the active node.
func (d *Dispatcher) showActive() {
	if d.active == nil {
		return
	}
	d.setState(d.active, style.Focused, true)
	d.setState(d.active, style.FocusVisible, d.visible)
	d.setState(d.active, style.Editing, d.active.Attrs().CaretAt != nil && !isDisabled(d.active))
}

// showFocus marks the active focus visible and requests scrolling it into view
// after keyboard interaction, even if focus was initially set by a mouse click.
func (d *Dispatcher) showFocus() {
	if d.active != nil {
		d.visible, d.reveal = true, true
		d.showActive()
	}
}

// tellFocus flushes queued focus transitions as OnBlur and OnFocus events in FIFO order.
// Re-entrant focus moves triggered by handlers append to the queue.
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

func (d *Dispatcher) sendFocus(to, related *dom.Node, pick func(*event.Handlers) func(*event.FocusEvent)) {
	if to == nil || to.Released() {
		return
	}
	ev := new(event.FocusEvent)
	ev.RelatedTarget = hostOf(related)
	send(d, to, ev, &ev.Propagation, nil, pick, urgent)
}

// repairFocus settles pending focus requests and moves focus if the active node
// is no longer eligible.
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
		// Nodes mounting behind an active trap cannot steal focus, so queue them until the trap closes.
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

// moveTo moves focus automatically (such as on trap restore or node removal), preserving d.visible.
func (d *Dispatcher) moveTo(n *dom.Node) {
	d.activate(n, d.visible)
	d.reveal = d.visible
}

// newestOf returns the last reachable node in nodes, or nil.
func (d *Dispatcher) newestOf(nodes []*dom.Node) *dom.Node {
	for _, n := range slices.Backward(nodes) {
		if d.reachable(n) {
			return n
		}
	}
	return nil
}

// nextInLine returns the tab stop following the removed active node's former position,
// or the preceding stop if it was last.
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
