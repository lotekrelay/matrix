package dispatch

import (
	"time"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// tooltipDelay is how long the mouse has to rest on something, or how long it has to have the focus, for its tooltip to
// show.
const tooltipDelay = 250 * time.Millisecond

// Tooltip is a hint to show beside a node.
type Tooltip struct {
	Node   *dom.Node  // What it is about.
	Text   string     // What it says.
	Key    string     // The key that does what the node does, or none.
	Anchor style.Rect // The part of the node that shows, to put it beside.
}

// tooltip decides which one is to show.
type tooltip struct {
	hover, focus         *dom.Node // The nodes with a tooltip that the mouse is on and that has the focus.
	hushHover, hushFocus bool      // The user has gone on to do something, so they are not wanted.

	Tooltip           // The one that shows or that is waited for. Without a Node there is none.
	shown   bool      // It shows.
	since   time.Time // When the wait for it began.
	moved   time.Time // When the mouse last moved.
	stop    func()    // Stops the timer.
}

func (t *tooltip) stopTimer() {
	if t.stop != nil {
		t.stop()
		t.stop = nil
	}
}

// Tooltip returns the hint to show, and whether there is one.
func (d *Dispatcher) Tooltip() (Tooltip, bool) {
	if !d.tooltip.shown {
		return Tooltip{}, false
	}
	return d.tooltip.Tooltip, true
}

// hushTooltip takes the tooltip away until the mouse or the focus is somewhere else.
func (d *Dispatcher) hushTooltip() {
	d.tooltip.hushHover, d.tooltip.hushFocus = true, true
	d.settleTooltip()
}

// settleTooltip finds out which tooltip is wanted now.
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

// showTooltip shows the tooltip if the mouse has rested for long enough, and otherwise waits for the rest of the time.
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
