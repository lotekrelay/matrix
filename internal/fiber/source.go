package fiber

import (
	"hash/maphash"
	"slices"
)

// source is something that a component has read and that is no hook: a context, or whatever [Render.Subscribe] was
// called for.
type source struct {
	key     any
	context bool
	value   any // Value of a context.
	Subscription

	// selected has the place of all other ways to tell whether the value has changed, for what is read under a
	// selector.
	selected func(again *Render) bool
}

// Subscription is how a component keeps up with something outside of the tree.
type Subscription struct {
	// Key is the identity of what the component reads. It must be comparable. As long as the component reads something
	// of the same Key in every render, it stays subscribed.
	Key any

	// Start subscribes. From then on notify may be called at any time and from any goroutine.
	Start func(notify func()) (stop func())

	// Changed reports whether the value is another one now than it was when the component read it. It is called on the
	// goroutine that drives the root, after notify was. Nil always reports true.
	Changed func() bool

	// Urgent renders a change at once, as that of a store. Otherwise it belongs into the next frame.
	Urgent bool
}

// subscription is a [Subscription] that has started.
type subscription struct {
	fiber  *Fiber
	key    any
	lane   lanes
	stop   func()
	ended  bool
	keep   bool // A component that has just rendered still reads it.
	queued bool // It is in the inbox. Guarded by the root.
}

// provided is the value that a provider has for what is inside of it.
type provided struct {
	id    any
	value any
}

// Context returns the value that the nearest provider of the context id has for the component, or false if there is
// none around it. The component renders again when that changes.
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

// lookup returns the value of a context at f, outside of what renders. It takes what pass has provided already, or else
// what is on the screen.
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

// Subscribe has the component render again when what s describes has changed, for as long as it calls this in every
// render. Outside of a render it does nothing, and in a static root nothing starts.
func (r *Render) Subscribe(s Subscription) {
	if r.mode == modeRender {
		r.work.sources.add(source{key: s.Key, Subscription: s})
	}
}

// BeginSelect begins to read something of which only a part matters. What it returns is for [Render.EndSelect].
func (r *Render) BeginSelect() (mark int) {
	if r.mode != modeRender {
		return 0
	}
	r.selecting++
	return len(r.work.sources.items)
}

// EndSelect tells how to find out whether the part that matters has changed: changed reads it once more, with again. If
// it panics, as when something has failed since, that counts as a change.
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

// hasChanged reports whether s has another value for f now than when f read it. A pass other than zero is the render in
// which that is asked.
func (r *Root) hasChanged(f *Fiber, s *source, pass uint64) (changed bool) {
	defer func() {
		if recover() != nil {
			changed = true // Rendering finds out what is wrong.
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

// sourcesChanged reports whether something that current has read has another value in the render that is going on.
func (r *Root) sourcesChanged(current *work) bool {
	for i := range current.sources.items {
		if r.hasChanged(current.node, &current.sources.items[i], r.pass) {
			return true
		}
	}
	return false
}

var contextSeed = maphash.MakeSeed()

// contextBit returns the bit of a context in the masks of fibers. Several contexts can have the same.
func contextBit(id any) uint64 { return 1 << (maphash.Comparable(contextSeed, id) & 63) }

// propagate marks everything inside of the provider w that reads its context and does not get it from another provider,
// so that nothing in between that is left as it is keeps it from rendering.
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

// subscribe brings the subscriptions of a component that has rendered in line with what it reads now.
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
			// It may have changed since this render has read it, to what the one before had.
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
		r.check(sub) // It can have changed since it was read.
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

// unsubscribeAll ends all subscriptions of f.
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

// notify leaves sub in the inbox, to find out later whether its component has to render.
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

// check renders the component of sub again if what it reads has changed.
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
