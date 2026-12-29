package fiber

import (
	"slices"
	"time"
)

// contentType and fallbackType are sentinel element types for synthetic Suspense wrappers.
type (
	contentType  struct{}
	fallbackType struct{}
)

// beginTimed runs [Root.beginWork] and records component render duration when profiling is enabled.
func (r *Root) beginTimed(w *work) *work {
	if w.node.mode&modeProfile == 0 || w.node.kind != KindComponent {
		return r.beginWork(w)
	}
	start := time.Now()
	next := r.beginWork(w)
	if w.flags&flagRendered != 0 {
		w.self = time.Since(start)
		w.actual = w.self
	}
	return next
}

// beginWork renders w and returns its first child to process, or nil when the
// subtree needs no work. Unchanged fibers are skipped unless descendants have pending lanes.
func (r *Root) beginWork(w *work) *work {
	f, current := w.node, w.node.current
	captured := w.flags&flagCaptured != 0
	if !captured {
		w.queueMark = len(r.passQueues)
	}
	if f.kind == kindContent || f.kind == KindActivity {
		return r.beginHideable(w, current)
	}

	same := current != nil && w.elem == current.elem && !captured
	hasWork := w.lanes&r.subtreeLanes != noLanes || w.force
	if f.kind == KindSuspense && !hasWork && same && current.suspended {
		// Pending updates inside hidden content may resolve the suspension.
		content := current.child
		hasWork = (content.lanes|content.childLanes)&r.subtreeLanes != noLanes
	}
	if !same && current != nil && !captured && w.elem.Memo && f.kind == KindComponent {
		if fail := attempt(func() error {
			same = sameChildren(current.elem, w.elem) && Equal(current.elem.Props, w.elem.Props)
			return nil
		}); fail != nil {
			return r.throw(w, fail)
		}
	}
	if same && !hasWork {
		if f.kind == KindProvider {
			r.provide(w)
		}
		return r.passOver(w, current, r.subtreeLanes)
	}

	if !captured {
		w.lanes &^= r.subtreeLanes
	}
	forced := w.force
	w.force = false
	switch f.kind {
	case KindComponent:
		return r.beginComponent(w, current, same && !forced)
	case KindProvider:
		r.provide(w)
		if current != nil && !Equal(current.elem.Props, w.elem.Props) {
			r.propagate(w)
		}
	case KindSuspense:
		return r.beginSuspense(w, current)
	case KindErrorBoundary:
		return r.beginErrorBoundary(w, current)
	case kindRoot:
		var changed bool
		top := w.hooks.items[0]
		w.hooks.renew(&current.hooks)
		h := w.hooks.add(top)
		r.process(&changed, w, h, nil)
		el, _ := h.State.(*Elem)
		return r.reconcileOne(w, current, el)
	}
	return r.reconcile(w, current, w.elem.Children, w.elem.Slots)
}

// passOver reuses w unchanged and returns its first child if any descendant has work in l.
func (r *Root) passOver(w, current *work, l lanes) *work {
	if w.childLanes&l == noLanes {
		return nil
	}
	return r.adoptChildren(w, current)
}

func (r *Root) provide(w *work) {
	r.contexts = append(r.contexts, provided{id: w.elem.Type, value: w.elem.Props})
}

// leave pops context and lane state pushed while entering w.
func (r *Root) leave(w *work) {
	switch w.node.kind {
	case KindProvider:
		n := len(r.contexts) - 1
		r.contexts[n] = provided{}
		r.contexts = r.contexts[:n]
	case kindContent, KindActivity:
		if n := len(r.laneStack) - 1; n >= 0 && r.laneStack[n] == w.node {
			r.laneStack = r.laneStack[:n]
			if n == 0 {
				r.subtreeLanes = r.wipLanes
			}
		}
	}
}

// catchUp expands subtreeLanes to allLanes so descendants of w process updates deferred while hidden.
func (r *Root) catchUp(w *work) {
	r.laneStack = append(r.laneStack, w.node)
	r.subtreeLanes = allLanes
}

// beginComponent renders a component fiber. When skippable is true, props are
// unchanged and the subtree is bypassed if state and external sources also did not change.
func (r *Root) beginComponent(w, current *work, skippable bool) *work {
	c := &r.render
	el, fail, wait := r.renderComponent(w, current)
	if fail == nil && wait == nil && w.node.mode&modeStrict != 0 {
		if current == nil {
			r.mu.Lock()
			for i := range w.hooks.items {
				if q := w.hooks.items[i].queue; q != nil {
					q.kill()
				}
			}
			r.mu.Unlock()
		}
		el, fail, wait = r.renderComponent(w, current)
	}
	changed := c.changed
	*c = Render{root: r, ctx: c.ctx}
	outside := func(s source) bool { return !s.context }
	if len(w.node.subs) == 0 && !slices.ContainsFunc(w.sources.items, outside) {
		w.flags &^= flagSources
	}
	switch {
	case wait != nil:
		return r.suspend(w, wait.on)
	case fail != nil:
		return r.throw(w, fail)
	case skippable && !changed && !r.sourcesChanged(current):
		// Preserve committed effect hooks when bailing out.
		for i := range w.hooks.items {
			if h := &w.hooks.items[i]; h.kind == HookEffect {
				h.State = current.hooks.items[i].State
			}
		}
		clear(w.effects)
		w.effects = w.effects[:0]
		w.flags &^= flagEffect | flagInsertion
		return r.passOver(w, current, r.subtreeLanes)
	}
	return r.reconcileOne(w, current, el)
}

// renderComponent invokes the component render function, repeating if it updates its own state during render.
func (r *Root) renderComponent(w, current *work) (el *Elem, fail *failure, wait *suspension) {
	f := w.node
	r.scope.owner = f
	rendering.owner.Store(f.self)
	defer func() {
		r.scope.owner = nil
		rendering.owner.Store(nil)
	}()
	c := &r.render
	for tries := 0; ; tries++ {
		next := Render{root: r, fiber: f, mode: modeRender, ctx: c.ctx, work: w}
		switch {
		case current != nil:
			next.previous = current.hooks.items
			w.hooks.renew(&current.hooks)
			w.sources.renew(&current.sources)
		case tries == 0:
			next.mounting = true
			w.hooks.renew(nil)
			w.sources.renew(nil)
		default:
			next.previous = slices.Clone(w.hooks.items)
			w.hooks.renew(nil)
			w.sources.renew(nil)
		}
		*c = next
		w.mask, w.debug = 0, nil
		clear(w.effects)
		w.effects = w.effects[:0]
		w.flags = w.flags&^(flagEffect|flagInsertion|flagEvent) | flagRendered | flagSources
		if tries == maxRepeats {
			c.mode = modeOver
			return nil, &failure{err: errEndless, thrown: true}, nil
		}
		el, fail, wait = c.call()
		c.mode = modeOver
		if !c.again || fail != nil || wait != nil {
			return el, fail, wait
		}
	}
}

// call invokes the component's Render method once, converting panics into a failure or suspension.
func (r *Render) call() (el *Elem, fail *failure, wait *suspension) {
	defer func() {
		if v := recover(); v != nil {
			if s, ok := v.(suspension); ok {
				wait = &s
			} else {
				fail = recovered(v)
			}
		}
	}()
	el = r.work.elem.Component.Render(r, r.work.elem)
	if !r.mounting && r.index < len(r.previous) {
		panic(errFewerHooks)
	}
	return el, nil, nil
}

func (r *Root) beginErrorBoundary(w, current *work) *work {
	w.fallback = w.failure != nil
	from := current
	if current != nil && current.fallback != w.fallback {
		// Unmount previous children so fallback and normal content never share state.
		w.deleteChildren(current)
		from = nil
	}
	if !w.fallback {
		return r.reconcile(w, from, w.elem.Children, w.elem.Slots)
	}
	var el *Elem
	if props := w.elem.Props.(*BoundaryProps); props.Fallback != nil {
		if fail := attempt(func() error {
			el = props.Fallback(w.failure.err, w.failure.info, r.resetBoundary(w.node, w.failure))
			return nil
		}); fail != nil {
			return r.throw(w, fail)
		}
	}
	return r.reconcileOne(w, from, el)
}

func (r *Root) beginSuspense(w, current *work) *work {
	w.suspended = w.flags&flagCaptured != 0 || w.node.forced
	content := &Elem{
		Kind: kindContent, Type: contentType{}, Props: !w.suspended, Children: w.elem.Children, Slots: w.elem.Slots,
	}
	if !w.suspended {
		return r.reconcileOne(w, current, content)
	}
	fallback := &Elem{Kind: KindFragment, Type: fallbackType{}}
	if el, _ := w.elem.Props.(*Elem); el != nil {
		fallback.Children = []*Elem{el}
	}
	return r.reconcile(w, current, []*Elem{content, fallback}, nil)
}

// beginHideable renders children of an Activity or Suspense content fiber.
// Hidden subtrees are deferred, except Activity children rendered on offscreenLane.
func (r *Root) beginHideable(w, current *work) *work {
	activity := w.node.kind == KindActivity
	captured := w.flags&flagCaptured != 0
	wasHidden := current != nil && current.hidden
	own := current == nil || w.elem != current.elem || w.lanes&r.subtreeLanes != noLanes || w.force
	w.hidden = !w.elem.Props.(bool)
	w.deferred = noLanes
	w.force = false
	w.lanes &^= r.subtreeLanes
	if current != nil && w.hidden != wasHidden {
		w.flags |= flagVisibility
	}

	if w.hidden && (!activity || captured || r.wipLanes&offscreenLane == noLanes) {
		if own && activity && !captured && !r.config.Static {
			w.lanes |= offscreenLane
		}
		w.deferred = r.wipLanes
		w.child = nil
		if current != nil {
			w.child = current.child
		}
		return nil
	}
	if w.hidden || wasHidden {
		r.catchUp(w)
	}
	if !own {
		return r.passOver(w, current, r.subtreeLanes)
	}
	return r.reconcile(w, current, w.elem.Children, w.elem.Slots)
}

// suspend pauses w until on becomes ready (or indefinitely when on is nil).
// Siblings continue rendering so concurrent loads start together; the enclosing
// boundary discards the partial subtree when it completes.
func (r *Root) suspend(w *work, on Waiter) *work {
	w.child = nil
	for p := w.node.parent; p != nil; p = p.parent {
		b := p.rendered(r.pass)
		// Hidden Activity subtrees cannot display a fallback; keep their previous output.
		if !(p.kind == KindSuspense && !b.suspended || p.kind == KindActivity && b.hidden) {
			continue
		}
		b.flags |= flagCapture
		switch {
		case on == nil:
			b.forever = true
		case r.keeps(b):
			r.await(nil, r.wipLanes, on)
		default:
			r.await(p, noLanes, on)
		}
		return nil
	}
	if on == nil {
		return r.throw(w, &failure{err: errNoSuspense, thrown: true})
	}
	r.await(nil, r.wipLanes, on)
	r.giveUp()
	return nil
}

// keeps reports whether boundary b should preserve its committed content instead of showing its fallback.
func (r *Root) keeps(b *work) bool {
	current := b.node.current
	return b.node.kind == KindSuspense && current != nil && !current.suspended && !b.forever &&
		r.wipLanes&blockingLanes == noLanes
}

// await registers a callback on on to reschedule boundary f when ready, or resume lanes l if f is nil.
func (r *Root) await(f *Fiber, l lanes, on Waiter) {
	key := wait{f, on}
	r.mu.Lock()
	before, known := r.waits[key]
	r.waits[key] = before | l
	r.mu.Unlock()
	if known {
		return
	}
	on.OnReady(key, func() {
		r.mu.Lock()
		l := r.waits[key]
		delete(r.waits, key)
		r.suspended &^= l
		r.resumed |= l
		r.mu.Unlock()
		switch {
		case f == nil:
			r.config.Wake()
		case f.kind == KindActivity:
			r.postSchedule(schedule{fiber: f, lane: offscreenLane})
		default:
			r.postSchedule(schedule{fiber: f, lane: retryLane})
		}
	})
}

// complete finishes w after its children complete. It returns true if w must
// re-render to display a fallback.
func (r *Root) complete(w *work) (again bool) {
	r.leave(w)
	if w.flags&flagCapture != 0 {
		if r.keeps(w) {
			r.giveUp()
			return false
		}
		r.recapture(w)
		r.wip = w
		return true
	}

	current := w.node.current
	if current != nil && current.child == w.child {
		w.childFlags = current.childFlags & staticFlags
	} else {
		w.childLanes, w.childFlags, w.childMask = noLanes, 0, 0
		for ch := w.child; ch != nil; ch = ch.sibling {
			w.childLanes |= ch.lanes | ch.childLanes
			w.childFlags |= ch.flags | ch.childFlags
			w.childMask |= ch.mask | ch.childMask
		}
		if w.node.kind == KindSuspenseList {
			w.flags |= flagUpdate
		}
	}
	if w.hidden && w.node.kind == kindContent && len(r.laneStack) > 0 {
		// Recompute pending lanes because this hidden subtree was skipped during a catch-up pass.
		w.childLanes = r.uncommitted(w)
	} else if w.hidden && w.deferred != noLanes {
		// Clear lanes deferred while hidden; they catch up on reveal, or via offscreenLane for Activity.
		if left := w.childLanes & w.deferred; left != noLanes {
			w.childLanes &^= left
			if w.node.kind == KindActivity && w.flags&flagCaptured == 0 && !r.config.Static {
				w.childLanes |= offscreenLane
			}
		}
	}
	if w.elem != nil && current != nil && w.elem != current.elem {
		switch w.node.kind {
		case KindHost, KindPortal:
			w.flags |= flagUpdate
		}
		if w.elem.Attach != nil || current.elem.Attach != nil {
			if !Equal(w.elem.Ref, current.elem.Ref) {
				w.flags |= flagRef
			}
		}
	} else if current == nil {
		if w.elem.Attach != nil {
			w.flags |= flagRef
		}
		if w.node.kind == KindHost || w.node.kind == KindPortal {
			w.flags |= flagUpdate
		}
	}
	if w.node.mode&modeProfile != 0 {
		r.completeProfile(w, current)
	}
	return false
}

// uncommitted returns the lanes of pending updates under w that have not been committed elsewhere in the tree.
func (r *Root) uncommitted(w *work) lanes {
	var l lanes
	for ch := w.child; ch != nil; ch = ch.sibling {
		for i := range ch.hooks.items {
			q := ch.hooks.items[i].queue
			if q == nil {
				continue
			}
			r.mu.Lock()
			for _, u := range q.pending {
				lane := u.lane
				if u.revert != noLanes {
					lane = u.revert
				}
				if lane != noLanes && u.seq > r.committedSeq[lane.index()] {
					l |= lane
				}
			}
			r.mu.Unlock()
		}
		l |= r.uncommitted(ch)
	}
	return l
}

// completeProfile aggregates render durations across w's children.
func (r *Root) completeProfile(w, current *work) {
	if current == nil || current.child != w.child {
		w.treeTime = w.self
		for ch := w.child; ch != nil; ch = ch.sibling {
			w.actual += ch.actual
			w.treeTime += ch.treeTime
		}
	}
	if w.node.kind == KindProfiler && w.childFlags&flagRendered != 0 {
		w.flags |= flagUpdate
	}
}
