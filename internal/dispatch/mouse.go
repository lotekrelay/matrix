package dispatch

import (
	"slices"
	"time"

	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

const (
	// multiClickTime is the longest time between two presses of a double click.
	multiClickTime = 500 * time.Millisecond

	// maxFlips is how often the hover may go back and forth by itself. Something that moves away when it is hovered
	// would otherwise come and go forever.
	maxFlips = 3
)

// mouse is where the mouse is, and what is held down on it.
type mouse struct {
	pointer event.Pointer // The place and the modifiers of the last event, if there was one.
	known   bool

	hover    []hovered // The node under the mouse and those around it, which are in style.Hovered.
	hovering bool      // Handlers are being told about that,
	next     *dom.Node // and this is the node to go on to,
	again    bool      // if this is true.
	prior    *dom.Node // The node that was hovered before the tree last moved something else under the mouse.
	flips    int       // How often that has gone back and forth since the user has done something.

	presses []*press // The buttons that are down, the one that was pressed first ahead of the others.
	clicks  clicks
	shape   style.MouseShape // Shape of the mouse pointer.
}

// hovered is a node that the mouse is over.
type hovered struct {
	node    *dom.Node
	entered bool // It was told so, and is to be told when that ends.
}

// press is a button that is down.
type press struct {
	button event.MouseButton
	cell   style.Point // Where it was pressed,
	mod    event.ModMask
	clicks int
	path   []*dom.Node // on what, and what is around that.
	held   []*dom.Node // Those of them that are in style.Pressed.
	source []*dom.Node // What a move starts to drag, and what is around that, or nil.
	drags  bool        // It has started a drag, so it does not end in a click.
}

// target returns the node that the press belongs to: the one that it was on, or what is left around that.
func (p *press) target() *dom.Node { return surviving(p.path) }

// clicks is the last press of a button, to count those in a row.
type clicks struct {
	button event.MouseButton
	cell   style.Point
	at     time.Time
	count  int
}

// press counts a press, and returns its Clicks.
func (c *clicks) press(button event.MouseButton, cell style.Point, now time.Time) int {
	count := 1
	if c.count > 0 && button == c.button && cell == c.cell && now.Sub(c.at) <= multiClickTime {
		count += c.count
	}
	*c = clicks{button: button, cell: cell, at: now, count: count}
	return count
}

// elsewhere ends the row if the mouse has left the cell with the button held.
func (c *clicks) elsewhere(cell style.Point) {
	if cell != c.cell {
		c.count = 0
	}
}

// hit returns the element at a cell, or nil if there is none, or if a layer that traps the focus is in front of it.
func (d *Dispatcher) hit(cell style.Point) *dom.Node {
	if n := d.tree.HitTest(cell); d.isElement(n) {
		return n
	}
	return nil
}

// Mouse deals with a button going down or up, or with the mouse moving. It sets Clicks.
//
// After the handlers, a press gives the focus to the innermost thing around that can have it. If there is none the
// focus stays where it is.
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
	// What was pressed with the same button is no longer, although the terminal has not said so.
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

// pressable returns the part of path that a press holds down: the element under the mouse, and what is around it up to
// the innermost one that has an answer to a press.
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

// focusUnder gives the focus to the first of path that can have it.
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

// draggable returns the part of path from the first node on that can be dragged.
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
		// Some terminals do not tell which button it was.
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

// common returns the innermost element around both a and b, or nil.
func (d *Dispatcher) common(a, b *dom.Node) *dom.Node {
	for ; a != nil; a = a.LogicalParent() {
		if d.isElement(a) && within(a, b) {
			return a
		}
	}
	return nil
}

// clickOn sends the click that ends with the release ev.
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

// click sends a click to n and what is around it. One on something disabled is for nobody.
func (d *Dispatcher) click(n *dom.Node, at event.Pointer, count int) {
	if isDisabled(n) {
		return
	}
	d.sendMouse(n, &event.MouseEvent{Pointer: at, Action: event.MouseRelease, Clicks: count}, onClick, urgent)
}

// Click does what a click on n does, without a mouse.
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

// endPress takes p, which has ended, off the buttons that are down.
func (d *Dispatcher) endPress(p *press) {
	d.presses = slices.DeleteFunc(d.presses, func(o *press) bool { return o == p })
	d.letGo(p)
}

// letGo has p not hold down anything any longer.
func (d *Dispatcher) letGo(p *press) {
	for _, n := range p.held {
		d.setState(n, style.Pressed, false)
	}
	p.held = nil
}

// losePress ends a press whose release has gone elsewhere. It is not a click, but whoever got OnMouseDown waits for the
// OnMouseUp.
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

// hoverOver makes n, which may be nil, the node under the mouse.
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
	// Both end with the nodes around that have not changed.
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

// sendHover tells n alone that the mouse has come or gone, from or to the node related.
func (d *Dispatcher) sendHover(n, related *dom.Node, pick func(*event.Handlers) func(*event.MouseEvent)) {
	if !hears(d, n, pick) {
		return
	}
	ev := &event.MouseEvent{Pointer: d.pointer, Action: event.MouseMove}
	ev.RelatedTarget = hostOf(related)
	sendOnly(d, n, ev, &ev.Propagation, &ev.Pointer, pick, 0)
}

// settleMouse brings what the mouse is over and holds down up to date with the tree. What has come under it by
// scrolling, or because something else has gone, is hovered without a move.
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

// settleHover hovers what is under the mouse now. If gone is true, what was there cannot be hovered any longer.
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

// innermost returns the node under the mouse, as far as that is known, or nil.
func (d *Dispatcher) innermost() *dom.Node {
	if len(d.hover) == 0 {
		return nil
	}
	return d.hover[0].node
}

// syncShape gives the mouse pointer the shape that what it is over, or what is held, wants it to have.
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

// Wheel deals with the wheel turning. The Delta of ev is in cells; [Notches] turns that of a terminal into them. After
// the handlers, the innermost thing around the mouse that can go that way scrolls.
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
