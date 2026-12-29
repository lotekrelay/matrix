package fiber

import (
	"context"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Config configures a [Root]. Host and Clock are required.
type Config struct {
	Host  Host
	Clock Clock

	// Wake is called from any goroutine when there may be something to do. It must not call back into the root.
	Wake func()

	// Invoke runs fn on the goroutine that drives the root, soon and not while that is at work on it. Nil runs it on
	// the spot.
	Invoke func(fn func())

	// Sync runs fn on the goroutine that drives the root and returns when that is done, for FlushSync. If this is that
	// goroutine it runs fn directly. Nil always does.
	Sync func(fn func())

	IDPrefix string // Prefix of the IDs that [Root.NewID] returns.

	// Static is for a tree that is drawn once. Effects do not run, nothing subscribes to anything, and hidden children
	// and deferred values do not catch up.
	Static bool

	// An error boundary has caught err.
	OnCaught func(err error, info ErrorInfo)

	// Nothing has caught err, which is the end of the root. Nil panics with it.
	OnUncaught func(err error, info ErrorInfo)

	// The panic err did not happen again when the tree was rendered once more.
	OnRecoverable func(err error, info ErrorInfo)

	Owner any // Whatever drives the root, for [Root.Owner].

	// Origin is where Owner was made, if the root is made later than that. Where NewRoot is called counts as well.
	Origin Origin
}

// Root is a mounted tree.
type Root struct {
	config Config
	host   Host
	ctx    context.Context
	cancel context.CancelFunc
	fiber  *Fiber // The top of the tree. Its only hook has the element to show.
	tree   *Queue
	nextID int
	render Render // The render of whatever component it is the turn of.

	outside []*Transition // Transitions that r was made in, and is no part of.

	// What any goroutine may touch, under mu.

	mu             sync.Mutex
	seq            uint64 // Number of the last update.
	inbox          inbox
	pending        lanes // Lanes with work in the tree. What is in the inbox comes on top of that.
	suspended      lanes // Lanes that wait for something. Any update has them try again.
	resumed        lanes // Lanes for which that has come during the render that is going on.
	held           lanes // Lanes of transitions that have not ended yet.
	apart          lanes // Transition lanes that render one by one.
	expired        lanes // Lanes that have waited too long, and render without a break.
	nextTransition int
	holds          [laneCount]int
	entangled      [laneCount]lanes
	deadlines      [laneCount]time.Time
	committedSeq   [laneCount]uint64 // Updates up to this one are in the tree, for every lane.
	types          [laneCount][]string
	waits          map[wait]lanes // Everything that a suspended render waits for, with the lanes to resume, if any.
	interrupted    atomic.Bool    // Blocking work has come in since the last time that it was looked for.

	// What only the goroutine that drives the root may touch.

	scope      scope
	spare      inbox
	dead       bool // An error was not caught.
	unmounted  atomic.Bool
	unmounting bool // Unmount was called in the middle of work.
	nested     int  // Commits in a row that layout effects have asked for.
	cascading  bool // The next urgent render is one that layout effects have asked for.

	wip          *work // Next unit of work, or nil.
	wipRoot      *work
	wipLanes     lanes
	subtreeLanes lanes // Lanes that render where wip is: wipLanes, or all of them in what has been hidden.
	laneStack    []*Fiber
	contexts     []provided
	pass         uint64 // Number of the render that is going on, or was last.
	passSeqStart uint64 // The render does not see updates after this one.
	drainedSeq   uint64
	passStarted  time.Time
	passQueues   []*Queue
	aborted      bool // The render cannot be finished now.
	restart      bool // The render has panicked, and is to be tried once more.
	retrying     bool // The render is that second try, which goes through in one go.
	recovered    []*failure
	updates      []update // Scratch.
	single       [1]*Elem // Scratch.

	commit commit
}

// inbox is what other goroutines have left for the one that drives the root.
type inbox struct {
	schedules []schedule
	checks    []*subscription // Those that may have another value.
	reports   []report
}

// schedule asks for f to be rendered in a lane.
type schedule struct {
	fiber *Fiber
	lane  lanes
	force bool     // Render it even if neither its props nor its state are different.
	reset *failure // Failure to have the error boundary f recover from.
}

// report is an error from outside of a render.
type report struct {
	owner *Fiber // Fiber to start looking for an error boundary from, or nil if there can be none.
	*failure
}

// wait is something that a suspended render waits for.
type wait struct {
	fiber *Fiber // Boundary to try again, or nil for all of the lanes.
	on    Waiter
}

// liveRoots are the roots with a running program, in the order in which they were made.
var liveRoots struct {
	mu  sync.Mutex
	all []*Root
}

// NewRoot returns a root that shows nothing yet.
func NewRoot(config Config) *Root {
	if config.Wake == nil {
		config.Wake = func() {}
	}
	if config.Invoke == nil {
		config.Invoke = func(fn func()) { fn() }
	}
	if config.Sync == nil {
		config.Sync = func(fn func()) { fn() }
	}
	r := &Root{config: config, host: config.Host, waits: make(map[wait]lanes)}
	r.outside = slices.Concat(config.Origin.transitions, Here().transitions)
	r.ctx, r.cancel = context.WithCancel(context.Background())
	r.render.root = r
	r.fiber = &Fiber{root: r, kind: kindRoot}
	r.tree = &Queue{root: r, fiber: r.fiber}
	top := &r.fiber.first
	top.node, top.elem = r.fiber, &Elem{Kind: kindRoot}
	top.hooks.add(Hook{kind: HookState, queue: r.tree})
	r.fiber.current = top
	if !config.Static {
		liveRoots.mu.Lock()
		liveRoots.all = append(liveRoots.all, r)
		liveRoots.mu.Unlock()
	}
	return r
}

// Owner returns the Owner of the [Config].
func (r *Root) Owner() any { return r.config.Owner }

// Static reports whether the tree is drawn only once.
func (r *Root) Static() bool { return r.config.Static }

// Context returns a context that ends when r is unmounted.
func (r *Root) Context() context.Context { return r.ctx }

// Fiber returns the top of the tree.
func (r *Root) Fiber() *Fiber { return r.fiber }

// Render shows el, or nothing if it is nil, in place of what r has shown before. Any goroutine may call it, also in a
// transition.
func (r *Root) Render(el *Elem) { r.tree.Dispatch(el) }

// Next returns the priority of the most urgent work that can be done now. Any goroutine may call it.
func (r *Root) Next() Priority {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.waiting().priority()
}

// Dead reports whether an error was not caught. Nothing renders then, and what is left to do is [Root.Unmount].
func (r *Root) Dead() bool { return r.dead }

// Work does the most urgent work, in one render of the tree and its commit. If that is background work, it stops as
// soon as yield reports true or something urgent comes in, and the next call goes on with it. It asks yield after every
// component, so that should be quick; nil never stops.
//
// It reports whether the tree was committed, and whether there is more to do.
func (r *Root) Work(yield func() bool) (committed, more bool) {
	if !r.begin(scopeRender) {
		return false, false
	}
	defer r.end()
	r.flushEffects()
	r.interrupted.Store(false)
	r.drain()
	if r.dead {
		return false, false
	}

	blocking := r.choose()
	if r.wipRoot == nil {
		return false, false
	}
	rendering.roots.Add(1)
	defer rendering.roots.Add(-1)
	for r.wip != nil {
		r.step()
		if !blocking && !r.retrying && r.wip != nil && (r.interrupted.Load() || yield != nil && yield()) {
			return false, true
		}
	}
	if r.aborted {
		r.discard()
		return false, !r.dead && r.Next() != PriorityNone
	}
	r.commitRoot()
	return true, !r.dead && r.Next() != PriorityNone
}

// begin starts a turn of driving r and reports whether it could.
func (r *Root) begin(kind scopeKind) bool {
	if r.scope.working || r.unmounted.Load() {
		return false
	}
	r.scope = scope{kind: kind, root: r, working: true}
	r.scope.push()
	return true
}

func (r *Root) end() {
	r.scope.pop()
	r.scope = scope{}
	if r.unmounting {
		r.Unmount()
	}
}

// choose decides what to render and gets ready for it, unless the render that was interrupted is to go on. It reports
// whether that must not be interrupted. Without anything to do, there is no r.wipRoot.
func (r *Root) choose() (blocking bool) {
	now := r.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	next := r.chooseLanes()
	if r.wipRoot != nil && next != r.wipLanes {
		if next != noLanes && next.lowest() >= r.wipLanes.lowest() && r.wipLanes&^(r.pending&^r.held) == noLanes {
			next = r.wipLanes // Nothing more urgent has come in.
		} else {
			r.discard()
		}
	}
	if next == noLanes {
		return false
	}
	r.expireLanes(r.ready(), now)
	if r.wipRoot == nil {
		r.start(next, now)
	}
	return next&(blockingLanes|r.expired) != noLanes
}

// start begins to render the tree from the top. The caller must hold r.mu.
func (r *Root) start(l lanes, now time.Time) {
	r.pass++
	r.passSeqStart = r.drainedSeq
	r.passStarted = now
	r.wipLanes, r.subtreeLanes = l, l
	r.resumed = noLanes
	r.wipRoot = r.nextVersion(r.fiber.current, r.fiber.current.elem)
	r.wip = r.wipRoot
}

// discard throws away the render that is going on.
func (r *Root) discard() {
	r.wip, r.wipRoot = nil, nil
	r.wipLanes, r.subtreeLanes = noLanes, noLanes
	clear(r.laneStack)
	r.laneStack = r.laneStack[:0]
	clear(r.contexts)
	r.contexts = r.contexts[:0]
	r.dropQueues(0)
	r.aborted, r.restart, r.retrying = false, false, false
	r.recovered = nil
}

// step renders one fiber and moves r.wip on.
func (r *Root) step() {
	w := r.wip
	next := r.beginTimed(w)
	switch {
	case r.restart:
		l, now, recovered := r.wipLanes, r.passStarted, r.recovered
		r.discard()
		r.retrying, r.recovered = true, recovered
		r.mu.Lock()
		r.start(l, now)
		r.mu.Unlock()
	case r.aborted:
		r.wip = nil
	case next != nil:
		r.wip = next
	default:
		r.completeFrom(w)
	}
}

// completeFrom finishes w, and everything around it that it was the last part of.
func (r *Root) completeFrom(w *work) {
	for {
		if again := r.complete(w); again || r.aborted {
			return
		}
		if w.sibling != nil {
			r.wip = w.sibling
			return
		}
		if w.node.parent == nil {
			r.wip = nil
			return
		}
		w = w.node.parent.rendered(r.pass)
	}
}

// post leaves something in the inbox, and wakes the root unless it is only for the lane of a transition that goes on.
// Without mu held.
func (r *Root) post(l lanes, leave func(in *inbox)) {
	r.mu.Lock()
	leave(&r.inbox)
	wake := r.marked(l)
	r.mu.Unlock()
	if wake {
		r.config.Wake()
	}
}

// marked notes work in l, and reports whether any of it can be done now. The caller must hold r.mu.
func (r *Root) marked(l lanes) bool {
	r.suspended = noLanes
	if l&blockingLanes != noLanes {
		r.interrupted.Store(true)
	}
	return l&^r.held != noLanes
}

func (r *Root) postSchedule(s schedule) {
	r.post(s.lane, func(in *inbox) { in.schedules = append(in.schedules, s) })
}

// report has the error boundary around owner take f, from any goroutine.
func (r *Root) report(owner *Fiber, f *failure) {
	if r == nil {
		panic(f.err)
	}
	if r.unmounted.Load() {
		return
	}
	r.post(syncLane, func(in *inbox) { in.reports = append(in.reports, report{owner, f}) })
}

// drain brings what is in the inbox to the tree.
func (r *Root) drain() {
	for {
		r.mu.Lock()
		r.drainedSeq = r.seq
		in := r.inbox
		r.inbox = r.spare
		for _, s := range in.checks {
			s.queued = false
		}
		r.mu.Unlock()
		if len(in.schedules)+len(in.checks)+len(in.reports) == 0 {
			r.spare = in
			break
		}
		for _, s := range in.schedules {
			r.take(s)
		}
		for _, s := range in.checks {
			r.check(s)
		}
		for _, e := range in.reports {
			r.route(e)
		}
		clear(in.schedules)
		clear(in.checks)
		clear(in.reports)
		r.spare = inbox{in.schedules[:0], in.checks[:0], in.reports[:0]}
	}

	r.mu.Lock()
	defer r.mu.Unlock()
	top := r.fiber.current
	r.pending = top.lanes | top.childLanes
}

func (in *inbox) lanes() lanes {
	var l lanes
	for _, s := range in.schedules {
		l |= s.lane
	}
	for _, s := range in.checks {
		l |= s.lane
	}
	if len(in.reports) > 0 {
		l |= syncLane
	}
	return l
}

// take marks the fiber of s and the way to it. A timer or a resource may reach one that has left the tree already.
func (r *Root) take(s schedule) {
	f := s.fiber
	if f.unmounted {
		return
	}
	f.each(func(w *work) {
		w.lanes |= s.lane
		w.force = w.force || s.force
		if s.reset != nil && w.failure == s.reset {
			w.failure = nil
		}
	})
	for p := f.parent; p != nil; p = p.parent {
		p.each(func(w *work) { w.childLanes |= s.lane })
	}
}

// holdLane claims a lane for a transition, which is not rendered before releaseLane.
func (r *Root) holdLane() lanes {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.claimLane()
	r.holds[l.index()]++
	r.held |= l
	return l
}

// releaseLane undoes a holdLane of a transition that has types.
func (r *Root) releaseLane(l lanes, types []string) {
	i := l.index()
	r.mu.Lock()
	for _, name := range types {
		if !slices.Contains(r.types[i], name) {
			r.types[i] = append(r.types[i], name)
		}
	}
	r.holds[i]--
	if r.holds[i] == 0 {
		r.held &^= l
	}
	wake := l&r.waiting() != noLanes
	r.mu.Unlock()
	if wake {
		r.config.Wake()
	}
}

// takeTypes returns the types of the transitions in l, which end with it. The caller must hold r.mu.
func (r *Root) takeTypes(l lanes) []string {
	var all []string
	for ; l != noLanes; l &^= l.lowest() {
		i := l.index()
		for _, name := range r.types[i] {
			if !slices.Contains(all, name) {
				all = append(all, name)
			}
		}
		r.types[i] = nil
	}
	return all
}

// flushSync renders what FlushSync has updated.
func (r *Root) flushSync() {
	r.config.Sync(func() {
		for r.Next() == PriorityUrgent {
			if committed, more := r.Work(nil); !committed && !more {
				return
			}
		}
	})
}

// Discrete runs fn as an event handler of owner, which may be nil: its updates are urgent, and render together when it
// has returned. It does not recover from a panic.
func (r *Root) Discrete(owner *Fiber, fn func()) { r.handle(scopeEvent, owner, fn) }

// Continuous is [Root.Discrete] for events that come in numbers, such as moves of the mouse. Their updates belong into
// the next frame.
func (r *Root) Continuous(owner *Fiber, fn func()) { r.handle(scopeCallback, owner, fn) }

func (r *Root) handle(kind scopeKind, owner *Fiber, fn func()) {
	s := scope{kind: kind, root: r, owner: owner}
	defer s.push().pop()
	fn()
}

// Guard runs fn for owner, such as a callback of a timer or of the host. A panic in it goes to the error boundary
// around owner. When the host calls it during a commit, what fn updates is rendered before the frame is on the screen.
func (r *Root) Guard(owner *Fiber, fn func()) {
	if r.scope.working {
		r.runFor(owner, fn)
		return
	}
	r.Continuous(owner, func() { r.guard(owner, fn) })
}

// guard runs fn, which may be nil, and reports whether it has returned.
func (r *Root) guard(owner *Fiber, fn func()) bool {
	if fn == nil {
		return true
	}
	f := attempt(func() error {
		fn()
		return nil
	})
	if f != nil && !r.unmounted.Load() {
		r.report(owner, f)
	}
	return f == nil
}

// NewID returns an ID that no other call has returned.
func (r *Root) NewID() string {
	r.nextID++
	return r.config.IDPrefix + ":r" + strconv.Itoa(r.nextID) + ":"
}

// Waiting reports whether something in the tree has suspended, and what it waits for may come. The root is woken when
// it has.
func (r *Root) Waiting() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for w := range r.waits {
		if w.fiber != nil && !w.fiber.Mounted() {
			delete(r.waits, w)
			continue
		}
		return true
	}
	return false
}

// ShowsFallback reports whether a Suspense on the screen shows its fallback.
func (r *Root) ShowsFallback() bool { return showsFallback(r.fiber.current) }

func showsFallback(w *work) bool {
	if w.hidden {
		return false
	}
	if w.suspended {
		return true
	}
	for ch := w.child; ch != nil; ch = ch.sibling {
		if showsFallback(ch) {
			return true
		}
	}
	return false
}

// Unmount takes everything off the host, cleans up all effects, and ends the context of actions. In the middle of work,
// such as in an effect, it does so when that is done.
func (r *Root) Unmount() {
	if r.scope.working {
		r.unmounting = true
		return
	}
	r.unmounting = false
	if !r.begin(scopeCallback) {
		return
	}
	defer r.end()
	r.discard()
	r.removeAll()
	r.unmounted.Store(true)
	r.cancel()
	liveRoots.mu.Lock()
	defer liveRoots.mu.Unlock()
	liveRoots.all = slices.DeleteFunc(liveRoots.all, func(o *Root) bool { return o == r })
}
