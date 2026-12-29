package fiber

import (
	"hash/maphash"
	"slices"
)

// source records a non-hook dependency read during render: either a context
// lookup or an external [Subscription].
type source struct {
	key     any
	context bool
	value   any // Snapshot of the context value read during render.
	Subscription

	// selected overrides default change detection when this source was read
	// inside a [Render.BeginSelect]/[Render.EndSelect] block.
	selected func(again *Render) bool
}

// Subscription describes an external reactive dependency registered via
// [Render.Subscribe].
type Subscription struct {
	// Key uniquely identifies the subscribed source and must be comparable.
	// The subscription stays active as long as the component subscribes to the
	// same Key on every render.
	Key any

	// Start begins listening for external changes and returns an unsubscribe
	// function. Implementations may invoke notify at any time from any goroutine.
	Start func(notify func()) (stop func())

	// Changed reports whether the underlying value differs from the snapshot read
	// during render. It runs on the root's driver goroutine after notify is
	// triggered. A nil Changed treats every notification as a change.
	Changed func() bool

	// Urgent schedules re-renders at [PriorityUrgent] (like a [Store]); otherwise
	// changes render at [PriorityFrame].
	Urgent bool
}

// subscription tracks an active [Subscription] attached to a fiber.
type subscription struct {
	fiber  *Fiber
	key    any
	lane   lanes
	stop   func()
	ended  bool
	keep   bool // Mark bit used during commit to retain still-read subscriptions.
	queued bool // Already queued in root.inbox.checks; guarded by root.mu.
}

// provided pairs a context ID with the value supplied by an ancestor provider.
type provided struct {
	id    any
	value any
}

// Context returns the value from the nearest enclosing provider for id, or
// (nil, false) if none exists, and subscribes the component to changes.
func (r *Render) Context(id any) (value any, ok bool) {
	if r.mode != modeRender {
		return r.fiber.lookup(id, r.pass)
	}
	contexts := r.root.contexts
	for i := len(contexts) - 1; i >= 0; i-- {
		if contexts[i].id == id {
			value, ok = contexts[i].value, true
			break
		}
	}
	w := r.work
	if r.selecting == 0 {
		for i := range w.sources.items {
			if s := &w.sources.items[i]; s.context && s.key == id && s.selected == nil {
				return value, ok
			}
		}
	}
	w.mask |= contextBit(id)
	w.sources.add(source{key: id, context: true, value: value})
	return value, ok
}

// lookup walks ancestors of f to resolve context id outside an active render,
// preferring values rendered in pass (when non-zero) over committed values.
func (f *Fiber) lookup(id any, pass uint64) (value any, ok bool) {
	for ; f != nil; f = f.parent {
		if f.kind != KindProvider {
			continue
		}
		w := f.latest()
		if pass != 0 {
			if made := f.rendered(pass); made.pass == pass {
				w = made
			}
		}
		if w.elem.Type == id {
			return w.elem.Props, true
		}
	}
	return nil, false
}

// Subscribe registers an external [Subscription] for the current render so the
// component re-renders when s changes. It is a no-op outside render; static
// roots never start subscriptions.
func (r *Render) Subscribe(s Subscription) {
	if r.mode == modeRender {
		r.work.sources.add(source{key: s.Key, Subscription: s})
	}
}

// BeginSelect marks the start of a selective read whose change check will be
// supplied to [Render.EndSelect].
func (r *Render) BeginSelect() (mark int) {
	if r.mode != modeRender {
		return 0
	}
	r.selecting++
	return len(r.work.sources.items)
}

// EndSelect attaches changed to all sources read since mark. When re-checking,
// changed re-reads via again and reports whether the selected slice changed; a
// panic in changed is treated as a change so the component re-renders.
func (r *Render) EndSelect(mark int, changed func(again *Render) bool) {
	if r.mode != modeRender {
		return
	}
	r.selecting--
	added := r.work.sources.items[mark:]
	for i := range added {
		added[i].selected = changed
	}
}

// hasChanged reports whether source s changed for f since its last render.
// A non-zero pass checks against providers already rendered in that pass.
func (r *Root) hasChanged(f *Fiber, s *source, pass uint64) (changed bool) {
	defer func() {
		if recover() != nil {
			changed = true // Re-render to surface the panic through normal error handling.
		}
	}()
	switch {
	case s.selected != nil:
		return s.selected(&Render{root: r, fiber: f, mode: modeCheck, pass: pass})
	case s.context:
		value, _ := f.lookup(s.key, pass)
		return !Equal(value, s.value)
	}
	return s.Changed == nil || s.Changed()
}

// sourcesChanged reports whether any source read by current has changed in the active pass.
func (r *Root) sourcesChanged(current *work) bool {
	for i := range current.sources.items {
		if r.hasChanged(current.node, &current.sources.items[i], r.pass) {
			return true
		}
	}
	return false
}

var contextSeed = maphash.MakeSeed()

// contextBit maps a context ID to a bloom-filter bit in a fiber's context mask.
func contextBit(id any) uint64 { return 1 << (maphash.Comparable(contextSeed, id) & 63) }

// propagate marks descendants of provider w that read its context (stopping at
// shadowing providers) so bailed-out intermediate fibers do not block updates.
func (r *Root) propagate(w *work) {
	id := w.elem.Type
	r.propagateTo(w, w.node, id, contextBit(id))
}

func (r *Root) propagateTo(w *work, provider *Fiber, id any, bit uint64) {
	for ch := w.child; ch != nil; ch = ch.sibling {
		f := ch.node
		if (ch.mask|ch.childMask)&bit == 0 || f.kind == KindProvider && ch.elem.Type == id {
			continue
		}
		if ch.mask&bit != 0 && slices.ContainsFunc(ch.sources.items, func(s source) bool {
			return s.context && s.key == id && r.hasChanged(f, &s, r.pass)
		}) {
			f.each(func(w *work) { w.lanes |= r.wipLanes })
			for p := f.parent; p != provider; p = p.parent {
				p.each(func(w *work) { w.childLanes |= r.wipLanes })
			}
		}
		if ch.childMask&bit != 0 {
			r.propagateTo(ch, provider, id, bit)
		}
	}
}

// subscribe reconciles f's active subscriptions with the sources read in its latest render.
func (r *Root) subscribe(f *Fiber) {
	if r.config.Static {
		return
	}
	items := f.current.sources.items
	for i := range items {
		s := &items[i]
		if s.context {
			continue
		}
		known := slices.IndexFunc(f.subs, func(sub *subscription) bool { return sub.key == s.key })
		if known >= 0 {
			// Re-check in case the value changed between render and commit.
			f.subs[known].keep = true
			r.check(f.subs[known])
			continue
		}
		sub := &subscription{fiber: f, key: s.key, lane: defaultLane, keep: true}
		if s.Urgent {
			sub.lane = syncLane
		}
		f.subs = append(f.subs, sub)
		r.guard(f, func() { sub.stop = s.Start(func() { r.notify(sub) }) })
		r.check(sub) // Guard against changes between render and Start.
	}
	f.subs = slices.DeleteFunc(f.subs, func(sub *subscription) bool {
		if !sub.keep {
			r.unsubscribe(sub)
		}
		gone := !sub.keep
		sub.keep = false
		return gone
	})
}

func (r *Root) unsubscribeAll(f *Fiber) {
	for _, sub := range f.subs {
		r.unsubscribe(sub)
	}
	clear(f.subs)
	f.subs = f.subs[:0]
}

func (r *Root) unsubscribe(sub *subscription) {
	sub.ended = true
	r.guard(sub.fiber, sub.stop)
}

// notify queues sub in the root inbox to check for changes on the driver goroutine.
func (r *Root) notify(sub *subscription) {
	currentScope().touch(r)
	r.mu.Lock()
	queued := sub.queued
	if !queued {
		sub.queued = true
		r.inbox.checks = append(r.inbox.checks, sub)
		r.interrupted.Store(true)
	}
	r.mu.Unlock()
	if !queued {
		r.config.Wake()
	}
}

// check schedules a forced re-render of sub.fiber if any source matching sub.key has changed.
func (r *Root) check(sub *subscription) {
	f := sub.fiber
	if sub.ended || f.unmounted {
		return
	}
	items := f.current.sources.items
	for i := range items {
		if s := &items[i]; !s.context && s.key == sub.key && r.hasChanged(f, s, 0) {
			r.postSchedule(schedule{fiber: f, lane: sub.lane, force: true})
			return
		}
	}
}
