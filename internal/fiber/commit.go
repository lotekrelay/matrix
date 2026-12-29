package fiber

import "slices"

// commit holds work lists passed between commit phases. Passive effects and
// their cleanups remain queued until [Root.FlushEffects].
type commit struct {
	insertion       []*effect
	layout          []*effect
	layoutCleanups  []cleanup
	passive         []*effect
	passiveCleanups []cleanup

	parents     []*Fiber // Host, portal, and root fibers whose child list changed.
	released    []any    // Unmounted host instances to release.
	refs        []*Fiber // Fibers with refs to attach.
	subscribers []*Fiber // Components whose external subscriptions may have changed.
	caught      []*Fiber // Error boundaries that caught an error in this commit.
	lists       []*Fiber // Suspense lists whose reveal order needs updating.
	profilers   []*Fiber // Profilers with render measurements to report.
	children    []any    // Scratch slice for assembling host child lists.
}

// place tracks inherited visibility and view-transition context during commit traversal.
type place struct {
	hidden  bool   // Inside a hidden Suspense or Activity subtree.
	covered bool   // Hidden with no already-hidden ancestor host instance above this fiber.
	view    *Fiber // Nearest enclosing view transition fiber.
}

// commitRoot applies the finished work tree to the host and runs commit-phase effects.
func (r *Root) commitRoot() {
	finished, done := r.wipRoot, r.wipLanes
	nested := r.cascading && done&syncLane != noLanes
	if nested {
		r.nested++
	} else {
		r.nested = 0
	}
	r.cascading = false
	recovered := r.recovered

	r.mu.Lock()
	for _, q := range r.passQueues {
		r.commitQueue(q)
	}
	types := r.takeTypes(done)
	r.mu.Unlock()
	clear(r.passQueues)
	r.passQueues = r.passQueues[:0]

	r.scope.kind = scopeLayout
	c := &r.commit
	r.prepare(finished)
	r.runEffects(c.insertion)
	drop(&c.insertion)
	views := r.beforeViews(finished, done, types)
	r.mutate(finished, place{})
	adopt(finished)
	r.changeChildren()
	r.host.Layout()

	r.discard()
	r.mu.Lock()
	r.finishLanes(done, finished.lanes|finished.childLanes)
	r.mu.Unlock()

	r.runCleanups(c.layoutCleanups)
	drop(&c.layoutCleanups)
	for _, f := range c.refs {
		r.attach(f)
	}
	drop(&c.refs)
	for _, f := range c.subscribers {
		r.subscribe(f)
	}
	drop(&c.subscribers)
	r.runEffects(c.layout)
	drop(&c.layout)
	for _, f := range c.caught {
		r.caught(f, f.current.failure)
	}
	drop(&c.caught)
	for _, f := range c.lists {
		r.arrange(f)
	}
	drop(&c.lists)
	r.tellProfilers(nested)
	r.afterViews(views)
	if tell := r.config.OnRecoverable; tell != nil {
		for _, f := range recovered {
			tell(f.err, f.info)
		}
	}
	r.scope.kind = scopeRender
}

// drop clears and resets list while retaining its backing array.
func drop[T any](list *[]T) {
	clear(*list)
	*list = (*list)[:0]
}

// prepare updates effect events and collects insertion effects across w.
func (r *Root) prepare(w *work) {
	if w.childFlags&(flagInsertion|flagEvent) != 0 {
		for ch := w.child; ch != nil; ch = ch.sibling {
			r.prepare(ch)
		}
	}
	if w.flags&flagEvent != 0 {
		for i := range w.hooks.items {
			if h := &w.hooks.items[i]; h.kind == HookEvent {
				h.State.(*Event).set(h.base)
			}
		}
	}
	if w.flags&flagInsertion == 0 || r.config.Static {
		return
	}
	for _, e := range w.effects {
		if e.kind == EffectInsertion {
			r.stage(e)
			r.commit.insertion = append(r.commit.insertion, e)
		}
	}
}

// mutate applies tree mutations from w to the host and queues post-mutation work.
func (r *Root) mutate(w *work, at place) {
	f, current := w.node, w.node.current
	inside := at
	switch f.kind {
	case KindViewTransition:
		inside.view = f
	case KindHost, KindPortal:
		inside.covered = false
	}
	if w.hidden {
		inside.hidden, inside.covered = true, true
	}
	if current == nil {
		f.mountedIn = r.pass
	}

	for _, gone := range w.deletions {
		inside.mutated(gone.current)
		r.remove(gone)
		r.childrenChanged(f)
	}
	drop(&w.deletions)
	if w.flags&flagPlacement != 0 {
		at.mutated(w)
		r.childrenChanged(f.parent)
	}
	if w.flags&flagUpdate != 0 {
		r.update(w, at)
	}

	toggled := w.flags&flagVisibility != 0
	if toggled && w.hidden && !at.hidden {
		r.disconnect(current, f.kind == KindActivity)
	}
	if w.childFlags&commitFlags != 0 {
		for ch := w.child; ch != nil; ch = ch.sibling {
			r.mutate(ch, inside)
		}
	}
	if toggled {
		at.mutatedInside(w)
		r.cover(w, at)
		if !w.hidden {
			f.shownIn = r.pass
			if !at.hidden {
				r.reconnect(w, false)
			}
		}
	}

	if w.flags&flagCaptured != 0 && f.kind == KindErrorBoundary {
		r.commit.caught = append(r.commit.caught, f)
	}
	if !at.hidden {
		if w.flags&flagRef != 0 {
			r.detach(f)
			r.commit.refs = append(r.commit.refs, f)
		}
		if w.flags&flagSources != 0 {
			r.commit.subscribers = append(r.commit.subscribers, f)
		}
		if !r.config.Static {
			for _, e := range w.effects {
				if e.kind != EffectInsertion {
					r.stage(e)
				}
			}
		}
	}
	drop(&w.effects)
}

// update creates or updates host/portal instances and queues suspense lists and profilers.
func (r *Root) update(w *work, at place) {
	f := w.node
	switch f.kind {
	case KindHost, KindPortal:
		if f.current != nil {
			previous := f.current.elem
			if f.kind == KindPortal {
				r.host.UpdatePortal(f.instance, w.elem.Props)
			} else if r.host.Update(f.instance, previous, w.elem) && at.view != nil {
				at.view.insideView = true
			}
			return
		}
		if f.kind == KindPortal {
			f.instance = r.host.CreatePortal(f, w.elem.Props)
			r.hide(f, at.hidden)
		} else {
			f.instance = r.host.Create(f, w.elem)
			r.hide(f, at.covered)
		}
		if w.child != nil {
			r.childrenChanged(f)
		}
	case KindSuspenseList:
		if !at.hidden {
			r.commit.lists = append(r.commit.lists, f)
		}
	case KindProfiler:
		r.commit.profilers = append(r.commit.profilers, f)
	}
}

// mutated marks at.view dirty if w contains host instances outside nested portals or view transitions.
func (at place) mutated(w *work) {
	if at.view != nil && !at.view.insideView && hasInstances(w) {
		at.view.insideView = true
	}
}

func (at place) mutatedInside(w *work) {
	for ch := w.child; ch != nil; ch = ch.sibling {
		at.mutated(ch)
	}
}

// hasInstances reports whether w contains any host instance not enclosed by a portal or nested view transition.
func hasInstances(w *work) bool {
	switch w.node.kind {
	case KindHost:
		return true
	case KindPortal, KindViewTransition:
		return false
	}
	for ch := w.child; ch != nil; ch = ch.sibling {
		if hasInstances(ch) {
			return true
		}
	}
	return false
}

// remove unmounts f and its descendants, detaching refs, cleaning up effects, and queuing host releases.
func (r *Root) remove(f *Fiber) {
	w := f.latest()
	f.unmounted = true
	r.detach(f)
	r.unsubscribeAll(f)
	r.mu.Lock()
	for i := range w.hooks.items {
		if q := w.hooks.items[i].queue; q != nil {
			q.kill()
		}
	}
	r.mu.Unlock()
	for i := range w.hooks.items {
		if h := &w.hooks.items[i]; h.kind == HookEffect {
			r.cleanUp(h.State.(*effect))
		}
	}
	if f.instance != nil {
		r.commit.released = append(r.commit.released, f.instance)
	}
	for ch := w.child; ch != nil; ch = ch.sibling {
		r.remove(ch.node)
	}
}

// disconnect tears down refs and effects under a newly hidden subtree w.
// When all is true (Activity), passive effects and subscriptions are also torn
// down; otherwise (Suspense), they stay active.
func (r *Root) disconnect(w *work, all bool) {
	for ch := w.child; ch != nil; ch = ch.sibling {
		f := ch.node
		r.detach(f)
		if all {
			r.unsubscribeAll(f)
		}
		for i := range ch.hooks.items {
			h := &ch.hooks.items[i]
			if h.kind != HookEffect {
				continue
			}
			if e := h.State.(*effect); e.kind == EffectLayout || e.kind == EffectPassive && all {
				r.cleanUp(e)
			}
		}
		r.disconnect(ch, all)
	}
}

// reconnect restores refs, subscriptions, and effects under a revealed subtree w,
// stopping at nested hidden Activities. Inside a still-suspended Suspense (waiting),
// only passive effects and subscriptions are restored.
func (r *Root) reconnect(w *work, waiting bool) {
	for ch := w.child; ch != nil; ch = ch.sibling {
		f := ch.node
		if ch.hidden && f.kind == KindActivity {
			continue
		}
		r.reconnect(ch, waiting || ch.hidden)
		if !waiting {
			r.commit.refs = append(r.commit.refs, f)
			if f.kind == KindSuspenseList && !slices.Contains(r.commit.lists, f) {
				r.commit.lists = append(r.commit.lists, f)
			}
		}
		if len(ch.sources.items) > 0 {
			r.commit.subscribers = append(r.commit.subscribers, f)
		}
		if r.config.Static {
			continue
		}
		for i := range ch.hooks.items {
			h := &ch.hooks.items[i]
			if h.kind != HookEffect {
				continue
			}
			e := h.State.(*effect)
			if e.kind == EffectInsertion || e.kind == EffectLayout && waiting {
				continue
			}
			e.life.cleaned = false
			if !e.life.active && e.life.pass != r.pass {
				r.stage(e)
			}
		}
	}
}

// cover updates host visibility flags for outermost host instances and all portals under w.
func (r *Root) cover(w *work, at place) {
	f := w.node
	switch f.kind {
	case KindHost:
		r.hide(f, at.covered)
		at.covered = false
		if w.childFlags&flagPortal == 0 {
			return
		}
	case KindPortal:
		r.hide(f, at.hidden)
		at.covered = false
		if w.childFlags&flagPortal == 0 {
			return
		}
	}
	if w.hidden {
		at.hidden, at.covered = true, true
	}
	for ch := w.child; ch != nil; ch = ch.sibling {
		r.cover(ch, at)
	}
}

func (r *Root) hide(f *Fiber, hidden bool) {
	if f.hidden != hidden {
		f.hidden = hidden
		r.host.SetHidden(f.instance, hidden)
	}
}

// adopt promotes w and its updated descendants to be the committed current versions.
func adopt(w *work) {
	previous := w.node.current
	if previous == w {
		return
	}
	w.node.current = w
	if previous != nil && previous.child == w.child {
		return
	}
	for ch := w.child; ch != nil; ch = ch.sibling {
		adopt(ch)
	}
}

// childrenChanged marks the nearest enclosing host, portal, or root fiber for a child-list sync.
func (r *Root) childrenChanged(f *Fiber) {
	for ; f != nil; f = f.parent {
		switch f.kind {
		case KindHost, KindPortal, kindRoot:
			if f.syncedIn != r.pass {
				f.syncedIn = r.pass
				r.commit.parents = append(r.commit.parents, f)
			}
			return
		}
	}
}

// changeChildren syncs updated child lists to the host and releases unmounted instances.
func (r *Root) changeChildren() {
	c := &r.commit
	for _, f := range c.parents {
		if f.unmounted {
			continue
		}
		for ch := f.current.child; ch != nil; ch = ch.sibling {
			c.children = appendChildren(c.children, ch)
		}
		r.host.SetChildren(f.instance, c.children)
		drop(&c.children)
	}
	drop(&c.parents)
	for _, instance := range c.released {
		r.host.Release(instance)
	}
	drop(&c.released)
}

func appendChildren(to []any, w *work) []any {
	switch w.node.kind {
	case KindHost:
		return append(to, w.node.instance)
	case KindPortal:
		return to
	}
	for ch := w.child; ch != nil; ch = ch.sibling {
		to = appendChildren(to, ch)
	}
	return to
}

func (r *Root) attach(f *Fiber) {
	el := f.current.elem
	if f.attached || f.unmounted || el.Attach == nil {
		return
	}
	var instance any = f
	if f.kind == KindHost {
		instance = f.instance
	}
	f.attached = true
	r.runFor(f, func() { f.detach = el.Attach(instance) })
}

func (r *Root) detach(f *Fiber) {
	if !f.attached {
		return
	}
	detach := f.detach
	f.attached, f.detach = false, nil
	r.runFor(f, detach)
}

func (r *Root) tellProfilers(nested bool) {
	for _, f := range r.commit.profilers {
		w := f.current
		props := w.elem.Props.(*ProfilerProps)
		if props.OnRender == nil {
			continue
		}
		p := Profile{
			Phase: PhaseUpdate, Actual: w.actual, Base: w.treeTime, StartTime: r.passStarted, CommitTime: r.Now(),
		}
		switch {
		case f.mountedIn == r.pass:
			p.Phase = PhaseMount
		case nested:
			p.Phase = PhaseNestedUpdate
		}
		r.runFor(f, func() { props.OnRender(p) })
	}
	drop(&r.commit.profilers)
}

// arrange coordinates child Suspense boundaries in list according to its [RevealOrder].
func (r *Root) arrange(list *Fiber) {
	if list.unmounted {
		return
	}
	var boundaries []*Fiber
	var collect func(w *work)
	collect = func(w *work) {
		for ch := w.child; ch != nil; ch = ch.sibling {
			switch ch.node.kind {
			case KindSuspense:
				boundaries = append(boundaries, ch.node)
			case KindFragment:
				collect(ch)
			}
		}
	}
	collect(list.current)
	suspended := func(b *Fiber) bool { return b.current.suspended }
	waiting := func(b *Fiber) bool { return b.current.suspended && !b.forced }
	// Compute hold state for every boundary before mutating any forced flag.
	hold := make([]bool, len(boundaries))
	order, _ := list.current.elem.Props.(RevealOrder)
	for i := range boundaries {
		switch order {
		case RevealForwards:
			hold[i] = slices.ContainsFunc(boundaries[:i], suspended)
		case RevealBackwards:
			hold[i] = slices.ContainsFunc(boundaries[i+1:], suspended)
		default:
			hold[i] = slices.ContainsFunc(boundaries[:i], waiting) || slices.ContainsFunc(boundaries[i+1:], waiting)
		}
	}
	for i, b := range boundaries {
		if hold[i] == b.forced || hold[i] && b.current.suspended {
			continue
		}
		b.forced = hold[i]
		lane := retryLane
		if b.forced {
			lane = syncLane
		}
		r.postSchedule(schedule{fiber: b, lane: lane, force: true})
	}
}

// removeAll unmounts every fiber under the root and flushes all cleanups and effects.
func (r *Root) removeAll() {
	c := &r.commit
	top := r.fiber.current
	for ch := top.child; ch != nil; ch = ch.sibling {
		r.remove(ch.node)
	}
	top.child = nil
	r.mu.Lock()
	r.tree.kill()
	r.mu.Unlock()
	r.pass++
	r.childrenChanged(r.fiber)
	r.changeChildren()
	r.runCleanups(c.layoutCleanups)
	drop(&c.layoutCleanups)
	r.flushEffects()
}
