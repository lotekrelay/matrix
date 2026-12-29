package fiber

import (
	"errors"
	"slices"
	"sync"
)

// Render holds the context for a single component render, or a read-only peek
// into values a component can read. Hook methods are only valid during a render.
type Render struct {
	root  *Root
	fiber *Fiber
	mode  renderMode
	ctx   any    // Cached *state.Ctx wrapper.
	pass  uint64 // Active render pass during modeCheck, or 0.

	work      *work
	previous  []Hook // Committed hooks from the prior render (nil when mounting).
	index     int    // Next hook index to read from previous.
	mounting  bool
	changed   bool // True if any hook value changed in this render.
	again     bool // True if the component updated its own state during render.
	selecting int  // Nesting depth of active selector evaluations.
}

type renderMode uint8

const (
	modeOver   renderMode = iota // Render finished; hook calls are invalid.
	modeRender                   // Component render is in progress.
	modePeek                     // Read-only lookup from an event handler or external caller.
	modeCheck                    // Re-evaluating a source to check whether its value changed.
)

var (
	errOver       = errors.New("state: a Ctx was used after its component has returned")
	errMoreHooks  = errors.New("state: more hooks than in the render before; call them in the same order every time")
	errFewerHooks = errors.New("state: fewer hooks than in the render before; call them in the same order every time")
	errOtherHook  = errors.New("state: another hook than in the render before; call them in the same order every time")
	errEndless    = errors.New("state: a component keeps setting its own state while rendering")
	errCascade    = errors.New("state: layout effects keep setting state, each time after another render")
)

// Loop guards limiting consecutive self-updates during render (maxRepeats) and
// cascading synchronous updates triggered by layout effects (maxNested).
const (
	maxRepeats = 25
	maxNested  = 50
)

// Root returns the [Root] owning this render.
func (r *Render) Root() *Root { return r.root }

// Fiber returns the rendering component's [Fiber], or the target fiber of a peek (which may be nil).
func (r *Render) Fiber() *Fiber { return r.fiber }

// Peek reports whether r is a read-only peek rather than an active render.
// Reads through a peek return the latest value without subscribing or suspending.
func (r *Render) Peek() bool { return r.mode == modePeek }

// Peek returns a read-only [Render] for reading values visible at fiber f (or
// at the root if f is nil) without subscribing or suspending. Calling Peek with
// a nil fiber is safe from any goroutine.
func (r *Root) Peek(f *Fiber) *Render { return &Render{root: r, fiber: f, mode: modePeek} }

// NewCtx wraps r in a *state.Ctx. Package state initializes this hook at startup.
var NewCtx func(r *Render) any

// Ctx returns the *state.Ctx wrapping r, creating it on first call.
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

// AddDebugValue appends a debug label visible through [Fiber.DebugValues].
func (r *Render) AddDebugValue(value any) {
	r.mustRender()
	r.work.debug = append(r.work.debug, value)
}

// HookKind identifies the type of a [Hook]. Components must invoke hooks of the
// same kinds in the same order on every render.
type HookKind uint8

// Supported [HookKind] values.
const (
	HookState      HookKind = iota // Queue-backed component state.
	HookOptimistic                 // Optimistic overlay state backed by a [Queue].
	HookMemo                       // Memoized value.
	HookEffect                     // Lifecycle effect.
	HookEvent                      // Stable effect event callback.
	HookDeferred                   // Low-priority deferred value.
)

// Hook stores per-call state persisted across renders of a component.
type Hook struct {
	State any // Current hook value managed by the hook implementation.

	kind  HookKind
	base  any    // Base state before the first skipped update (HookState), or pending callback (HookEvent).
	queue *Queue // Update queue for HookState and HookOptimistic.
}

// Hook advances to and returns the next [Hook] of the given kind, reporting
// whether the component is mounting. The returned pointer is valid until the
// next Hook call.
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

// Reducer computes the next state from prev and an action. Named function types
// can implement Reducer directly to avoid closure allocations.
type Reducer interface {
	Reduce(prev, action any) any
}

// count is a commutative integer-summing [Reducer] used for pending-run counters.
type count struct{}

func (count) Reduce(prev, action any) any { return prev.(int) + action.(int) }

// Queue buffers pending state updates for a single hook until committed.
// Queue methods are safe to call from any goroutine.
type Queue struct {
	dispatcher any // Cached setter/dispatch function returned by the hook.

	root    *Root
	fiber   *Fiber
	replace bool // True when dispatched actions directly replace the state (no reducer).
	sums    bool // True for commutative count reducers whose transitions need not entangle.

	// Guarded by root.mu.

	pending  []update
	rendered any    // Last committed state value.
	version  uint64 // Incremented on every change to pending or rendered.
	dead     bool

	// Active render-pass state (driving goroutine only).

	inPass    bool
	processed int // Number of pending updates observed by the current render pass.
	catchUp   bool
	next      any
}

type update struct {
	action any
	lane   lanes  // Target render lane, or noLanes once already applied after a skipped update.
	revert lanes  // Lane on which an optimistic update expires.
	seq    uint64 // Root-wide monotonic sequence number.
	pass   uint64 // Render pass for render-phase self-updates, or 0.
}

// MountState initializes h as a state hook starting at initial and returns its [Queue].
// When reducer is nil, dispatched actions directly replace the state.
func (r *Render) MountState(h *Hook, initial any, reducer Reducer) *Queue {
	_, sums := reducer.(count)
	h.queue = &Queue{root: r.root, fiber: r.fiber, replace: reducer == nil, sums: sums, rendered: initial}
	h.State, h.base = initial, initial
	return h.queue
}

// State applies pending queue updates eligible for the current render pass to h.
func (r *Render) State(h *Hook, reducer Reducer) { r.root.process(&r.changed, r.work, h, reducer) }

// applies reports whether an update in lane with sequence seq belongs in the
// current render pass. During a catch-up pass, updates already committed
// elsewhere in the tree also apply.
func (r *Root) applies(lane lanes, seq uint64, catchUp bool) bool {
	return lane&^r.wipLanes == noLanes || catchUp && seq <= r.committedSeq[lane.index()]
}

// see copies the updates in q visible to the current render pass into a reused
// scratch slice and records lanes of newer updates on w. The returned slice is
// valid until the next call to see.
func (r *Root) see(q *Queue, w *work) []update {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(q.pending) == 0 {
		return nil
	}
	q.pending = slices.DeleteFunc(q.pending, func(u update) bool { return u.pass != 0 && u.pass != r.pass })
	n := len(q.pending)
	// Defer updates enqueued after this pass started so the whole tree renders a consistent snapshot.
	for ; n > 0 && q.pending[n-1].seq > r.passSeqStart; n-- {
		w.lanes |= q.pending[n-1].lane | q.pending[n-1].revert
	}
	r.updates = append(r.updates[:0], q.pending[:n]...)
	return r.updates
}

// saw records that the current pass processed n updates from q and produced state.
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

// optimistic applies active optimistic overlays onto value and returns the result and its [Queue].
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

// deferred returns value, or keeps the previous value during blocking renders
// and schedules a low-priority deferred render to catch up. When start is true,
// the initial mount uses initial before deferring to value.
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

// commitQueue removes committed updates from q and updates its committed state. The caller must hold r.mu.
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
			// Retain to rebase on top of the earlier skipped update.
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

// dropQueues clears in-pass state for queues registered after index n.
func (r *Root) dropQueues(n int) {
	for _, q := range r.passQueues[n:] {
		q.inPass, q.next = false, nil
	}
	clear(r.passQueues[n:])
	r.passQueues = r.passQueues[:n]
}

// Dispatch enqueues action in the calling goroutine's current lane.
// It is a no-op if the owning component has unmounted.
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

// overlay schedules an optimistic action that reverts once the current
// goroutine's transition commits (or on a fresh transition lane if none is active).
func (q *Queue) overlay(action any) {
	r, s := q.root, currentScope()
	var revert lanes
	if t := s.transitionOf(r); t != nil {
		revert = t.lane(r)
	} else {
		r.mu.Lock()
		revert = r.claimLane()
		r.mu.Unlock()
	}
	r.enqueue(q, s, update{action: action, lane: syncLane, revert: revert})
}

// count increments a [count]-backed queue immediately and schedules a matching decrement when transition t commits.
func (q *Queue) count(s *scope, t *Transition) {
	q.root.enqueue(q, s, update{action: 1, lane: s.urgentLane()})
	q.root.enqueue(q, s, update{action: -1, lane: t.lane(q.root)})
}

// isState reports whether q has no pending updates and its committed value already equals state.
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

// updateRendering inserts a render-phase state update for the active component and requests an immediate re-render.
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

// kill marks q dead and drops all pending updates. The caller must hold r.mu.
func (q *Queue) kill() {
	q.dead = true
	clear(q.pending)
	q.pending = nil
	q.version++
}

// Event holds the latest callback for an effect event hook, updated on commit.
type Event struct {
	stable any // Cached stable wrapper function returned by the hook.

	mu     sync.Mutex
	latest any
}

// Latest returns the most recently committed callback function.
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

// Event advances to the next effect event hook, stages fn to become active on
// commit, and reports whether the component is mounting.
func (r *Render) Event(fn any) (e *Event, mount bool) {
	h, mount := r.Hook(HookEvent)
	if mount {
		h.State = &Event{latest: fn}
	}
	h.base = fn
	r.work.flags |= flagEvent
	return h.State.(*Event), mount
}
