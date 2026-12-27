package matrix

import (
	"cmp"
	"io"
	"slices"
	"time"
)

// eventKind names the pair of [Props] handlers an event goes to.
type eventKind uint8

const (
	eventClick eventKind = iota
	eventMouseDown
	eventMouseUp
	eventMouseMove
	eventWheel
	eventKeyDown
	eventKeyUp
	eventPaste
	eventFocus
	eventBlur
)

// handler returns the bubble or capture handler for kind, a func of that kind's event that may be nil.
func (p *Props) handler(kind eventKind, capture bool) any {
	var bubble, captured any
	switch kind {
	case eventClick:
		bubble, captured = p.OnClick, p.OnClickCapture
	case eventMouseDown:
		bubble, captured = p.OnMouseDown, p.OnMouseDownCapture
	case eventMouseUp:
		bubble, captured = p.OnMouseUp, p.OnMouseUpCapture
	case eventMouseMove:
		bubble, captured = p.OnMouseMove, p.OnMouseMoveCapture
	case eventWheel:
		bubble, captured = p.OnWheel, p.OnWheelCapture
	case eventKeyDown:
		bubble, captured = p.OnKeyDown, p.OnKeyDownCapture
	case eventKeyUp:
		bubble, captured = p.OnKeyUp, p.OnKeyUpCapture
	case eventPaste:
		bubble, captured = p.OnPaste, p.OnPasteCapture
	case eventFocus:
		bubble, captured = p.OnFocus, p.OnFocusCapture
	case eventBlur:
		bubble, captured = p.OnBlur, p.OnBlurCapture
	}
	if capture {
		return captured
	}
	return bubble
}

// dispatchEvent takes ev through the capture handlers from the tree root down to target, then through the
// bubble handlers back up, until one of them stops its propagation.
func dispatchEvent[E interface{ propagation() *Propagation }](target *HostNode, kind eventKind, ev E) {
	p := ev.propagation()
	p.Target = target
	if p.TimeStamp.IsZero() {
		p.TimeStamp = time.Now()
	}
	var path []*HostNode
	for n := target; n != nil; n = n.parent {
		path = append(path, n)
	}
	visit := func(n *HostNode, phase EventPhase) {
		if n == target {
			p.Phase = PhaseTarget
		} else {
			p.Phase = phase
		}
		p.CurrentTarget = n
		if me, ok := any(ev).(*MouseEvent); ok {
			me.LocalX, me.LocalY = me.X-n.contentRect.X, me.Y-n.contentRect.Y
		}
		if fn, _ := n.props.handler(kind, phase == PhaseCapture).(func(E)); fn != nil {
			fn(ev)
		}
	}
	for i := len(path) - 1; i >= 0 && !p.stopped; i-- {
		visit(path[i], PhaseCapture)
	}
	for i := 0; i < len(path) && !p.stopped; i++ {
		visit(path[i], PhaseBubble)
	}
}

// hitTest finds the topmost visible HostNode covering terminal coordinate (x, y), checking
// pre-sorted Portal overlays in descending ZIndex order before the main tree.
func hitTest(root *HostNode, portals []*HostNode, x, y int) *HostNode {
	for _, portal := range slices.Backward(portals) {
		if portal.inert {
			continue
		}
		if hit := hitTestNode(portal, x, y); hit != nil {
			return hit
		}
	}
	return hitTestNode(root, x, y)
}

func hitTestNode(n *HostNode, x, y int) *HostNode {
	if n == nil {
		return nil
	}
	inSelf := n.clipRect.Contains(x, y)
	if !inSelf && (!n.childOverflow || isLayer(n)) {
		return nil
	}

	if len(n.children) > 0 {
		children := n.children
		var backing [stackOrderInline]*HostNode
		if needsStackOrder(children) {
			children = stackOrdered(children, &backing)
		}
		for i := len(children) - 1; i >= 0; i-- {
			if hit := hitTestNode(children[i], x, y); hit != nil {
				return hit
			}
		}
	}

	if !inSelf || n.style.PointerEvents == PointerNone {
		return nil
	}
	return n
}

// scrollAncestor scrolls the innermost scroll container from start outward that can still go that way: one
// step sideways in the direction dirX, and rows and pages down.
func (e *Root) scrollAncestor(start *HostNode, dirX, rows, pages int) {
	for cur := start; cur != nil; cur = cur.parent {
		stepX := dirX * cmp.Or(cur.props.columnStep, columnStep)
		if to := cur.scrolledBy(stepX, rows+pages*pageStep(cur.contentRect.H)); to != cur.scrollOffset() {
			e.scrollNode(cur, to)
			return
		}
	}
}

func (n *HostNode) scrollOffset() ScrollOffset { return ScrollOffset{X: n.scrollX, Y: n.scrollY} }

// scrolledBy returns the offset that scrolling n by dx and dy leads to, which is the one it has if it
// is no scroll container.
func (n *HostNode) scrolledBy(dx, dy int) ScrollOffset {
	if n.style.Overflow != OverflowScroll {
		return n.scrollOffset()
	}
	maxX, maxY := n.ScrollBounds()
	return ScrollOffset{X: clamp(n.scrollX+dx, 0, maxX), Y: clamp(n.scrollY+dy, 0, maxY)}
}

func (e *Root) scrollNode(n *HostNode, to ScrollOffset) {
	if n.props.Scroll == nil {
		n.scrollX, n.scrollY = to.X, to.Y
		n.markLayoutOnlyDirty()
		// A layer caches its scrolled children, so the cache is stale too.
		n.paintDirty = true
		e.mu.Lock()
		e.needFrame = true
		e.mu.Unlock()
		e.wake()
	}
	if n.props.OnScroll != nil {
		n.props.OnScroll(to)
	}
}

// dragScroll scrolls the innermost scroll container around n that the pointer at (x, y) is past the edge
// of, as far as it can go that way, and reports whether there was one. If dry is true it only reports that.
func (e *Root) dragScroll(n *HostNode, x, y int, dry bool) bool {
	// An edge of the window cannot be passed, so there the outermost cells count as past it.
	past := func(v, lo, hi, end int) int {
		switch {
		case v < lo:
			return max(v-lo, -4)
		case v >= hi:
			return min(v-hi+1, 4)
		case v == 0:
			return -1
		case v == end-1:
			return 1
		}
		return 0
	}
	win := e.host.Root.rect
	for ; n != nil; n = n.parent {
		r := n.contentRect
		to := n.scrolledBy(past(x, r.X, r.Right(), win.W), past(y, r.Y, r.Bottom(), win.H))
		if to != n.scrollOffset() {
			if !dry {
				e.scrollNode(n, to)
			}
			return true
		}
	}
	return false
}

// mousePress is the last press of a mouse button.
type mousePress struct {
	button MouseButton
	x, y   int
	at     time.Time
	clicks int
}

// multiClickTime is the longest time between two presses of a double click.
const multiClickTime = 500 * time.Millisecond

// countClicks returns the [MouseEvent.Clicks] of ev.
func (e *Root) countClicks(ev MouseEvent) int {
	last := &e.lastPress
	same := ev.X == last.x && ev.Y == last.y
	switch ev.Action {
	case MousePress:
		now, n := e.Clock().Now(), 1
		if same && ev.Button == last.button && now.Sub(last.at) <= multiClickTime {
			n += last.clicks
		}
		*last = mousePress{ev.Button, ev.X, ev.Y, now, n}
	case MouseDrag, MouseRelease:
		if !same {
			last.x = -1 // The next press begins a new series.
		}
	default:
		return 0
	}
	return last.clicks
}

func (e *Root) handleEvent(ev Event) {
	if ge, ok := isKittyStoreReply(ev); ok {
		e.queueGraphicsReply(ge)
		return
	}
	switch ev := ev.(type) {
	case ResizeEvent:
		sized := ev.Width > 0 && ev.Height > 0
		if !sized && !ev.Resumed {
			return
		}
		e.mu.Lock()
		var subs []func()
		if ev.Resumed {
			clear(e.held)
			e.capturedNode = nil
			subs = append(e.resumeSubs.snapshot(nil), e.heldSubs.snapshot(nil)...)
		}
		if sized {
			e.width, e.height = ev.Width, ev.Height
			subs = append(subs, e.sizeSubs.snapshot(nil)...)
		}
		w, h := e.width, e.height
		e.forceFull = true
		e.mu.Unlock()

		if ev.Resumed {
			e.resetTickAfterExec.Store(true)
			if e.job != nil {
				e.waitFlusherIdle()
				e.job.resumeOutput()
			}
			e.renderer.resume()
		}
		if e.renderer.Inline {
			h = e.renderer.Back.Height
		}
		e.renderer.resize(w, h)
		e.host.Root.markDirty()
		for _, fn := range subs {
			fn()
		}
		e.scheduleRootRefresh()

	case loopCall:
		ev()

	case windowFocusEvent:
		e.setWindowFocused(ev.Focused)

	case clipboardEvent:
		e.deliverClipboard(ev.Text, ev.Primary)

	case KeyEvent:
		e.recordInputActivity()
		ke := ev
		ke.stopped, ke.prevented = false, false
		focusedNode := findFocusedNode(e.host.Root, e.host.Portals, e.focus.Active())
		if !ke.Repeat {
			e.letGo(heldInput{ke.Key}) // Also where the release before a press got lost.
		}
		if ke.Release {
			dispatchEvent(focusedNode, eventKeyUp, &ke)
			deliverNewestFirst(&e.mu, &e.keySubs[KeyPhaseRelease], &ke)
			return
		}
		// Capture subscribers see the press first, so an application-wide shortcut can take a
		// key the focused control would otherwise act on.
		deliverNewestFirst(&e.mu, &e.keySubs[KeyPhaseCapture], &ke)
		if ke.PropagationStopped() {
			return
		}
		dispatchEvent(focusedNode, eventKeyDown, &ke)
		// A key the focused control acted on is keyboard use of that control, so its focus
		// shows even if a click put it there. Keys it lets through are the application's, and those that
		// a scroll container around it took must not bring the control back into view.
		scrolled := ke.PropagationStopped() && ke.CurrentTarget != focusedNode && ke.CurrentTarget.style.Overflow == OverflowScroll
		if focusedNode != nil && !scrolled && (ke.PropagationStopped() || ke.DefaultPrevented()) {
			e.focus.Reveal()
		}

		deliverNewestFirst(&e.mu, &e.keySubs[KeyPhaseBubble], &ke)

		if ke.PropagationStopped() || ke.DefaultPrevented() {
			return
		}
		switch {
		case ke.Key == KeyTab && ke.Mod == ModNone:
			e.focus.Cycle(e.host.Root, e.host.Portals, +1)
		case (ke.Key == KeyBackTab && (ke.Mod == ModNone || ke.Mod == ModShift)) || (ke.Key == KeyTab && ke.Mod == ModShift):
			e.focus.Cycle(e.host.Root, e.host.Portals, -1)
		case e.opts.SpatialNavigation && ke.Mod == ModAlt && ke.Key == KeyUp:
			e.MoveFocus(FocusUp)
		case e.opts.SpatialNavigation && ke.Mod == ModAlt && ke.Key == KeyDown:
			e.MoveFocus(FocusDown)
		case e.opts.SpatialNavigation && ke.Mod == ModAlt && ke.Key == KeyLeft:
			e.MoveFocus(FocusLeft)
		case e.opts.SpatialNavigation && ke.Mod == ModAlt && ke.Key == KeyRight:
			e.MoveFocus(FocusRight)
		case ke.Mod == ModNone && ke.Key == KeyPageUp && focusedNode != nil:
			e.scrollAncestor(focusedNode, 0, 0, -1)
		case ke.Mod == ModNone && ke.Key == KeyPageDown && focusedNode != nil:
			e.scrollAncestor(focusedNode, 0, 0, 1)
		case ke.lineFeed:
			e.handleEvent(KeyEvent{Key: KeyEnter, Mod: ke.Mod &^ ModCtrl})
		case ke.Matches("ctrl+z"):
			_ = e.Suspend()
		case ke.Matches("ctrl+c"):
			e.interrupt()
		}

	case PasteEvent:
		e.recordInputActivity()
		pe := ev
		pe.stopped, pe.prevented = false, false
		activeID := e.focus.Active()
		focusedNode := findFocusedNode(e.host.Root, e.host.Portals, activeID)
		if focusedNode == nil {
			focusedNode = unfocusedPasteTarget(e.host.Root, e.host.Portals)
		}
		dispatchEvent(focusedNode, eventPaste, &pe)
		if activeID != "" && pe.PropagationStopped() {
			e.focus.Reveal()
		}
		deliverNewestFirst(&e.mu, &e.pasteSubs, &pe)

	case MouseEvent:
		e.recordInputActivity()
		ev.Clicks = e.countClicks(ev)
		hitTarget := hitTest(e.host.Root, e.host.Portals, ev.X, ev.Y)

		e.mu.Lock()
		captured := e.capturedNode
		e.mu.Unlock()
		// Only the button that began a drag ends it: tapping another one mid-drag must
		// not hand the rest of the drag to whatever lies under the pointer.
		released := ev.Action == MouseRelease && ev.releasesLeft()
		// A press, or motion without a button, means that the release before it got lost.
		lost := ev.Action == MousePress && ev.Button == MouseLeft || ev.Action == MouseMove
		if lost || !isNodeMounted(e.host.Root, e.host.Portals, captured) {
			captured = nil
		}
		if captured == nil || released {
			e.letGo(heldInput{})
		}
		if captured != nil {
			e.showMouseShape(captured)
		} else {
			e.moveHover(hitTarget, ev)
			e.showMouseShape(hitTarget)
		}

		if ev.Action == MousePress {
			defer func() {
				e.mu.Lock()
				subs := e.pressSubs.snapshot(nil)
				e.mu.Unlock()
				for _, fn := range subs {
					fn(hitTarget)
				}
			}()
		}
		target := hitTarget
		if captured != nil && (ev.Action == MouseDrag || ev.Action == MouseRelease) {
			target = captured
		}
		if target == nil {
			return
		}
		me := ev
		me.stopped, me.prevented = false, false

		switch ev.Action {
		case MousePress:
			if ev.Button == MouseLeft {
				e.mu.Lock()
				e.capturedNode = target
				e.mu.Unlock()
			}
			focusable := target
			for focusable != nil && !focusable.takesFocus() {
				focusable = focusable.parent
			}
			// Focus a handler moves while answering the press was still placed by the pointer.
			e.pointerPressGID.Store(currentGoroutineID())
			func() {
				defer e.pointerPressGID.Store(0)
				placed := e.focus.placements()
				dispatchEvent(target, eventMouseDown, &me)
				// The press focuses what it hit unless a handler prevented that or moved the focus itself.
				if !me.DefaultPrevented() && e.focus.placements() == placed && isNodeMounted(e.host.Root, e.host.Portals, focusable) {
					e.focus.SetPointerFocus(focusable.props.ID)
				}
				if ev.Button == MouseLeft {
					clickEv := ev
					clickEv.stopped, clickEv.prevented = false, false
					dispatchEvent(target, eventClick, &clickEv)
				}
			}()
		case MouseRelease:
			dispatchEvent(target, eventMouseUp, &me)
			if captured != nil && released {
				e.moveHover(hitTarget, ev)
				e.showMouseShape(hitTarget)
			}
		case MouseMove, MouseDrag:
			dispatchEvent(target, eventMouseMove, &me)
		case MouseWheelUp, MouseWheelDown, MouseWheelLeft, MouseWheelRight:
			dispatchEvent(target, eventWheel, &me)
			if !me.DefaultPrevented() {
				dirX, rows := me.wheel()
				e.scrollAncestor(target, dirX, rows, 0)
			}
		}

	default:
		if e.opts.HasCaps {
			if _, ok := ev.(colorSchemeEvent); !ok || !e.opts.AutoTheme {
				return
			}
		}
		if e.probeState == nil {
			e.probeState = newProbeState(e.Capabilities())
		}
		if consumed, _ := e.probeState.applyEvent(ev); consumed {
			e.applyProbedCapabilities(e.probeState.finalize(), true)
		}
	}
}

func (e *Root) showMouseShape(n *HostNode) {
	shape := MouseShapeAuto
	for cur := n; cur != nil; cur = cur.parent {
		if cur.style.MouseShape != MouseShapeAuto {
			shape = cur.style.MouseShape
			break
		}
	}
	e.setMouseShape(shape)
}

func (e *Root) setMouseShape(shape MouseShape) {
	e.mu.Lock()
	same := shape == e.mouseShape
	e.mu.Unlock()
	// Checked before the write lock, which a frame being flushed may hold.
	if same || !e.Capabilities().MouseShapes {
		return
	}
	_ = e.whileLive(func(caps Capabilities) error {
		e.mu.Lock()
		e.mouseShape = shape
		e.mu.Unlock()
		_, err := io.WriteString(e.term, formatMouseShape(shape, caps.mouseShapeX11Names()))
		return err
	})
}

func (e *Root) moveHover(next *HostNode, ev MouseEvent) {
	e.mu.Lock()
	prev := e.hoveredNode
	e.hoveredNode = next
	e.mu.Unlock()

	if prev != next {
		if prev != nil {
			root, portals := e.host.Root, e.host.Portals
			if !isNodeMounted(root, portals, prev) {
				prev = nil
				for _, anc := range e.hoverPath {
					if isNodeMounted(root, portals, anc) {
						prev = anc
						break
					}
				}
			}
		}
		if prev != next {
			e.dispatchHoverChange(prev, next, ev)
		}
	}
	clear(e.hoverPath)
	e.hoverPath = e.hoverPath[:0]
	for n := next; n != nil; n = n.parent {
		e.hoverPath = append(e.hoverPath, n)
	}
}

func (e *Root) dispatchHoverChange(prev, next *HostNode, ev MouseEvent) {
	common := commonAncestor(prev, next)
	for n := prev; n != nil && n != common; n = n.parent {
		if fn := n.props.OnMouseLeave; fn != nil {
			fn(hoverEvent(ev, n))
		}
	}
	e.hoverScratch = e.hoverScratch[:0]
	for n := next; n != nil && n != common; n = n.parent {
		e.hoverScratch = append(e.hoverScratch, n)
	}
	for i := len(e.hoverScratch) - 1; i >= 0; i-- {
		n := e.hoverScratch[i]
		if fn := n.props.OnMouseEnter; fn != nil {
			fn(hoverEvent(ev, n))
		}
	}
	clear(e.hoverScratch)
}

func hoverEvent(ev MouseEvent, n *HostNode) *MouseEvent {
	me := ev
	me.Propagation = Propagation{Target: n, CurrentTarget: n, Phase: PhaseTarget, TimeStamp: ev.TimeStamp}
	me.LocalX = ev.X - n.contentRect.X
	me.LocalY = ev.Y - n.contentRect.Y
	if me.TimeStamp.IsZero() {
		me.TimeStamp = time.Now()
	}
	return &me
}

func commonAncestor(a, b *HostNode) *HostNode {
	if a == nil || b == nil {
		return nil
	}
	depth := func(n *HostNode) int {
		d := 0
		for ; n != nil; n = n.parent {
			d++
		}
		return d
	}
	da, db := depth(a), depth(b)
	for ; da > db; da-- {
		a = a.parent
	}
	for ; db > da; db-- {
		b = b.parent
	}
	for a != b {
		a, b = a.parent, b.parent
	}
	return a
}

func isNodeMounted(root *HostNode, portals []*HostNode, target *HostNode) bool {
	for cur := target; cur != nil; cur = cur.parent {
		if cur == root || slices.Contains(portals, cur) {
			return true
		}
	}
	return false
}

func (e *Root) focusChanged(prev, next string) {
	if prev == next {
		return
	}
	e.mu.Lock()
	e.focusQ = append(e.focusQ, focusMove{prev, next})
	e.mu.Unlock()
	e.wake()
}

func (e *Root) drainFocus() bool {
	e.mu.Lock()
	q := e.focusQ
	e.focusQ = nil
	e.mu.Unlock()
	for _, m := range q {
		var from, to *HostNode
		if m.prev != "" {
			from = findFocusedNode(e.host.Root, e.host.Portals, m.prev)
		}
		if m.next != "" {
			to = findFocusedNode(e.host.Root, e.host.Portals, m.next)
		}
		if from != nil {
			dispatchEvent(from, eventBlur, &FocusEvent{RelatedTarget: to})
		}
		if to != nil {
			dispatchEvent(to, eventFocus, &FocusEvent{RelatedTarget: from})
		}
	}
	return len(q) > 0
}
