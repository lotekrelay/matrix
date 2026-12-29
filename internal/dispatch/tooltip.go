package dispatch

import (
	"time"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// tooltipDelay is the hover or focus dwell time before a tooltip becomes visible.
const tooltipDelay = 250 * time.Millisecond

// Tooltip describes the active tooltip to render beside a node.
type Tooltip struct {
	Node   *dom.Node
	Text   string
	Key    string     // Optional shortcut label for the node's action.
	Anchor style.Rect // Visible bounds of Node to anchor the tooltip against.
}

// tooltip tracks hover/focus tooltip eligibility and the dwell timer.
type tooltip struct {
	hover, focus         *dom.Node // Hovered and focused tooltip candidate nodes.
	hushHover, hushFocus bool      // Suppresses hover or focus tooltip after user input until target changes.

	Tooltip // Active or pending tooltip; Node is nil when inactive.
	shown   bool
	since   time.Time // When the dwell timer started for the current candidate.
	moved   time.Time // Timestamp of the last mouse move.
	stop    func()    // Cancels the dwell timer.
}

func (t *tooltip) stopTimer() {
	if t.stop != nil {
		t.stop()
		t.stop = nil
	}
}

// Tooltip returns the currently visible tooltip and true, or the zero value and false if none is shown.
func (d *Dispatcher) Tooltip() (Tooltip, bool) {
	if !d.tooltip.shown {
		return Tooltip{}, false
	}
	return d.tooltip.Tooltip, true
}

// hushTooltip hides any active tooltip and suppresses hover/focus tooltips until the target changes.
func (d *Dispatcher) hushTooltip() {
	d.tooltip.hushHover, d.tooltip.hushFocus = true, true
	d.settleTooltip()
}

// settleTooltip updates the active or pending tooltip candidate from current hover and focus state.
func (d *Dispatcher) settleTooltip() {
	t := &d.tooltip
	over := d.innermost()
	for over != nil && over.Attrs().Tooltip == "" {
		over = over.LogicalParent()
	}
	if over != t.hover {
		t.hover, t.hushHover = over, len(d.presses) > 0
	}
	t.focus = nil
	if d.active != nil && d.visible && d.active.Attrs().Tooltip != "" {
		t.focus = d.active
	}

	var next Tooltip
	switch {
	case t.hover != nil && !t.hushHover:
		next.Node = t.hover
	case t.focus != nil && !t.hushFocus:
		next.Node = t.focus
	}
	if next.Node != nil {
		next.Text, next.Anchor = next.Node.Attrs().Tooltip, next.Node.Visible()
		next.Key = next.Node.Attrs().Shortcut
	}
	prev := t.Tooltip
	t.Tooltip = next
	if next.Node == prev.Node && (!t.shown || !next.Anchor.Empty()) {
		if t.shown && next != prev {
			d.tooltipChanged()
		}
		return
	}
	t.stopTimer()
	if t.shown {
		t.shown = false
		d.tooltipChanged()
	}
	if next.Node != nil {
		t.since = d.root.Now()
		d.awaitTooltip(tooltipDelay)
	}
}

func (d *Dispatcher) awaitTooltip(wait time.Duration) {
	d.tooltip.stop = d.root.After(nil, wait, d.showTooltip)
}

// showTooltip reveals the pending tooltip once tooltipDelay has elapsed since
// the pointer settled, rescheduling otherwise.
func (d *Dispatcher) showTooltip() {
	t := &d.tooltip
	t.stop = nil
	if t.Node == nil {
		return
	}
	since := t.since
	if t.Node == t.hover && t.moved.After(since) {
		since = t.moved
	}
	if wait := tooltipDelay - d.root.Now().Sub(since); wait > 0 {
		d.awaitTooltip(wait)
		return
	}
	if t.Anchor = t.Node.Visible(); !t.Anchor.Empty() {
		t.shown = true
		d.tooltipChanged()
	}
}

func (d *Dispatcher) tooltipChanged() {
	d.invalidate()
	if d.config.TooltipChanged != nil {
		d.config.TooltipChanged()
	}
}
