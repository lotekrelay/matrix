package dispatch

import (
	"slices"
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

const (
	// multiClickTime is the maximum interval between consecutive presses in a multi-click sequence.
	multiClickTime = 500 * time.Millisecond

	// maxFlips limits autonomous hover oscillation when layout changes move a hovered node away from the pointer.
	maxFlips = 3
)

// mouse tracks pointer position, hover ancestry, active button presses, multi-click state, and cursor shape.
type mouse struct {
	pointer event.Pointer // Position and modifiers from the latest pointer event.
	known   bool

	hover    []hovered // Hovered node and its logical ancestors holding style.Hovered.
	hovering bool      // Guards against re-entrant hoverOver calls.
	next     *dom.Node // Queued target from a re-entrant hoverOver call.
	again    bool      // True when next is pending.
	prior    *dom.Node // Previously hovered node before a layout-driven hover change.
	flips    int       // Consecutive hover oscillations since the last user input.

	presses []*press // Currently held buttons in press order (oldest first).
	clicks  clicks
	shape   style.MouseShape
}

// hovered records a node in the current hover chain.
type hovered struct {
	node    *dom.Node
	entered bool // True if OnMouseEnter fired and OnMouseLeave must follow.
}

// press tracks a held mouse button from press until release.
type press struct {
	button event.MouseButton
	cell   style.Point // Cell where the button was pressed.
	mod    event.ModMask
	clicks int
	path   []*dom.Node // Pressed node followed by its logical ancestors.
	held   []*dom.Node // Subset of path currently holding style.Pressed.
	source []*dom.Node // Draggable ancestor chain if a move can start a drag, or nil.
	drags  bool        // True once this press starts a drag, suppressing click synthesis on release.
}

// target returns the innermost surviving node from the press path.
func (p *press) target() *dom.Node { return surviving(p.path) }

// clicks tracks consecutive presses at the same cell to compute multi-click counts.
type clicks struct {
	button event.MouseButton
	cell   style.Point
	at     time.Time
	count  int
}

// press records a button press and returns the updated multi-click count.
func (c *clicks) press(button event.MouseButton, cell style.Point, now time.Time) int {
	count := 1
	if c.count > 0 && button == c.button && cell == c.cell && now.Sub(c.at) <= multiClickTime {
		count += c.count
	}
	*c = clicks{button: button, cell: cell, at: now, count: count}
	return count
}

// elsewhere resets the multi-click sequence if the pointer leaves the press cell.
func (c *clicks) elsewhere(cell style.Point) {
	if cell != c.cell {
		c.count = 0
	}
}

// hit returns the topmost element at cell, or nil if none is hit or a focus-trapping layer blocks it.
func (d *Dispatcher) hit(cell style.Point) *dom.Node {
	if n := d.tree.HitTest(cell); d.isElement(n) {
		return n
	}
	return nil
}

// Mouse dispatches a mouse press, release, or move event and populates ev.Clicks.
//
// After OnMouseDown handlers run, an unprevented press moves focus to the
// innermost reachable focusable ancestor, leaving focus unchanged if none exists.
func (d *Dispatcher) Mouse(ev *event.MouseEvent) {
	if ev.Button > event.MouseButton5 {
		return
	}
	d.noteInput()
	d.pointer = event.Pointer{Point: ev.Point, Mod: ev.Mod}
	d.known = true
	switch ev.Action {
	case event.MousePress:
		d.pressMouse(ev)
	case event.MouseRelease:
		d.releaseMouse(ev)
	case event.MouseMove:
		d.moveMouse(ev)
	}
	d.syncShape()
}

func (d *Dispatcher) pressMouse(ev *event.MouseEvent) {
	if ev.Button == event.MouseNone {
		return
	}
	// Release any stale press for the same button whose release event was missed.
	if i := d.pressOf(ev.Button); i >= 0 {
		d.losePress(d.presses[i])
	}
	d.keyboard = false
	hit := d.hit(ev.Point)
	if len(d.presses) == 0 {
		d.hoverOver(hit)
		if hit != nil && hit.Released() {
			hit = d.hit(ev.Point)
		}
	}
	p := &press{button: ev.Button, cell: ev.Point, mod: ev.Mod, path: ancestry(hit)}
	p.clicks = d.clicks.press(ev.Button, ev.Point, d.root.Now())
	ev.Clicks = p.clicks
	d.presses = append(d.presses, p)
	d.hushTooltip()
	if ev.Button == event.MouseLeft {
		p.held = d.pressable(p.path)
		for _, n := range p.held {
			d.setState(n, style.Pressed, true)
		}
	}

	placed := d.placed
	d.sendMouse(hit, ev, onMouseDown, urgent)
	if !ev.DefaultPrevented() {
		if d.placed == placed {
			d.focusUnder(p.path)
		}
		if ev.Button == event.MouseLeft {
			p.source = draggable(p.path)
		}
	}
	if ev.Button == event.MouseRight {
		menu := &event.MouseEvent{Pointer: pointerAt(ev.Point, ev.Button), Action: ev.Action, Clicks: ev.Clicks}
		menu.Mod, menu.TimeStamp = ev.Mod, ev.TimeStamp
		d.sendMouse(p.target(), menu, onContextMenu, urgent)
	}
}

// pressable returns the prefix of path that receives style.Pressed, stopping at the innermost interactive element.
func (d *Dispatcher) pressable(path []*dom.Node) []*dom.Node {
	if len(path) == 0 || isDisabled(path[0]) {
		return nil
	}
	for i, n := range path {
		if d.isElement(n) && (n.Attrs().Focusable || n.Attrs().Drag != nil || hears(d, n, onClick) ||
			hears(d, n, onMouseDown) || hears(d, n, onDoubleClick)) {
			return slices.Clone(path[:i+1])
		}
	}
	return path[:1:1]
}

// focusUnder moves focus to the first reachable node in path.
func (d *Dispatcher) focusUnder(path []*dom.Node) {
	if !d.look() {
		return
	}
	for _, n := range path {
		if d.reachable(n) {
			d.place(n, false, false)
			d.tellFocus()
			return
		}
	}
}

// draggable returns the tail of path starting at the innermost enabled draggable node, or nil.
func draggable(path []*dom.Node) []*dom.Node {
	for i, n := range path {
		if n.Attrs().Drag != nil && !isDisabled(n) {
			return path[i:]
		}
	}
	return nil
}

func (d *Dispatcher) pressOf(button event.MouseButton) int {
	return slices.IndexFunc(d.presses, func(p *press) bool { return p.button == button })
}

func (d *Dispatcher) releaseMouse(ev *event.MouseEvent) {
	hit := d.hit(ev.Point)
	i := d.pressOf(ev.Button)
	if ev.Button == event.MouseNone && len(d.presses) > 0 {
		// Some terminals omit the button on release; match the oldest active press.
		i, ev.Button = 0, d.presses[0].button
	}
	if i >= 0 {
		p := d.presses[i]
		d.clicks.elsewhere(ev.Point)
		ev.Clicks = p.clicks
		d.endPress(p)
		d.sendMouse(p.target(), ev, onMouseUp, urgent)
		switch {
		case p.button != event.MouseLeft:
		case d.drag != nil:
			d.drop(hit, ev)
		case p.drags:
		case hit != nil && !hit.Released():
			d.clickOn(d.common(p.target(), hit), ev)
		}
	}
	if len(d.presses) == 0 {
		if hit != nil && hit.Released() {
			hit = d.hit(ev.Point)
		}
		d.hoverOver(hit)
	}
}

// common returns the innermost element that is a logical ancestor of both a and b, or nil.
func (d *Dispatcher) common(a, b *dom.Node) *dom.Node {
	for ; a != nil; a = a.LogicalParent() {
		if d.isElement(a) && within(a, b) {
			return a
		}
	}
	return nil
}

// clickOn dispatches OnClick and, on even multi-click counts, OnDoubleClick.
func (d *Dispatcher) clickOn(n *dom.Node, ev *event.MouseEvent) {
	if n == nil {
		return
	}
	at := pointerAt(ev.Point, ev.Button)
	at.Mod, at.TimeStamp = ev.Mod, ev.TimeStamp
	d.click(n, at, ev.Clicks)
	if ev.Clicks > 0 && ev.Clicks%2 == 0 && !n.Released() && !isDisabled(n) {
		double := &event.MouseEvent{Pointer: at, Action: event.MouseRelease, Clicks: ev.Clicks}
		d.sendMouse(n, double, onDoubleClick, urgent)
	}
}

// click dispatches OnClick to n unless n is disabled.
func (d *Dispatcher) click(n *dom.Node, at event.Pointer, count int) {
	if isDisabled(n) {
		return
	}
	d.sendMouse(n, &event.MouseEvent{Pointer: at, Action: event.MouseRelease, Clicks: count}, onClick, urgent)
}

// Click dispatches a synthetic left-button OnClick event at the center of n.
func (d *Dispatcher) Click(n *dom.Node) {
	if n != nil && !n.Released() {
		d.click(n, pointerAt(middle(n), event.MouseLeft), 1)
	}
}

func (d *Dispatcher) moveMouse(ev *event.MouseEvent) {
	if ev.Button == event.MouseNone {
		d.losePresses()
	}
	if len(d.presses) == 0 {
		hit := d.hit(ev.Point)
		d.hoverOver(hit)
		if hit == nil || !hit.Released() {
			d.sendMouse(hit, ev, onMouseMove, 0)
		}
		d.tooltip.moved = d.lastInput
		return
	}
	p := d.presses[0]
	d.clicks.elsewhere(ev.Point)
	ev.Clicks = p.clicks
	d.sendMouse(p.target(), ev, onMouseMove, 0)
	if d.drag == nil && p.source != nil && ev.Point != p.cell && d.pressOf(p.button) >= 0 {
		d.startDrag(p)
	}
	if d.drag != nil {
		d.dragOver(d.hit(ev.Point), ev)
	}
}

func (d *Dispatcher) endPress(p *press) {
	d.presses = slices.DeleteFunc(d.presses, func(o *press) bool { return o == p })
	d.letGo(p)
}

// letGo clears style.Pressed from all nodes held by p.
func (d *Dispatcher) letGo(p *press) {
	for _, n := range p.held {
		d.setState(n, style.Pressed, false)
	}
	p.held = nil
}

// losePress aborts a press whose release was missed, canceling any drag and
// firing OnMouseUp without synthesizing a click.
func (d *Dispatcher) losePress(p *press) {
	d.endPress(p)
	if p.button == event.MouseLeft {
		d.cancelDrag()
	}
	up := &event.MouseEvent{Pointer: pointerAt(d.pointer.Point, p.button), Action: event.MouseRelease}
	up.Mod, up.Clicks = d.pointer.Mod, p.clicks
	d.clicks.count = 0
	d.sendMouse(p.target(), up, onMouseUp, urgent)
}

func (d *Dispatcher) losePresses() {
	for len(d.presses) > 0 {
		d.losePress(d.presses[0])
	}
}

func (d *Dispatcher) isHovered(n *dom.Node) bool {
	return slices.ContainsFunc(d.hover, func(h hovered) bool { return h.node == n })
}

// hoverOver updates the hover chain to n (which may be nil), serializing re-entrant updates.
func (d *Dispatcher) hoverOver(n *dom.Node) {
	if d.hovering {
		d.next, d.again = n, true
		return
	}
	d.hovering = true
	for d.changeHover(n); d.again; d.changeHover(n) {
		n, d.next, d.again = d.next, nil, false
	}
	d.hovering = false
	d.settleTooltip()
}

func (d *Dispatcher) changeHover(n *dom.Node) {
	was, from := d.hover, d.innermost()
	if n == from {
		return
	}
	var now []hovered
	for up := n; up != nil; up = up.LogicalParent() {
		now = append(now, hovered{node: up})
	}
	// Skip the shared ancestor suffix that stayed hovered.
	common := 0
	for common < min(len(was), len(now)) && was[len(was)-1-common].node == now[len(now)-1-common].node {
		common++
		now[len(now)-common].entered = was[len(was)-common].entered
	}
	left, came := was[:len(was)-common], now[:len(now)-common]
	d.hover = now
	for _, h := range left {
		d.setState(h.node, style.Hovered, false)
	}
	for _, h := range came {
		d.setState(h.node, style.Hovered, true)
	}

	for _, h := range left {
		if h.entered && !h.node.Released() {
			d.sendHover(h.node, n, onMouseLeave)
		}
	}
	for i := range slices.Backward(came) {
		h := &came[i]
		if d.isElement(h.node) && !h.node.Released() && !isDisabled(h.node) {
			h.entered = true
			d.sendHover(h.node, from, onMouseEnter)
		}
	}
}

// sendHover dispatches a non-bubbling OnMouseEnter or OnMouseLeave event to n.
func (d *Dispatcher) sendHover(n, related *dom.Node, pick func(*event.Handlers) func(*event.MouseEvent)) {
	if !hears(d, n, pick) {
		return
	}
	ev := &event.MouseEvent{Pointer: d.pointer, Action: event.MouseMove}
	ev.RelatedTarget = hostOf(related)
	sendOnly(d, n, ev, &ev.Propagation, &ev.Pointer, pick, 0)
}

// settleMouse reconciles pressed, drag, hover, and cursor state with the current tree after commit or layout.
func (d *Dispatcher) settleMouse() {
	for _, p := range d.presses {
		if slices.ContainsFunc(p.held, func(n *dom.Node) bool { return n.Released() || isDisabled(n) }) {
			d.letGo(p)
		}
	}
	if slices.ContainsFunc(d.held.nodes, func(n *dom.Node) bool { return n.Released() || isDisabled(n) }) {
		d.endKey()
	}
	d.settleDrag()
	gone := len(d.hover) > 0 && (d.hover[0].node.Released() || !d.hover[0].node.Shown())
	if d.known && (gone || len(d.presses) == 0) {
		d.settleHover(gone)
	}
	d.syncShape()
}

// settleHover re-evaluates the hovered node at the last pointer position,
// capping layout-induced oscillation unless gone is true.
func (d *Dispatcher) settleHover(gone bool) {
	was, now := d.innermost(), d.hit(d.pointer.Point)
	if was == now {
		return
	}
	if now == d.prior {
		if d.flips == maxFlips && !gone {
			return
		}
		d.flips = min(d.flips+1, maxFlips)
	}
	d.prior = was
	d.hoverOver(now)
}

// innermost returns the deepest currently hovered node, or nil.
func (d *Dispatcher) innermost() *dom.Node {
	if len(d.hover) == 0 {
		return nil
	}
	return d.hover[0].node
}

// syncShape updates the active mouse cursor shape from the pressed or hovered node's ancestor chain.
func (d *Dispatcher) syncShape() {
	n := d.innermost()
	if len(d.presses) > 0 {
		n = d.presses[0].target()
	}
	shape := style.MouseShapeAuto
	for ; n != nil && shape == style.MouseShapeAuto; n = n.Parent() {
		shape = n.Style().MouseShape
	}
	if shape != d.shape {
		d.shape = shape
		if d.config.PointerChanged != nil {
			d.config.PointerChanged(shape)
		}
	}
}

// Wheel dispatches a mouse wheel event with ev.Delta in cells (convert terminal
// notches with [Notches]). Unless a handler prevents default, the innermost
// scrollable ancestor under the pointer scrolls by ev.Delta.
func (d *Dispatcher) Wheel(ev *event.WheelEvent) {
	d.noteInput()
	d.pointer = event.Pointer{Point: ev.Point, Mod: ev.Mod}
	d.known = true
	hit := d.hit(ev.Point)
	if len(d.presses) == 0 {
		d.hoverOver(hit)
		if hit != nil && hit.Released() {
			hit = d.hit(ev.Point)
		}
		d.syncShape()
	}
	send(d, hit, ev, &ev.Propagation, &ev.Pointer, onWheel, user)
	if !ev.DefaultPrevented() {
		d.scrollAround(hit, 0, func(*dom.Node) style.Point { return ev.Delta })
	}
}
