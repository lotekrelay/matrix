package fiber

import "time"

// Fiber represents a mounted UI element that persists across renders as long as
// matching elements occupy its position.
type Fiber struct {
	root   *Root
	parent *Fiber
	kind   Kind
	key    string
	mode   mode
	owner  *Owner // Component that created this element.
	self   *Owner // Owner record for elements rendered by this component.

	first   work  // Primary double-buffered work slot.
	second  *work // Alternate work slot, allocated on the first update.
	current *work // Committed version currently on screen, or nil before mount.

	instance  any    // Host instance for KindHost and KindPortal fibers.
	hidden    bool   // Whether host.SetHidden(instance, true) is currently active.
	detach    func() // Cleanup function returned by Elem.Attach.
	attached  bool   // Whether the ref is currently attached.
	subs      []*subscription
	unmounted bool

	forced     bool   // Forced to display fallback by an enclosing SuspenseList.
	mountedIn  uint64 // Pass number in which this fiber was mounted.
	shownIn    uint64 // Pass number in which a hidden subtree was last revealed.
	syncedIn   uint64 // Pass number in which host children were last synced.
	view       *View  // Active view transition state during an animated commit.
	insideView bool   // Whether any descendant mutated during this commit (for view transitions).
}

// mode holds bit flags inherited from enclosing StrictMode and Profiler fibers.
type mode uint8

const (
	modeStrict mode = 1 << iota
	modeProfile
)

// flags record side effects and structural changes pending for a fiber's commit.
type flags uint16

const (
	flagPlacement  flags = 1 << iota // Newly mounted or moved among siblings.
	flagUpdate                       // Host instance, profiler, or suspense list needs updating.
	flagDeletion                     // One or more children were removed.
	flagVisibility                   // Hidden state of children changed.
	flagRef                          // Ref changed and must be re-attached.
	flagEffect                       // One or more effects need to run.
	flagInsertion                    // Insertion effects need to run before mutation.
	flagEvent                        // Effect events need to be updated.
	flagSources                      // Component rendered and external source subscriptions may have changed.
	flagCaptured                     // Boundary captured a suspension or error in this pass.

	flagCapture  // Descendant suspended during this pass.
	flagRendered // Component render function executed in this pass.

	flagPortal // Persistent marker indicating a KindPortal fiber.
	flagView   // Persistent marker indicating a KindViewTransition fiber.

	staticFlags = flagPortal | flagView
	commitFlags = flagCapture - 1
)

// work holds one version of a fiber (either committed or in-progress).
type work struct {
	node    *Fiber
	elem    *Elem
	child   *work
	sibling *work
	index   int // Positional slot among siblings.
	pass    uint64

	hooks     versioned[Hook]
	sources   versioned[source]
	mask      uint64 // Bitmask of context IDs read by this fiber.
	childMask uint64 // Bitmask of context IDs read by descendants.
	debug     []any

	effects   []*effect
	deletions []*Fiber

	failure   *failure // Error caught by an error boundary.
	fallback  bool     // Error boundary is currently rendering its fallback.
	suspended bool     // Suspense boundary is currently showing its fallback.
	hidden    bool     // Children are hidden from display.
	forever   bool     // Descendant suspended with a nil Waiter.

	lanes      lanes // Pending update lanes on this fiber.
	childLanes lanes // Pending update lanes on descendants.
	deferred   lanes // Lanes skipped while this subtree was hidden.
	force      bool  // Bypass bailout checks on the next render.
	flags      flags
	childFlags flags // Union of flags across descendants.
	queueMark  int   // Length of Root.passQueues when entering this fiber.

	actual   time.Duration // Actual render duration for this subtree in the current pass.
	self     time.Duration // Last render duration for this fiber alone.
	treeTime time.Duration // Estimated full-subtree render duration without memoization.
}

// versioned stores a double-buffered slice shared between a fiber's two work
// versions until one version writes a new copy.
type versioned[T any] struct {
	items []T
	buf   []T // Reusable backing slice; may alias the other version's items until swapped in renew.
}

// renew resets v to an empty slice without overwriting current.items.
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

// Root returns the [Root] owning f.
func (f *Fiber) Root() *Root { return f.root }

// Parent returns f's parent fiber, or nil at the root. For nodes inside a portal, it returns the portal fiber.
func (f *Fiber) Parent() *Fiber { return f.parent }

// Kind returns f's element [Kind].
func (f *Fiber) Kind() Kind { return f.kind }

// Elem returns f's committed [Elem], or nil if f has not mounted yet.
func (f *Fiber) Elem() *Elem {
	if f.current == nil {
		return nil
	}
	return f.current.elem
}

// Instance returns the host instance for a [KindHost] or [KindPortal] fiber, or nil for other kinds.
func (f *Fiber) Instance() any { return f.instance }

// HostParent returns the host instance of the nearest enclosing [KindHost] fiber, or nil if none exists.
// For fibers inside a portal, this is the target where events bubble.
func (f *Fiber) HostParent() any {
	for p := f.parent; p != nil; p = p.parent {
		if p.kind == KindHost {
			return p.instance
		}
	}
	return nil
}

// Instances returns the outermost visible host instances under f in tree order,
// excluding hidden subtrees and portals.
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

// Mounted reports whether f is currently mounted in the tree.
func (f *Fiber) Mounted() bool { return f.current != nil && !f.unmounted }

// Visible reports whether f is mounted and not hidden by itself or any ancestor.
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

// DebugValues returns the debug values recorded by the component via [Render.AddDebugValue].
func (f *Fiber) DebugValues() []any {
	if f.current == nil {
		return nil
	}
	return f.current.debug
}

// ComponentStack returns the formatted ancestry stack starting at f and walking up to the root.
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

// OwnerStack returns the formatted stack of components that created f, from innermost to outermost.
func (f *Fiber) OwnerStack() string { return f.owner.stack() }

// latest returns f's committed work version, or its initial unmounted version.
func (f *Fiber) latest() *work {
	if f.current != nil {
		return f.current
	}
	return &f.first
}

// rendered returns the work version created in pass.
func (f *Fiber) rendered(pass uint64) *work {
	if f.second != nil && f.second.pass == pass {
		return f.second
	}
	return &f.first
}

// each calls fn on every allocated work version of f.
func (f *Fiber) each(fn func(w *work)) {
	fn(&f.first)
	if f.second != nil {
		fn(f.second)
	}
}

// newFiber allocates a new unmounted fiber and initial work node for el under parent.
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

// nextVersion prepares the alternate work slot of current's fiber for el, cloning current's state.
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

// reconcile diffs els against current's children and builds w's child list.
// It matches children sequentially while keys and slots align, then switches
// to a map keyed by explicit Key or positional slot.
func (r *Root) reconcile(w, current *work, els []*Elem, slots []int) *work {
	var old *work
	if current != nil {
		old = current.child
	}
	if len(els) == 1 {
		// Fast path for a single child: scan existing siblings without allocating a map.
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
		// Delete in tree order so cleanup hooks run in deterministic order.
		for ch := current.child; ch != nil; ch = ch.sibling {
			if others[keyOf(ch.node.key, ch.index)] == ch {
				w.delete(ch.node)
			}
		}
	}
	return w.child
}

// reconcileOne reconciles a single optional child element el.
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

// deleteChildren marks all children of current for deletion.
func (w *work) deleteChildren(current *work) {
	for ch := current.child; ch != nil; ch = ch.sibling {
		w.delete(ch.node)
	}
}

// adoptChildren clones current's children into w so traversal can descend into pending child work.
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
