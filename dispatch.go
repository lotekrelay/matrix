package matrix

import (
	"io"
	"time"
)

type mouseDispatchKind uint8

const (
	mouseClick mouseDispatchKind = iota
	mouseDown
	mouseUp
	mouseMove
	mouseWheel
)

func eventPath(target *HostNode) []*HostNode {
	var nodes []*HostNode
	for n := target; n != nil; n = n.parent {
		nodes = append(nodes, n)
	}
	for i, j := 0, len(nodes)-1; i < j; i, j = i+1, j-1 {
		nodes[i], nodes[j] = nodes[j], nodes[i]
	}
	return nodes
}

func walkEventPath(target *HostNode, visit func(n *HostNode, phase EventPhase, capture bool) (stopped bool)) {
	nodes := eventPath(target)
	for _, n := range nodes {
		phase := PhaseCapture
		if n == target {
			phase = PhaseTarget
		}
		if visit(n, phase, true) {
			return
		}
	}
	for i := len(nodes) - 1; i >= 0; i-- {
		n := nodes[i]
		phase := PhaseBubble
		if n == target {
			phase = PhaseTarget
		}
		if visit(n, phase, false) {
			return
		}
	}
}

func pickMouseHandler(h *eventHandlers, kind mouseDispatchKind, capture bool) func(*MouseEvent) {
	switch kind {
	case mouseClick:
		if capture {
			return h.OnClickCapture
		}
		return h.OnClick
	case mouseDown:
		if capture {
			return h.OnMouseDownCapture
		}
		return h.OnMouseDown
	case mouseUp:
		if capture {
			return h.OnMouseUpCapture
		}
		return h.OnMouseUp
	case mouseMove:
		if capture {
			return h.OnMouseMoveCapture
		}
		return h.OnMouseMove
	case mouseWheel:
		if capture {
			return h.OnWheelCapture
		}
		return h.OnWheel
	default:
		return nil
	}
}

func dispatchOnPath(target *HostNode, ts *time.Time, targetField, curField **HostNode, phaseField *EventPhase, stopped *bool, invoke func(n *HostNode, capture bool)) {
	if ts.IsZero() {
		*ts = time.Now()
	}
	*targetField = target
	walkEventPath(target, func(n *HostNode, phase EventPhase, capture bool) bool {
		*curField = n
		*phaseField = phase
		invoke(n, capture)
		return *stopped
	})
}

func dispatchMouseEvent(target *HostNode, ev *MouseEvent, kind mouseDispatchKind) {
	dispatchOnPath(target, &ev.TimeStamp, &ev.Target, &ev.CurrentTarget, &ev.Phase, &ev.stopped, func(n *HostNode, capture bool) {
		ev.LocalX = ev.X - n.contentRect.X
		ev.LocalY = ev.Y - n.contentRect.Y
		if fn := pickMouseHandler(&n.handlers, kind, capture); fn != nil {
			fn(ev)
		}
	})
}

func dispatchKeyEvent(target *HostNode, ev *KeyEvent) {
	dispatchOnPath(target, &ev.TimeStamp, &ev.Target, &ev.CurrentTarget, &ev.Phase, &ev.stopped, func(n *HostNode, capture bool) {
		var fn func(*KeyEvent)
		switch {
		case ev.Release && capture:
			fn = n.handlers.OnKeyUpCapture
		case ev.Release:
			fn = n.handlers.OnKeyUp
		case capture:
			fn = n.handlers.OnKeyDownCapture
		default:
			fn = n.handlers.OnKeyDown
		}
		if fn != nil {
			fn(ev)
		}
	})
}

func dispatchPasteEvent(target *HostNode, ev *PasteEvent) {
	dispatchOnPath(target, &ev.TimeStamp, &ev.Target, &ev.CurrentTarget, &ev.Phase, &ev.stopped, func(n *HostNode, capture bool) {
		fn := n.handlers.OnPaste
		if capture {
			fn = n.handlers.OnPasteCapture
		}
		if fn != nil {
			fn(ev)
		}
	})
}

func dispatchFocusEvent(target, related *HostNode, blur bool) {
	ev := &FocusEvent{RelatedTarget: related}
	dispatchOnPath(target, &ev.TimeStamp, &ev.Target, &ev.CurrentTarget, &ev.Phase, &ev.stopped, func(n *HostNode, capture bool) {
		var fn func(*FocusEvent)
		switch {
		case blur && capture:
			fn = n.handlers.OnBlurCapture
		case blur:
			fn = n.handlers.OnBlur
		case capture:
			fn = n.handlers.OnFocusCapture
		default:
			fn = n.handlers.OnFocus
		}
		if fn != nil {
			fn(ev)
		}
	})
}

// hitTest finds the topmost visible HostNode covering terminal coordinate (x, y), checking
// pre-sorted Portal overlays in descending ZIndex order before the main tree.
func hitTest(root *HostNode, portals []*HostNode, x, y int) *HostNode {
	for i := len(portals) - 1; i >= 0; i-- {
		if hit := hitTestNode(portals[i], x, y); hit != nil {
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

func (e *Root) scrollAncestor(start *HostNode, dx, dy, pageDir int) bool {
	for cur := start; cur != nil; cur = cur.parent {
		if cur.style.Overflow != OverflowScroll {
			continue
		}
		stepY := dy
		if pageDir != 0 {
			stepY = pageDir * max(1, cur.contentRect.H-1)
		}
		maxX, maxY := cur.ScrollBounds()
		nx := min(maxX, max(0, cur.scrollX+dx))
		ny := min(maxY, max(0, cur.scrollY+stepY))
		if nx == cur.scrollX && ny == cur.scrollY {
			continue
		}
		if !cur.controlledScroll {
			cur.scrollX = nx
			cur.scrollY = ny
			cur.markLayoutOnlyDirty()
			// A layer caches its scrolled children, so the cache is stale too.
			cur.paintDirty = true
			e.mu.Lock()
			e.needFrame = true
			e.mu.Unlock()
			e.wake()
		}
		if cur.handlers.OnScroll != nil {
			cur.handlers.OnScroll(ScrollOffset{X: nx, Y: ny})
		}
		return true
	}
	return false
}

func (e *Root) handleEvent(ev Event) {
	if ge, ok := isKittyStoreReply(ev); ok {
		e.queueGraphicsReply(ge)
		return
	}
	switch ev := ev.(type) {
	case ResizeEvent:
		if ev.Width <= 0 || ev.Height <= 0 {
			if ev.Resumed {
				e.handleResume()
			}
			return
		}
		e.mu.Lock()
		e.width = ev.Width
		e.height = ev.Height
		e.forceFull = true
		inline := e.renderer.Inline
		subs := e.sizeSubs.clone()
		var resumeSubs []func()
		if ev.Resumed {
			resumeSubs = e.resumeSubs.clone()
		}
		e.mu.Unlock()

		if inline {
			if ev.Resumed {
				e.renderer.resetInline()
			}
			e.renderer.resize(ev.Width, e.renderer.Back.Height)
		} else {
			e.renderer.resize(ev.Width, ev.Height)
		}
		if ev.Resumed {
			e.acknowledgeResume()
			for _, fn := range resumeSubs {
				fn()
			}
		}
		e.host.Root.markDirty()
		r := Rect{W: ev.Width, H: ev.Height}
		for _, fn := range subs {
			fn(r)
		}
		e.scheduleRootRefresh()

	case windowFocusEvent:
		e.setWindowFocused(ev.Focused)

	case clipboardEvent:
		e.deliverClipboard(ev.Text, ev.Primary)

	case KeyEvent:
		e.recordInputActivity()
		ke := ev
		ke.stopped, ke.prevented = false, false
		focusedNode := findFocusedNode(e.host.Root, e.host.Portals, e.focus.Active())
		if ke.Release {
			dispatchKeyEvent(focusedNode, &ke)
			if !ke.PropagationStopped() {
				e.mu.Lock()
				subs := e.keyUpSubs.clone()
				e.mu.Unlock()
				for i := len(subs) - 1; i >= 0 && !ke.PropagationStopped(); i-- {
					subs[i](&ke)
				}
			}
			return
		}
		dispatchKeyEvent(focusedNode, &ke)
		// A key the focused control acted on is keyboard use of that control, so its focus
		// shows even if a click put it there. Keys it lets through are the application's.
		if focusedNode != nil && (ke.PropagationStopped() || ke.DefaultPrevented()) {
			e.focus.Reveal()
		}

		e.mu.Lock()
		subs := e.keySubs.clone()
		e.mu.Unlock()
		for i := len(subs) - 1; i >= 0 && !ke.PropagationStopped(); i-- {
			subs[i](&ke)
		}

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
		dispatchPasteEvent(focusedNode, &pe)
		if activeID != "" && pe.PropagationStopped() {
			e.focus.Reveal()
		}
		if !pe.PropagationStopped() {
			e.mu.Lock()
			subs := e.pasteSubs.clone()
			e.mu.Unlock()
			for i := len(subs) - 1; i >= 0 && !pe.PropagationStopped(); i-- {
				subs[i](&pe)
			}
		}

	case MouseEvent:
		e.recordInputActivity()
		hitTarget := hitTest(e.host.Root, e.host.Portals, ev.X, ev.Y)

		e.mu.Lock()
		captured := e.capturedNode
		e.mu.Unlock()
		if captured != nil && !isNodeMounted(e.host.Root, e.host.Portals, captured) {
			captured = nil
			e.mu.Lock()
			e.capturedNode = nil
			e.mu.Unlock()
		}
		if captured != nil {
			e.showMouseShape(captured)
		} else {
			e.moveHover(hitTarget, ev)
			e.showMouseShape(hitTarget)
		}

		target := hitTarget
		if captured != nil && (ev.Action == MouseDrag || ev.Action == MouseRelease) {
			target = captured
		}
		if target == nil {
			if ev.Action == MouseRelease {
				e.mu.Lock()
				e.capturedNode = nil
				e.mu.Unlock()
			}
			return
		}
		me := ev
		me.Target = target
		me.stopped, me.prevented = false, false

		switch ev.Action {
		case MousePress:
			if ev.Button == MouseLeft {
				e.mu.Lock()
				e.capturedNode = target
				e.mu.Unlock()
			}
			for cur := target; cur != nil; cur = cur.parent {
				if cur.focusable && cur.focusID != "" {
					e.focus.SetPointerFocus(cur.focusID)
					break
				}
			}
			// Focus a handler moves while answering the press was still placed by the pointer.
			e.pointerPressGID.Store(currentGoroutineID())
			func() {
				defer e.pointerPressGID.Store(0)
				dispatchMouseEvent(target, &me, mouseDown)
				if ev.Button == MouseLeft {
					clickEv := ev
					clickEv.Target = target
					clickEv.stopped, clickEv.prevented = false, false
					dispatchMouseEvent(target, &clickEv, mouseClick)
				}
			}()
		case MouseRelease:
			e.mu.Lock()
			e.capturedNode = nil
			e.mu.Unlock()
			dispatchMouseEvent(target, &me, mouseUp)
			if captured != nil {
				e.moveHover(hitTarget, ev)
				e.showMouseShape(hitTarget)
			}
		case MouseMove, MouseDrag:
			dispatchMouseEvent(target, &me, mouseMove)
		case MouseWheelUp, MouseWheelDown, MouseWheelLeft, MouseWheelRight:
			dispatchMouseEvent(target, &me, mouseWheel)
			if !me.DefaultPrevented() {
				switch ev.Action {
				case MouseWheelUp:
					e.scrollAncestor(target, 0, -3, 0)
				case MouseWheelDown:
					e.scrollAncestor(target, 0, 3, 0)
				case MouseWheelLeft:
					e.scrollAncestor(target, -6, 0, 0)
				case MouseWheelRight:
					e.scrollAncestor(target, 6, 0, 0)
				}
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
	if e.terminalReleased.Load() {
		return
	}
	e.mu.Lock()
	same := shape == e.mouseShape
	e.mu.Unlock()
	if same {
		return
	}
	caps := e.Capabilities()
	if caps.ColorProfile == ProfilePlain || !caps.MouseShapes {
		return
	}
	if !e.lockTermWrite() {
		return
	}
	defer e.termWriteMu.Unlock()
	if e.terminalReleased.Load() {
		return
	}
	caps = e.Capabilities()
	if caps.ColorProfile == ProfilePlain || !caps.MouseShapes {
		return
	}
	e.mu.Lock()
	if shape == e.mouseShape {
		e.mu.Unlock()
		return
	}
	e.mouseShape = shape
	e.mu.Unlock()
	_, _ = io.WriteString(e.term, formatMouseShape(shape, caps.mouseShapeX11Names()))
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
		if fn := n.handlers.OnMouseLeave; fn != nil {
			fn(hoverEvent(ev, n))
		}
	}
	e.hoverScratch = e.hoverScratch[:0]
	for n := next; n != nil && n != common; n = n.parent {
		e.hoverScratch = append(e.hoverScratch, n)
	}
	for i := len(e.hoverScratch) - 1; i >= 0; i-- {
		n := e.hoverScratch[i]
		if fn := n.handlers.OnMouseEnter; fn != nil {
			fn(hoverEvent(ev, n))
		}
	}
	clear(e.hoverScratch)
}

func hoverEvent(ev MouseEvent, n *HostNode) *MouseEvent {
	me := ev
	me.Target = n
	me.CurrentTarget = n
	me.Phase = PhaseTarget
	me.LocalX = ev.X - n.contentRect.X
	me.LocalY = ev.Y - n.contentRect.Y
	me.stopped, me.prevented = false, false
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
	if target == nil {
		return false
	}
	for cur := target; cur != nil; cur = cur.parent {
		if cur == root {
			return true
		}
		for _, p := range portals {
			if cur == p {
				return true
			}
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
			dispatchFocusEvent(from, to, true)
		}
		if to != nil {
			dispatchFocusEvent(to, from, false)
		}
	}
	return len(q) > 0
}
