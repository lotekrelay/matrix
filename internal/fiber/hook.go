package fiber

import (
	"errors"
	"slices"
	"sync"
)

// Render is one render of one component, or a way to read what a component could read. In a render it has the hooks.
type Render struct {
	root  *Root
	fiber *Fiber
	mode  renderMode
	ctx   any    // The *state.Ctx around it.
	pass  uint64 // For modeCheck: the render in which the question comes up, if any.

	work      *work
	previous  []Hook // Hooks of the last time, unless mounting.
	index     int    // Number of hooks that were called, unless mounting.
	mounting  bool
	changed   bool // Some state is another than the last time.
	again     bool // The component has set its own state while rendering.
	selecting int  // Number of selectors that it is reading for.
}

type renderMode uint8

const (
	modeOver   renderMode = iota // The component has returned.
	modeRender                   // A component is rendering.
	modePeek                     // An event handler reads something.
	modeCheck                    // The root finds out whether something that was read has changed.
)

var (
	errOver       = errors.New("state: a Ctx was used after its component has returned")
	errMoreHooks  = errors.New("state: more hooks than in the render before; call them in the same order every time")
	errFewerHooks = errors.New("state: fewer hooks than in the render before; call them in the same order every time")
	errOtherHook  = errors.New("state: another hook than in the render before; call them in the same order every time")
	errEndless    = errors.New("state: a component keeps setting its own state while rendering")
	errCascade    = errors.New("state: layout effects keep setting state, each time after another render")
)

// maxRepeats is how often a component may set its own state while rendering, and how many renders in a row layout
// effects may ask for.
const (
	maxRepeats = 25
	maxNested  = 50
)

// Root returns the root that the component is in.
func (r *Render) Root() *Root { return r.root }

// Fiber returns the component, or for a peek the fiber that it was made for, which may be nil.
func (r *Render) Fiber() *Fiber { return r.fiber }

// Peek reports whether this is not a render but a look from an event handler. Whatever is read then gives the latest
// value that there is.
func (r *Render) Peek() bool { return r.mode == modePeek }

// Peek returns a Render to read what a component at f could, or at the top of the tree if f is nil. It subscribes to
// nothing and does not suspend. For a nil f any goroutine may call it.
func (r *Root) Peek(f *Fiber) *Render { return &Render{root: r, fiber: f, mode: modePeek} }

// NewCtx returns a new *state.Ctx around r. Package state sets it, as nothing else can make one.
var NewCtx func(r *Render) any

// Ctx returns the *state.Ctx around r.
func (r *Render) Ctx() any {
	if r.ctx == nil {
		r.ctx = NewCtx(r)
	}
	return r.ctx
}

func (r *Render) mustRender() {
	if r.mode != modeRender {
		panic(errOver)
	}
}

// AddDebugValue labels the component for [Fiber.DebugValues].
func (r *Render) AddDebugValue(value any) {
	r.mustRender()
	r.work.debug = append(r.work.debug, value)
}

// HookKind is what a [Hook] is for. A component must use the same kinds in the same order every time.
type HookKind uint8

// Kinds of hooks.
const (
	HookState      HookKind = iota // State behind a [Queue].
	HookOptimistic                 // Changes laid over a value, behind a [Queue].
	HookMemo                       // A value that is kept.
	HookEffect                     // An effect.
	HookEvent                      // An effect event.
	HookDeferred                   // A deferred value.
)

// Hook is what a component remembers from one call of a hook function to the same one in the next render.
type Hook struct {
	State any // The current value, for the function that owns the hook.

	kind  HookKind
	base  any    // For state: the value before the first update that was left out. For an event: the new function.
	queue *Queue // For state.
}

// Hook returns the next hook of the component and whether it is new. The pointer is valid until the next hook.
func (r *Render) Hook(kind HookKind) (h *Hook, mount bool) {
	r.mustRender()
	hooks := &r.work.hooks
	if r.mounting {
		return hooks.add(Hook{kind: kind}), true
	}
	if r.index == len(r.previous) {
		panic(errMoreHooks)
	}
	previous := &r.previous[r.index]
	r.index++
	if previous.kind != kind {
		panic(errOtherHook)
	}
	return hooks.add(*previous), false
}

// Reducer makes the next state out of the one before and an action. A named function type can implement it, so that it
// needs no closure.
type Reducer interface {
	Reduce(prev, action any) any
}

// count is a [Reducer] that adds up ints.
type count struct{}

func (count) Reduce(prev, action any) any { return prev.(int) + action.(int) }

// Queue has the updates of one state until they are in the tree. Any goroutine may use it.
type Queue struct {
	dispatcher any // What the hook function returns to set the state.

	root    *Root
	fiber   *Fiber
	replace bool // An action is the next state itself.
	sums    bool // The order of updates does not matter, so transitions with one do not depend on each other.

	// Guarded by the root.

	pending  []update
	rendered any    // The state in the tree.
	version  uint64 // Goes up with every change of the two above.
	dead     bool

	// Of the render that is going on.

	inPass    bool
	processed int // Number of updates that the render has seen.
	catchUp   bool
	next      any
}

type update struct {
	action any
	lane   lanes  // Lane to render it in, or none if that has been done.
	revert lanes  // For an optimistic update: lane that takes it back.
	seq    uint64 // Number among all updates of the root.
	pass   uint64 // For an update that a component made of itself while rendering: the render that it belongs to.
}

// MountState makes h a state that starts at initial. A nil reducer has each action replace the state.
func (r *Render) MountState(h *Hook, initial any, reducer Reducer) *Queue {
	_, sums := reducer.(count)
	h.queue = &Queue{root: r.root, fiber: r.fiber, replace: reducer == nil, sums: sums, rendered: initial}
	h.State, h.base = initial, initial
	return h.queue
}

// State brings h up to date with the updates that belong into this render.
func (r *Render) State(h *Hook, reducer Reducer) { r.root.process(&r.changed, r.work, h, reducer) }

// applies reports whether a render of l includes what was updated in lane as number seq. In what was hidden, that is
// the case as well if the rest of the tree has it already.
func (r *Root) applies(lane lanes, seq uint64, catchUp bool) bool {
	return lane&^r.wipLanes == noLanes || catchUp && seq <= r.committedSeq[lane.index()]
}

// see returns a copy of the updates in q that this render may see, and adds the lanes of the others to w. The copy is
// only valid until the next call.
func (r *Root) see(q *Queue, w *work) []update {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(q.pending) == 0 {
		return nil
	}
	q.pending = slices.DeleteFunc(q.pending, func(u update) bool { return u.pass != 0 && u.pass != r.pass })
	n := len(q.pending)
	// Updates that came in after the render had begun wait for the next one, so that all of the tree shows the same.
	for ; n > 0 && q.pending[n-1].seq > r.passSeqStart; n-- {
		w.lanes |= q.pending[n-1].lane | q.pending[n-1].revert
	}
	r.updates = append(r.updates[:0], q.pending[:n]...)
	return r.updates
}

// saw notes that the render has seen n updates of q and come to state.
func (r *Root) saw(q *Queue, n int, state any) {
	q.processed, q.next, q.catchUp = n, state, len(r.laneStack) > 0
	if !q.inPass {
		q.inPass = true
		r.passQueues = append(r.passQueues, q)
	}
}

func (r *Root) process(changed *bool, w *work, h *Hook, reducer Reducer) {
	q := h.queue
	updates := r.see(q, w)
	if len(updates) == 0 {
		return
	}
	catchUp := len(r.laneStack) > 0
	state, base := h.base, h.base
	skipped := false
	for i := range updates {
		u := &updates[i]
		if !r.applies(u.lane, u.seq, catchUp) {
			if !skipped {
				skipped, base = true, state
			}
			w.lanes |= u.lane
			continue
		}
		if reducer == nil {
			state = u.action
		} else {
			state = reducer.Reduce(state, u.action)
		}
	}
	if !skipped {
		base = state
	}
	if !Equal(h.State, state) {
		*changed = true
	}
	h.State, h.base = state, base
	r.saw(q, len(updates), state)
	clear(updates)
}

// optimistic returns value with the updates in the queue of the next hook laid over it, and that queue.
func (r *Render) optimistic(value any, reducer Reducer) (any, *Queue) {
	h, mount := r.Hook(HookOptimistic)
	if mount {
		h.queue = &Queue{root: r.root, fiber: r.fiber}
		h.State = value
		return value, h.queue
	}
	root, q := r.root, h.queue
	updates := root.see(q, r.work)
	catchUp := len(root.laneStack) > 0
	for i := range updates {
		u := &updates[i]
		if root.applies(u.revert, u.seq, catchUp) {
			continue
		}
		r.work.lanes |= u.revert
		value = reducer.Reduce(value, u.action)
	}
	if len(updates) > 0 {
		root.saw(q, len(updates), nil)
		clear(updates)
	}
	if !Equal(h.State, value) {
		h.State = value
		r.changed = true
	}
	return value, q
}

// deferred returns value, or the one before if this render is urgent. That is then followed by another render, which
// gives way to anything else. With start, the first value is initial.
func (r *Render) deferred(value, initial any, start bool) any {
	h, mount := r.Hook(HookDeferred)
	lanes := r.root.wipLanes
	switch {
	case mount && (!start || lanes == deferredLane):
		h.State = value
	case mount:
		h.State = initial
	}
	if Equal(h.State, value) {
		return h.State
	}
	if r.root.config.Static {
		return h.State
	}
	if mount || lanes&blockingLanes != noLanes {
		r.work.lanes |= deferredLane
		return h.State
	}
	h.State = value
	r.changed = true
	return value
}

// commitQueue drops the updates of q that are in the tree now. The caller must hold r.mu.
func (r *Root) commitQueue(q *Queue) {
	kept := q.pending[:0]
	skipped := false
	for i, u := range q.pending {
		switch {
		case i >= q.processed:
		case u.revert != noLanes:
			if r.applies(u.revert, u.seq, q.catchUp) {
				continue
			}
		case !r.applies(u.lane, u.seq, q.catchUp):
			skipped = true
		case !skipped:
			continue
		default:
			// It has to be applied again, after the one that was left out.
			u.lane, u.pass = noLanes, 0
		}
		kept = append(kept, u)
	}
	clear(q.pending[len(kept):])
	q.pending = kept
	q.rendered = q.next
	q.version++
	q.inPass, q.next = false, nil
}

// dropQueues forgets that the render has processed queues, but for the first n of them.
func (r *Root) dropQueues(n int) {
	for _, q := range r.passQueues[n:] {
		q.inPass, q.next = false, nil
	}
	clear(r.passQueues[n:])
	r.passQueues = r.passQueues[:n]
}

// Dispatch updates the state by action, in the lane that this goroutine is in. If the component has gone, it does
// nothing.
func (q *Queue) Dispatch(action any) {
	r, s := q.root, currentScope()
	if s != nil && s.root == r && s.owner == q.fiber && s.kind == scopeRender && r.render.mode == modeRender {
		r.updateRendering(q, action)
		return
	}
	if q.replace && r.isState(q, action) {
		return
	}
	r.enqueue(q, s, update{action: action, lane: s.lane(r)})
}

// overlay lays action over the value of an optimistic state, until the transition that this goroutine is in shows. If
// it is in none, that is a moment.
func (q *Queue) overlay(action any) {
	r, s := q.root, currentScope()
	var revert lanes
	if in := s.deciding(); in != nil && in.kind == scopeTransition {
		revert = in.transition.lane(r)
	} else {
		r.mu.Lock()
		revert = r.claimLane()
		r.mu.Unlock()
	}
	r.enqueue(q, s, update{action: action, lane: syncLane, revert: revert})
}

// count adds one to q, which has [count] as its reducer, until t shows.
func (q *Queue) count(s *scope, t *Transition) {
	q.root.enqueue(q, s, update{action: 1, lane: s.urgentLane()})
	q.root.enqueue(q, s, update{action: -1, lane: t.lane(q.root)})
}

// isState reports whether q has nothing else to do than to stay at state.
func (r *Root) isState(q *Queue, state any) bool {
	r.mu.Lock()
	idle, rendered, version := len(q.pending) == 0 && !q.dead, q.rendered, q.version
	r.mu.Unlock()
	if !idle || !Equal(rendered, state) {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return q.version == version
}

func (r *Root) enqueue(q *Queue, s *scope, u update) {
	if s != nil && s.kind == scopeLayout && s.root == r {
		if r.nested > maxNested {
			panic(errCascade)
		}
		r.cascading = true
	}
	r.mu.Lock()
	if q.dead {
		r.mu.Unlock()
		return
	}
	r.seq++
	u.seq = r.seq
	q.pending = append(q.pending, u)
	q.version++
	l := u.lane | u.revert
	r.inbox.schedules = append(r.inbox.schedules, schedule{fiber: q.fiber, lane: l})
	wake := r.marked(l)
	if u.lane&transitionLanes != noLanes && !q.sums {
		var together lanes
		for i := range q.pending {
			together |= q.pending[i].lane & transitionLanes
		}
		r.entangle(together)
	}
	r.mu.Unlock()
	s.touch(r)
	if wake {
		r.config.Wake()
	}
}

// updateRendering updates the state of the component that is rendering, which then renders again before anything else.
func (r *Root) updateRendering(q *Queue, action any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	at := slices.IndexFunc(q.pending, func(u update) bool { return u.seq > r.passSeqStart })
	if at < 0 {
		at = len(q.pending)
	}
	q.pending = slices.Insert(q.pending, at, update{action: action, pass: r.pass})
	q.version++
	r.render.again = true
}

// kill has q ignore everything from now on. The caller must hold r.mu.
func (q *Queue) kill() {
	q.dead = true
	clear(q.pending)
	q.pending = nil
	q.version++
}

// Event is the function behind an effect event, which is the one of the last render that is in the tree.
type Event struct {
	stable any // What the hook function returns.

	mu     sync.Mutex
	latest any
}

// Latest returns the function to call.
func (e *Event) Latest() any {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.latest
}

func (e *Event) set(fn any) {
	e.mu.Lock()
	e.latest = fn
	e.mu.Unlock()
}

// Event returns the effect event of the next hook, which is fn once this render is in the tree, and whether it is new.
func (r *Render) Event(fn any) (e *Event, mount bool) {
	h, mount := r.Hook(HookEvent)
	if mount {
		h.State = &Event{latest: fn}
	}
	h.base = fn
	r.work.flags |= flagEvent
	return h.State.(*Event), mount
}
