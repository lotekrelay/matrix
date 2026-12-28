package fiber

import "time"

// Fiber is a mounted element. It stays the same from one render to the next, for as long as elements of the same thing
// come to its place.
type Fiber struct {
	root   *Root
	parent *Fiber
	kind   Kind
	key    string
	mode   mode
	owner  *Owner // Component that made the element.
	self   *Owner // For a component: itself, as the owner of what it renders.

	first   work  // One version of it.
	second  *work // The other one, once it has rendered again.
	current *work // The version that is on the screen, or nil if that has not come yet.

	instance  any    // Instance of the host, for a host element and a portal.
	hidden    bool   // The host was told to hide the instance.
	detach    func() // Detaches the ref.
	attached  bool   // The ref is attached.
	subs      []*subscription
	unmounted bool

	forced     bool   // The suspense list around it has it show its fallback.
	mountedIn  uint64 // Pass whose commit has mounted it.
	shownIn    uint64 // Pass whose commit has last shown it, for hidden children.
	syncedIn   uint64 // Pass whose commit has last set the children of the instance.
	view       *View  // The view of it, during an animated commit.
	insideView bool   // Something in it changed in this commit, for a view transition.
}

// mode is what elements around a fiber have asked for.
type mode uint8

const (
	modeStrict mode = 1 << iota
	modeProfile
)

// flags tell a commit what there is to do for a fiber.
type flags uint16

const (
	flagPlacement  flags = 1 << iota // It is new among its siblings, or in another place.
	flagUpdate                       // The host, a profiler or a suspense list has something to do.
	flagDeletion                     // Children have gone.
	flagVisibility                   // Its children are hidden now, or no longer are.
	flagRef                          // The ref is another one.
	flagEffect                       // It has effects to run.
	flagInsertion                    // Some of them are insertion effects.
	flagEvent                        // It has effect events to bring up to date.
	flagSources                      // It has rendered, and may use other sources.
	flagCaptured                     // It shows a fallback because of this render.

	flagCapture  // Something inside of it has suspended.
	flagRendered // The function of a component was called.

	flagPortal // It is a portal. This flag and the next one stay.
	flagView   // It is a view transition.

	staticFlags = flagPortal | flagView
	commitFlags = flagCapture - 1
)

// work is one version of a fiber: on the screen, or on the way to it.
type work struct {
	node    *Fiber
	elem    *Elem
	child   *work
	sibling *work
	index   int // Place among the children that were passed.
	pass    uint64

	hooks     versioned[Hook]
	sources   versioned[source]
	mask      uint64 // Bits of the contexts that it reads, to find it when one has changed.
	childMask uint64 // Those of everything inside of it.
	debug     []any

	effects   []*effect
	deletions []*Fiber

	failure   *failure // What an error boundary has caught.
	fallback  bool     // The error boundary has its fallback as its child.
	suspended bool     // The Suspense shows its fallback.
	hidden    bool     // The children are hidden.
	forever   bool     // Something inside waits for what never comes.

	lanes      lanes // Updates of it.
	childLanes lanes // Updates of everything inside of it.
	deferred   lanes // Lanes that hidden children were left out of.
	force      bool  // It must render even if neither its props nor its state are different.
	flags      flags
	childFlags flags // Those of everything inside of it.
	queueMark  int   // Number of queues that were processed before what is inside of it.

	actual   time.Duration // Time to render it and what is inside of it, this time.
	self     time.Duration // Time to render it alone, the last time.
	treeTime time.Duration // Time to render it and what is inside of it, if all of that rendered.
}

// versioned is a list that the versions of a fiber share, until one of them starts a list of its own.
type versioned[T any] struct {
	items []T
	buf   []T // Memory for the own list. It may be that of the items of the other version.
}

// renew starts an own list. The list of current stays as it is.
func (v *versioned[T]) renew(current *versioned[T]) {
	if current != nil && len(current.items) > 0 && len(v.buf) > 0 && &current.items[0] == &v.buf[0] {
		v.buf, current.buf = current.buf, v.buf
	}
	clear(v.buf)
	v.items = v.buf[:0]
}

func (v *versioned[T]) add(item T) *T {
	v.items = append(v.items, item)
	if len(v.items) > len(v.buf) {
		v.buf = v.items
	}
	return &v.items[len(v.items)-1]
}

// Root returns the root of the tree.
func (f *Fiber) Root() *Root { return f.root }

// Parent returns the fiber around f, or nil at the top. That of what is in a portal is the portal.
func (f *Fiber) Parent() *Fiber { return f.parent }

// Kind returns the kind of the element.
func (f *Fiber) Kind() Kind { return f.kind }

// Elem returns the element that is on the screen, or nil before that.
func (f *Fiber) Elem() *Elem {
	if f.current == nil {
		return nil
	}
	return f.current.elem
}

// Instance returns the instance of the host for a host element or a portal, and nil for anything else.
func (f *Fiber) Instance() any { return f.instance }

// HostParent returns the instance of the nearest host element around f, or nil if there is none. For what is in a
// portal that is where events go on to.
func (f *Fiber) HostParent() any {
	for p := f.parent; p != nil; p = p.parent {
		if p.kind == KindHost {
			return p.instance
		}
	}
	return nil
}

// Instances returns the outermost instances inside of f, in the order of the tree. Those that are hidden or in a portal
// are not among them.
func (f *Fiber) Instances() []any {
	if f.current == nil || f.unmounted {
		return nil
	}
	return appendInstances(nil, f.current)
}

func appendInstances(to []any, w *work) []any {
	switch {
	case w.hidden || w.node.kind == KindPortal:
		return to
	case w.node.kind == KindHost:
		return append(to, w.node.instance)
	}
	for ch := w.child; ch != nil; ch = ch.sibling {
		to = appendInstances(to, ch)
	}
	return to
}

// Mounted reports whether f is in the tree.
func (f *Fiber) Mounted() bool { return f.current != nil && !f.unmounted }

// Visible reports whether f is in the tree and nothing around it hides it.
func (f *Fiber) Visible() bool {
	if !f.Mounted() {
		return false
	}
	for p := f; p != nil; p = p.parent {
		if p.current.hidden {
			return false
		}
	}
	return true
}

// DebugValues returns the labels that the component gave its hooks.
func (f *Fiber) DebugValues() []any {
	if f.current == nil {
		return nil
	}
	return f.current.debug
}

// ComponentStack returns what f is in, with itself, from the innermost out.
func (f *Fiber) ComponentStack() string {
	var frames Owner
	last := &frames
	for ; f != nil; f = f.parent {
		w := f.latest()
		if name := w.elem.displayName(); name != "" {
			last.parent = &Owner{name: name, pc: w.elem.PC}
			last = last.parent
		}
	}
	return frames.parent.stack()
}

// OwnerStack returns the components that created f, from the innermost out.
func (f *Fiber) OwnerStack() string { return f.owner.stack() }

// latest returns the version that is on the screen, or the only one.
func (f *Fiber) latest() *work {
	if f.current != nil {
		return f.current
	}
	return &f.first
}

// rendered returns the version that was made in pass.
func (f *Fiber) rendered(pass uint64) *work {
	if f.second != nil && f.second.pass == pass {
		return f.second
	}
	return &f.first
}

// each calls fn with all versions of f.
func (f *Fiber) each(fn func(w *work)) {
	fn(&f.first)
	if f.second != nil {
		fn(f.second)
	}
}

// newFiber returns a fiber for el, with a version that has still to render.
func (r *Root) newFiber(parent *Fiber, el *Elem) *work {
	f := &Fiber{root: r, parent: parent, kind: el.Kind, key: el.Key, mode: parent.mode, owner: el.Owner}
	w := &f.first
	w.node, w.elem, w.pass = f, el, r.pass
	switch el.Kind {
	case KindComponent:
		f.self = &Owner{name: el.displayName(), pc: el.PC, parent: el.Owner}
	case KindStrictMode:
		f.mode |= modeStrict
	case KindProfiler:
		f.mode |= modeProfile
	case KindPortal:
		w.flags = flagPortal
	case KindViewTransition:
		w.flags = flagView
	}
	return w
}

// nextVersion returns a version of a mounted fiber to render, for el, which starts out as a copy of the current one.
func (r *Root) nextVersion(current *work, el *Elem) *work {
	f := current.node
	w := &f.first
	if w == current {
		if f.second == nil {
			f.second = new(work)
		}
		w = f.second
	}
	clear(w.effects)
	clear(w.deletions)
	effects, deletions, hooks, sources := w.effects[:0], w.deletions[:0], w.hooks.buf, w.sources.buf
	*w = *current
	w.elem, w.pass, w.sibling = el, r.pass, nil
	w.effects, w.deletions = effects, deletions
	w.hooks.buf, w.sources.buf = hooks, sources
	w.flags, w.childFlags = current.flags&staticFlags, 0
	w.actual, w.forever = 0, false
	return w
}

// reconcile gives w a child for each of els. The children start as those of current that are of the same thing:
// pairwise while they agree, then by key, or by place for those without one.
func (r *Root) reconcile(w, current *work, els []*Elem, slots []int) *work {
	var old *work
	if current != nil {
		old = current.child
	}
	if len(els) == 1 {
		// A lone child is found wherever it was among its siblings.
		for old != nil && !matches(old, els[0], slot(slots, 0)) {
			w.delete(old.node)
			old = old.sibling
		}
	}
	var others map[childKey]*work
	var last *work
	w.child = nil
	lastPlaced := 0
	for i, el := range els {
		at := slot(slots, i)
		if old != nil && !matches(old, el, at) {
			others = make(map[childKey]*work)
			for ; old != nil; old = old.sibling {
				key := keyOf(old.node.key, old.index)
				if twin := others[key]; twin != nil {
					w.delete(twin.node)
				}
				others[key] = old
			}
		}
		was := old
		if old != nil {
			old = old.sibling
		} else if others != nil {
			key := keyOf(el.Key, at)
			was = others[key]
			delete(others, key)
		}
		var ch *work
		if was != nil && sameThing(was.elem, el) {
			ch = r.nextVersion(was, el)
			if was.index < lastPlaced {
				ch.flags |= flagPlacement
			} else {
				lastPlaced = was.index
			}
		} else {
			if was != nil {
				w.delete(was.node)
			}
			ch = r.newFiber(w.node, el)
			ch.flags |= flagPlacement
		}
		ch.index = at
		if last == nil {
			w.child = ch
		} else {
			last.sibling = ch
		}
		last = ch
	}
	for ; old != nil; old = old.sibling {
		w.delete(old.node)
	}
	if len(others) > 0 {
		// In the order of the tree, so that they are cleaned up in that.
		for ch := current.child; ch != nil; ch = ch.sibling {
			if others[keyOf(ch.node.key, ch.index)] == ch {
				w.delete(ch.node)
			}
		}
	}
	return w.child
}

// reconcileOne is [Root.reconcile] for one child, which may be nil.
func (r *Root) reconcileOne(w, current *work, el *Elem) *work {
	if el == nil {
		return r.reconcile(w, current, nil, nil)
	}
	r.single[0] = el
	child := r.reconcile(w, current, r.single[:], nil)
	r.single[0] = nil
	return child
}

type childKey struct {
	key   string
	index int
}

func keyOf(key string, index int) childKey {
	if key != "" {
		index = 0
	}
	return childKey{key, index}
}

func matches(old *work, el *Elem, at int) bool {
	return old.node.key == el.Key && (el.Key != "" || old.index == at)
}

func (w *work) delete(child *Fiber) {
	w.deletions = append(w.deletions, child)
	w.flags |= flagDeletion
}

// deleteChildren deletes all children of current, which is the version of w on the screen.
func (w *work) deleteChildren(current *work) {
	for ch := current.child; ch != nil; ch = ch.sibling {
		w.delete(ch.node)
	}
}

// adoptChildren gives w new versions of the children it has on the screen, as something inside of them has work.
func (r *Root) adoptChildren(w, current *work) *work {
	w.child = nil
	var last *work
	for old := current.child; old != nil; old = old.sibling {
		ch := r.nextVersion(old, old.elem)
		if last == nil {
			w.child = ch
		} else {
			last.sibling = ch
		}
		last = ch
	}
	return w.child
}
