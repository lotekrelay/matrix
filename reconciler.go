package matrix

import (
	"errors"
	"fmt"
	"math/bits"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"
)

type fiberRoot struct {
	current         *fiber
	host            *hostTree
	pendingLanes    laneMask
	expiredLanes    laneMask
	expirationTimes [numLanes]time.Time
	rootElement     Node
	suspendedLanes  laneMask
}

type contextEntry struct {
	id    uint64
	value any
	theme *Theme // What currentTheme found below this entry, or nil.
}

type scheduledUpdate struct {
	fiber         *fiber
	lane          laneMask
	force         bool
	resetBoundary bool
}

type lanesFrame struct {
	fiber *fiber
	prev  laneMask
}

type ownedCleanup struct {
	fn    Cleanup
	owner *fiber
}

type effectError struct {
	owner *fiber
	err   error
	stack string
}

const sliceClockStride = 16

const (
	suspensePrimaryType  = "suspense-primary"
	suspenseFallbackType = "suspense-fallback"
)

type reconciler struct {
	mu sync.Mutex

	root        *fiberRoot
	app         *Root
	onSchedule  func(laneMask)
	shouldYield func() bool

	pendingSchedules []scheduledUpdate
	scheduleSpare    []scheduledUpdate
	pendingErrors    []effectError

	pendingMirror atomic.Uint32
	sliceNow      time.Time

	wipRoot        *fiber
	wip            *fiber
	wipRenderLanes laneMask
	subtreeLanes   laneMask
	lanesStack     []lanesFrame
	passSeq        uint64
	passQueues     []*updateQueue
	passAborted    bool

	updateSeq     atomic.Uint64
	drainedSeq    uint64 // The last update whose schedule the loop is sure to have drained.
	passStartSeq  uint64
	laneCommitSeq [numLanes]uint64
	updateScratch []stateUpdate
	oneChild      [1]Node
	renderCtx     Ctx

	scopeMu    sync.Mutex
	scopes     []laneScope
	scopeCount atomic.Int32

	contextStack []contextEntry
	themes       sharedThemes

	pendingLayoutDestroys []ownedCleanup
	pendingLayoutEffects  []*effect
	pendingPassiveEffects []*effect
	pendingPassiveMarks   []int
	pendingDestroyEffects []ownedCleanup
	stagedPassives        []*effect
	insertionEffects      []*effect
	refAttach             []*fiber
	caughtBoundaries      []*fiber // Error boundaries whose capture this commit makes final.
	suspenseLists         []*fiber
	attachedRefs          map[*HostNode]attachedRef

	hostSync      []*fiber
	hostScratch   []*HostNode
	portalScratch []*HostNode
	windowScratch []WindowProps

	fatal      *effectError
	unmounting atomic.Bool
	committing bool

	groupMu     sync.Mutex // Held while a group of updates that must commit together is enqueued.
	asyncMu     sync.Mutex
	asyncOwners map[uint64]*asyncAction
}

func newReconciler(host *hostTree, app *Root) *reconciler {
	hostRoot := newFiber(tagHostRoot, nil, "")
	hostRoot.Name = "HostRoot"
	root := &fiberRoot{
		current: hostRoot,
		host:    host,
	}
	hostRoot.StateNode = root

	r := &reconciler{
		root: root,
		app:  app,
	}
	r.renderCtx.reconciler = r
	return r
}

func (r *reconciler) SetOnSchedule(fn func(laneMask)) {
	r.mu.Lock()
	r.onSchedule = fn
	r.mu.Unlock()
}

func (r *reconciler) SetShouldYield(fn func() bool) {
	r.mu.Lock()
	r.shouldYield = fn
	r.mu.Unlock()
}

// schedule applies change to the root's pending work under the lock, then wakes the loop for lanes.
func (r *reconciler) schedule(lanes laneMask, change func()) {
	r.mu.Lock()
	change()
	cb := r.onSchedule
	r.mu.Unlock()
	if cb != nil {
		cb(lanes)
	}
}

func (r *reconciler) scheduleUpdate(u scheduledUpdate) {
	r.schedule(u.lane, func() {
		r.pendingSchedules = append(r.pendingSchedules, u)
		r.markRootUpdated(u.lane)
	})
}

func (r *reconciler) Render(el Node) {
	r.schedule(syncLane, func() {
		r.root.rootElement = el
		r.pendingSchedules = append(r.pendingSchedules, scheduledUpdate{lane: syncLane})
		r.markRootUpdated(syncLane)
	})
}

func (r *reconciler) RunWithUrgentLane(fn func()) {
	// While pinned, no other goroutine can borrow this thread. Keep this
	// scope synchronous and release it even if an event handler panics.
	if pinUrgent {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}
	scope := r.pushLaneScope(laneScope{urgentOwner(), syncLane})
	defer r.popLaneScope(scope)
	fn()
}

func (r *reconciler) StartTransition(fn func()) {
	// Transitions can block or wait for workers. Never pin those workers.
	scope := r.pushLaneScope(laneScope{owner: currentGoroutineID()})
	defer r.popLaneScope(scope)
	fn()
}

// asyncAction is one async transition (UseAsyncTransition or UseActionState).
// Optimistic updates made while it runs settle when it ends, not when every
// other action in the root has ended.
type asyncAction struct {
	settled  bool
	onEnd    map[any]func()
	held     []heldUpdate
	stopHold Cleanup // Cancels the timer that bounds the wait of held.
	releases uint64
}

// heldUpdate is a state update an action made while it had optimistic updates showing.
type heldUpdate struct {
	queue  *updateQueue
	action func(prev any) any
	lane   laneMask
}

// actionHold is how long an update waits for the action that made it to end, so that it commits
// together with the removal of the optimistic updates it confirms.
const actionHold = 100 * time.Millisecond

func (r *reconciler) beginAsyncTransition() *asyncAction {
	return &asyncAction{}
}

// endAsyncTransition ends act as one transition: the updates it still holds, those publish makes and
// the removal of its optimistic updates land in a single commit.
func (r *reconciler) endAsyncTransition(act *asyncAction, publish func()) {
	r.StartTransition(func() {
		r.atomically(func() {
			r.releaseHeld(act, transitionLane)
			publish()
			r.asyncMu.Lock()
			act.settled = true
			fns := act.onEnd
			act.onEnd = nil
			r.asyncMu.Unlock()
			for _, fn := range fns {
				fn()
			}
		})
	})
}

// atomically runs fn, whose updates on one lane no render pass can see in part. fn must not run
// user code, which could wait for the render loop.
func (r *reconciler) atomically(fn func()) {
	r.groupMu.Lock()
	defer r.groupMu.Unlock()
	fn()
}

// holdForAction keeps u back when the calling goroutine runs an action with optimistic updates
// showing, until the action ends, makes an urgent update, or has gone on for actionHold on the
// runtime's [Clock], or the tree unmounts.
func (r *reconciler) holdForAction(u heldUpdate) bool {
	act := r.currentAsyncAction()
	if act == nil {
		return false
	}
	r.asyncMu.Lock()
	hold := u.lane != syncLane && len(act.onEnd) > 0 && !r.unmounting.Load()
	if hold {
		act.held = append(act.held, u)
	}
	first, turn := hold && len(act.held) == 1, act.releases
	r.asyncMu.Unlock()
	if !hold {
		r.atomically(func() { r.releaseHeld(act, noLanes) })
	}
	if !first {
		return hold
	}
	stop := r.app.Clock().AfterFunc(actionHold, func() {
		r.atomically(func() {
			r.asyncMu.Lock()
			due := act.releases == turn
			r.asyncMu.Unlock()
			if due {
				r.releaseHeld(act, noLanes)
			}
		})
	})
	r.asyncMu.Lock()
	waiting := act.releases == turn
	if waiting {
		act.stopHold = stop
	}
	r.asyncMu.Unlock()
	if !waiting {
		stop()
	}
	return true
}

// releaseHeld ends the wait of the updates act holds and enqueues them, on lane or, without one, on
// the lane each asked for.
func (r *reconciler) releaseHeld(act *asyncAction, lane laneMask) {
	r.asyncMu.Lock()
	held, stop := act.held, act.stopHold
	act.held, act.stopHold = nil, nil
	act.releases++
	r.asyncMu.Unlock()
	if stop != nil {
		stop()
	}
	for _, u := range held {
		if lane != noLanes {
			u.lane = lane
		}
		u.queue.enqueue(u.action, u.lane, false)
	}
}

// runAsyncAction runs fn on the calling worker goroutine as act, routing a
// panic to owner's nearest ErrorBoundary like an effect panic. It reports whether
// fn returned.
func (r *reconciler) runAsyncAction(act *asyncAction, owner *fiber, fn func()) bool {
	gid := currentGoroutineID()
	r.asyncMu.Lock()
	if r.asyncOwners == nil {
		r.asyncOwners = make(map[uint64]*asyncAction)
	}
	r.asyncOwners[gid] = act
	r.asyncMu.Unlock()
	defer func() {
		r.asyncMu.Lock()
		delete(r.asyncOwners, gid)
		r.asyncMu.Unlock()
	}()
	return r.callGuarded(owner, fn)
}

// currentAsyncAction reports the async action running on this goroutine.
func (r *reconciler) currentAsyncAction() *asyncAction {
	r.asyncMu.Lock()
	n := len(r.asyncOwners)
	r.asyncMu.Unlock()
	if n == 0 {
		return nil
	}
	gid := currentGoroutineID()
	r.asyncMu.Lock()
	defer r.asyncMu.Unlock()
	return r.asyncOwners[gid]
}

// onAsyncEnd runs fn (once per key) when act ends, or now if it already has.
func (r *reconciler) onAsyncEnd(act *asyncAction, key any, fn func()) {
	r.asyncMu.Lock()
	if !act.settled {
		if act.onEnd == nil {
			act.onEnd = make(map[any]func())
		}
		act.onEnd[key] = fn
		r.asyncMu.Unlock()
		return
	}
	r.asyncMu.Unlock()
	fn()
}

// Priority is dynamically scoped to the callback's goroutine. A timer or a
// worker can dispatch concurrently without inheriting an unrelated transition.
type laneScope struct {
	owner uint64
	lane  laneMask
}

func (r *reconciler) inTransition() bool {
	return includesSomeLane(r.RequestUpdateLane(), transitionLane)
}

func (r *reconciler) pushLaneScope(scope laneScope) laneScope {
	r.scopeMu.Lock()
	defer r.scopeMu.Unlock()
	if scope.lane == noLanes {
		scope.lane = transitionLane
	}
	r.scopes = append(r.scopes, scope)
	r.scopeCount.Add(1)
	return scope
}

func (r *reconciler) popLaneScope(scope laneScope) {
	r.scopeMu.Lock()
	defer r.scopeMu.Unlock()
	for i := len(r.scopes) - 1; i >= 0; i-- {
		if r.scopes[i] == scope {
			r.scopes = append(r.scopes[:i], r.scopes[i+1:]...)
			r.scopeCount.Add(-1)
			return
		}
	}
}

func (r *reconciler) RequestUpdateLane() laneMask {
	if r.scopeCount.Load() == 0 {
		return defaultLane
	}
	r.scopeMu.Lock()
	defer r.scopeMu.Unlock()
	// Resolve the two identity domains lazily. Read the thread ID under
	// this lock so a migrating worker cannot match a newly registered scope.
	var urgent, transition uint64
	for i := len(r.scopes) - 1; i >= 0; i-- {
		scope := r.scopes[i]
		if scope.lane == syncLane {
			if urgent == 0 {
				urgent = urgentOwner()
			}
			if scope.owner == urgent && urgent != 0 {
				return syncLane
			}
		} else {
			if transition == 0 {
				transition = currentGoroutineID()
			}
			if scope.owner == transition && transition != 0 {
				return scope.lane
			}
		}
	}
	return defaultLane
}

func (r *reconciler) markRootUpdated(lane laneMask) {
	r.root.pendingLanes = mergeLanes(r.root.pendingLanes, lane)
	r.pendingMirror.Store(uint32(r.root.pendingLanes))
	r.root.suspendedLanes = noLanes
}

func (r *reconciler) resumeLanes(lanes laneMask) {
	r.schedule(lanes, func() { r.root.suspendedLanes = removeLanes(r.root.suspendedLanes, lanes) })
}

func (r *reconciler) drainScheduledUpdates() {
	r.groupMu.Lock()
	r.mu.Lock()
	r.drainedSeq = r.updateSeq.Load()
	r.groupMu.Unlock()
	if len(r.pendingSchedules) == 0 && len(r.pendingErrors) == 0 {
		r.mu.Unlock()
		return
	}
	batch := r.pendingSchedules
	r.pendingSchedules = r.scheduleSpare[:0]
	errs := r.pendingErrors
	r.pendingErrors = nil
	r.mu.Unlock()

	for _, s := range batch {
		if s.fiber == nil {
			r.root.current.Lanes = mergeLanes(r.root.current.Lanes, s.lane)
			continue
		}
		if s.fiber.unmounted {
			// A timer, a resolved resource or a boundary reset reached a component that has
			// left the tree. Marking its former parents would leave work nothing can finish.
			continue
		}
		if s.force {
			s.fiber.mustRender = true
			if s.fiber.Alternate != nil {
				s.fiber.Alternate.mustRender = true
			}
		}
		if s.resetBoundary {
			s.fiber.CapturedError, s.fiber.CapturedStack = nil, ""
			if alt := s.fiber.Alternate; alt != nil {
				alt.CapturedError, alt.CapturedStack = nil, ""
			}
		}
		markUpdateLaneFromFiberToRoot(s.fiber, s.lane)
	}
	clear(batch)
	r.scheduleSpare = batch[:0]

	for i := range errs {
		r.routeEffectError(errs[i])
	}
}

func markUpdateLaneFromFiberToRoot(f *fiber, lane laneMask) {
	f.Lanes = mergeLanes(f.Lanes, lane)
	if f.Alternate != nil {
		f.Alternate.Lanes = mergeLanes(f.Alternate.Lanes, lane)
	}
	cur := f.Return
	for cur != nil {
		cur.ChildLanes = mergeLanes(cur.ChildLanes, lane)
		if cur.Alternate != nil {
			cur.Alternate.ChildLanes = mergeLanes(cur.Alternate.ChildLanes, lane)
		}
		cur = cur.Return
	}
}

// runnableLanes reports the pending lanes that are not waiting for a suspended render.
func (r *reconciler) runnableLanes() laneMask {
	r.mu.Lock()
	defer r.mu.Unlock()
	return removeLanes(r.root.pendingLanes, r.root.suspendedLanes)
}

func (r *reconciler) HasPendingWork() bool { return r.runnableLanes() != noLanes }

func (r *reconciler) HasPendingUrgentWork() bool {
	return isUrgent(laneMask(r.pendingMirror.Load()))
}

// HasForegroundWork reports whether updates are waiting that a frame should not leave to
// the background: input, and the default updates of timers and animation.
func (r *reconciler) HasForegroundWork() bool {
	return includesSomeLane(r.runnableLanes(), urgentLanes|defaultLane)
}

func (r *reconciler) HasYieldedWork() bool {
	return r.wip != nil
}

func (r *reconciler) HasOnlyBackgroundWork() bool {
	pending := r.runnableLanes()
	return pending != noLanes && !includesSomeLane(pending, urgentLanes|defaultLane)
}

func (r *reconciler) now() time.Time { return r.app.Clock().Now() }

// currentTheme returns the theme at the current place in the tree, which is shared and not to be changed.
func (r *reconciler) currentTheme() *Theme {
	top := len(r.contextStack) - 1
	if top >= 0 && r.contextStack[top].theme != nil {
		return r.contextStack[top].theme
	}
	th := r.contextTheme()
	if d, ok := r.readContext(defaultColorsContext.id); ok {
		th.drawnWith(d.(defaultColors))
	}
	shared := r.themes.share(&th)
	if top >= 0 {
		r.contextStack[top].theme = shared
	}
	return shared
}

// contextTheme returns the theme at the current place in the tree as it was provided, with the tokens
// that are [DefaultColor].
func (r *reconciler) contextTheme() Theme {
	val, _ := r.readContext(ThemeContext.id)
	if th, ok := val.(Theme); ok && th.initialized {
		return th
	}
	return r.app.Theme()
}

func (r *reconciler) markStarvedLanesAsExpired(lanes laneMask, now time.Time) {
	for lanes != noLanes {
		idx := bits.TrailingZeros32(uint32(lanes))
		lane := laneMask(1 << idx)
		lanes &^= lane

		exp := r.root.expirationTimes[idx]
		if exp.IsZero() {
			timeout := laneExpirationTimeout(lane)
			if timeout > 0 {
				r.root.expirationTimes[idx] = now.Add(timeout)
			}
			continue
		}
		if !now.Before(exp) {
			r.root.expiredLanes = mergeLanes(r.root.expiredLanes, lane)
		}
	}
}

// PerformWork renders the most urgent pending work and reports whether it committed. A render without
// urgent work yields once timeSlice has passed or input is waiting; the next call resumes it.
func (r *reconciler) PerformWork(timeSlice time.Duration) bool {
	if r.committing || r.unmounting.Load() {
		return false
	}
	// The previous commit's passive effects always finish before the next render.
	r.FlushPassiveEffects()
	r.drainScheduledUpdates()
	if fatal := r.fatal; fatal != nil {
		r.fatal = nil
		name := "<unknown>"
		if fatal.owner != nil {
			name = fatal.owner.Name
		}
		panic(fmt.Sprintf("matrix: uncaught error in effect of component %s: %v\n%s", name, fatal.err, fatal.stack))
	}

	pending := r.runnableLanes()
	if pending == noLanes {
		return false
	}
	r.mu.Lock()
	r.markStarvedLanesAsExpired(pending, r.now())

	expired := r.root.expiredLanes & pending
	nextLane := highestPriorityLane(pending)
	urgent := isUrgent(nextLane)
	if expired != noLanes {
		nextLane = mergeLanes(nextLane, expired)
		urgent = true
	}

	if r.wipRoot == nil || r.wipRenderLanes != nextLane {
		r.prepareFreshStack(nextLane)
	}
	shouldYield := r.shouldYield
	r.mu.Unlock()

	var deadline time.Time
	if !urgent && timeSlice > 0 {
		now := time.Now()
		deadline = now.Add(timeSlice)
		r.sliceNow = now
	}
	units := 0

	for r.wip != nil {
		if !urgent && timeSlice > 0 {
			if shouldYield != nil && shouldYield() {
				break
			}
			if isUrgent(laneMask(r.pendingMirror.Load())) {
				break
			}
			if units > 0 {
				if units%sliceClockStride == 0 {
					r.sliceNow = time.Now()
				}
				if r.sliceNow.After(deadline) {
					break
				}
			}
		}

		r.performUnitOfWork(r.wip)
		units++
	}

	if r.passAborted {
		r.discardPass()
		return false
	}
	if r.wip != nil {
		return false
	}

	finishedWork := r.wipRoot
	r.wipRoot = nil
	r.wipRenderLanes = noLanes

	r.commitRoot(finishedWork, nextLane)
	return true
}

func (r *reconciler) discardPass() {
	r.passAborted = false
	r.wipRoot = nil
	r.wip = nil
	r.wipRenderLanes = noLanes
	r.subtreeLanes = noLanes
	r.lanesStack = r.lanesStack[:0]
	r.contextStack = r.contextStack[:0]
	r.truncatePassQueues(0)
}

func (r *reconciler) prepareFreshStack(lanes laneMask) {
	r.contextStack = r.contextStack[:0]
	r.lanesStack = r.lanesStack[:0]
	r.truncatePassQueues(0)
	r.passSeq++
	r.passAborted = false
	r.passStartSeq = r.drainedSeq
	r.wipRenderLanes = lanes
	r.subtreeLanes = lanes
	r.wipRoot = createWorkInProgress(r.root.current, nil)
	r.wip = r.wipRoot
}

func (r *reconciler) truncatePassQueues(n int) {
	if n >= len(r.passQueues) {
		return
	}
	for _, q := range r.passQueues[n:] {
		q.passSeq = 0
		q.processedN = 0
	}
	clear(r.passQueues[n:])
	r.passQueues = r.passQueues[:n]
}

func (r *reconciler) pushSubtreeLanes(f *fiber) {
	r.lanesStack = append(r.lanesStack, lanesFrame{fiber: f, prev: r.subtreeLanes})
	r.subtreeLanes = allLanes
}

func (r *reconciler) popSubtreeLanes(f *fiber) {
	if n := len(r.lanesStack); n > 0 && r.lanesStack[n-1].fiber == f {
		r.subtreeLanes = r.lanesStack[n-1].prev
		r.lanesStack = r.lanesStack[:n-1]
	}
}

func (r *reconciler) performUnitOfWork(unit *fiber) {
	next := r.beginWork(unit.Alternate, unit, r.subtreeLanes)
	if r.passAborted {
		r.wip = nil
		return
	}
	unit.MemoizedProps = unit.PendingProps

	if next != nil {
		r.wip = next
		return
	}
	r.completeUnitOfWork(unit)
}

func subscribeFiberToThemeContext(wip *fiber) {
	wip.contextMask |= contextBit(ThemeContext.id) | contextBit(defaultColorsContext.id)
	if len(wip.ContextDeps) == 0 {
		wip.ContextDeps = themeContextDepsSlice
	}
}

func (r *reconciler) beginWork(current, wip *fiber, renderLanes laneMask) *fiber {
	if (wip.Tag == tagErrorBoundary || wip.Tag == tagSuspense) && wip.Flags&flagDidCapture == 0 {
		wip.queueMark = len(r.passQueues)
	}

	if wip.Tag == tagOffscreen {
		return r.updateOffscreenComponent(current, wip, renderLanes)
	}

	hasWork := includesSomeLane(wip.Lanes, renderLanes) || wip.mustRender

	if wip.Tag == tagSuspense && current != nil && current.Suspended && wip.Flags&flagDidCapture == 0 && !hasWork {
		if p := current.Child; p != nil && includesSomeLane(mergeLanes(p.Lanes, p.ChildLanes), renderLanes) {
			hasWork = true
		}
	}

	if current != nil && wip.Tag == tagHostRoot && current.Child != nil && !hasWork {
		return r.bailoutOnAlreadyFinishedWork(current, wip, renderLanes)
	}

	propsSame := false
	if current != nil && wip.Tag != tagHostRoot && wip.Flags&flagDidCapture == 0 {
		propsSame = wip.ClonedWithoutUpdate
		if !propsSame && wip.Tag == tagMemo {
			if wip.CompareFn != nil {
				stack, err := catchRenderPanic(func() {
					propsSame = wip.CompareFn(current.MemoizedProps, wip.PendingProps)
				})
				if err != nil {
					return r.throwToBoundary(wip, err, stack)
				}
			} else {
				propsSame = valuesEqual(current.MemoizedProps, wip.PendingProps)
			}
			propsSame = propsSame && nodesEqual(current.PendingChild, wip.PendingChild)
		}
		if propsSame && !hasWork {
			r.pushProvider(wip)
			return r.bailoutOnAlreadyFinishedWork(current, wip, renderLanes)
		}
	}

	if wip.Flags&flagDidCapture == 0 {
		wip.Lanes = removeLanes(wip.Lanes, renderLanes)
	}

	switch wip.Tag {
	case tagHostRoot:
		r.mu.Lock()
		rootEl := r.root.rootElement
		r.mu.Unlock()
		wip.Child = r.reconcileOnlyChild(wip, childOf(current), rootEl, renderLanes)
		return wip.Child

	case tagHostBox, tagHostText, tagHostPixels:
		wip.mustRender = false
		subscribeFiberToThemeContext(wip)
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
		return wip.Child

	case tagFragment, tagPortal, tagWindow, tagSuspenseList, tagStrictMode:
		wip.mustRender = false
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
		return wip.Child

	case tagContextProvider:
		wip.mustRender = false
		if r.pushProvider(wip) && current != nil {
			p := wip.PendingProps.(contextProviderProps)
			prevP, _ := current.MemoizedProps.(contextProviderProps)
			if !valuesEqual(prevP.Value, p.Value) {
				propagateContextChange(wip, p.ContextID, renderLanes)
			}
		}
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
		return wip.Child

	case tagErrorBoundary:
		wip.mustRender = false
		props, _ := wip.PendingProps.(ErrorBoundaryProps)
		wip.fallbackShown = wip.CapturedError != nil
		kids := childOf(current)
		if current != nil && current.fallbackShown != wip.fallbackShown {
			// The fallback and the children never share a fiber, so neither inherits the other's state.
			deleteRemainingChildren(wip, kids)
			kids = nil
		}
		if wip.CapturedError != nil {
			var fallbackNode Node
			if props.Fallback != nil {
				reset := func() {
					r.scheduleUpdate(scheduledUpdate{fiber: wip, lane: r.RequestUpdateLane(), resetBoundary: true})
				}
				stack, err := catchRenderPanic(func() {
					fallbackNode = props.Fallback(wip.CapturedError, wip.CapturedStack, reset)
				})
				if err != nil {
					return r.throwToBoundary(wip, err, stack)
				}
			}
			wip.Child = r.reconcileOnlyChild(wip, kids, fallbackNode, renderLanes)
			return wip.Child
		}
		wip.Child = reconcileChildFibers(wip, kids, wip.PendingChild, renderLanes)
		return wip.Child

	case tagSuspense:
		wip.mustRender = false
		return r.updateSuspenseComponent(current, wip, renderLanes)

	case tagFunction, tagMemo:
		return r.updateFunctionComponent(current, wip, renderLanes, propsSame)
	}

	return nil
}

func (r *reconciler) reconcileOnlyChild(wip, currentFirstChild *fiber, child Node, renderLanes laneMask) *fiber {
	if isNilNode(child) {
		return reconcileChildFibers(wip, currentFirstChild, nil, renderLanes)
	}
	r.oneChild[0] = child
	res := reconcileChildFibers(wip, currentFirstChild, r.oneChild[:], renderLanes)
	r.oneChild[0] = nil
	return res
}

func (r *reconciler) updateSuspenseComponent(current, wip *fiber, renderLanes laneMask) *fiber {
	props, _ := wip.PendingProps.(suspenseProps)
	suspended := wip.Flags&flagDidCapture != 0 || wip.forceFallback
	wip.Suspended = suspended

	primary := &Element{
		tag:      tagOffscreen,
		typeID:   suspensePrimaryType,
		name:     "Suspense.Content",
		props:    activityProps{Visible: !suspended},
		children: wip.PendingChild,
	}
	if !suspended {
		wip.Child = r.reconcileOnlyChild(wip, childOf(current), primary, renderLanes)
		return wip.Child
	}
	fallback := &Element{
		tag:    tagFragment,
		typeID: suspenseFallbackType,
		name:   "Suspense.Fallback",
	}
	if !isNilNode(props.Fallback) {
		fallback.children = normalizeChildren([]Node{props.Fallback})
	}
	wip.Child = reconcileChildFibers(wip, childOf(current), []Node{primary, fallback}, renderLanes)
	return wip.Child
}

func (r *reconciler) updateOffscreenComponent(current, wip *fiber, renderLanes laneMask) *fiber {
	props, _ := wip.PendingProps.(activityProps)
	nextHidden := !props.Visible
	wasHidden := current != nil && current.Hidden
	wip.Hidden = nextHidden
	suspended := wip.TypeID == suspensePrimaryType
	wip.deferredLanes = noLanes

	ownWork := current == nil || !wip.ClonedWithoutUpdate || includesSomeLane(wip.Lanes, renderLanes) || wip.mustRender
	wip.mustRender = false
	wip.Lanes = removeLanes(wip.Lanes, renderLanes)

	if nextHidden {
		if current != nil && !wasHidden {
			wip.Flags |= flagVisibility
		}
		if suspended || !includesSomeLane(r.wipRenderLanes, offscreenLane) {
			if ownWork && !suspended {
				wip.Lanes = mergeLanes(wip.Lanes, offscreenLane)
			}
			wip.deferredLanes = r.wipRenderLanes
			wip.Child = childOf(current)
			return nil
		}
		r.pushSubtreeLanes(wip)
		if ownWork {
			wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, allLanes)
			return wip.Child
		}
		return r.bailoutOnAlreadyFinishedWork(current, wip, allLanes)
	}

	if current != nil && wasHidden {
		wip.Flags |= flagVisibility
		r.pushSubtreeLanes(wip)
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, allLanes)
		return wip.Child
	}
	if !ownWork {
		return r.bailoutOnAlreadyFinishedWork(current, wip, renderLanes)
	}
	wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
	return wip.Child
}

func clearFiberEffects(wip *fiber) {
	clear(wip.effects)
	wip.effects = wip.effects[:0]
	wip.Flags &^= flagEffect | flagInsertion
}

func recoveredError(rec any) error {
	if err, ok := rec.(error); ok {
		return err
	}
	return fmt.Errorf("%v", rec)
}

// pushProvider puts the value f provides on the context stack and reports whether f is a provider.
func (r *reconciler) pushProvider(f *fiber) bool {
	p, ok := f.PendingProps.(contextProviderProps)
	if ok {
		entry := contextEntry{id: p.ContextID, value: p.Value}
		if n := len(r.contextStack); n > 0 && p.ContextID != ThemeContext.id && p.ContextID != defaultColorsContext.id {
			entry.theme = r.contextStack[n-1].theme
		}
		r.contextStack = append(r.contextStack, entry)
	}
	return ok
}

func (r *reconciler) popContext() {
	if len(r.contextStack) > 0 {
		r.contextStack = r.contextStack[:len(r.contextStack)-1]
	}
}

// reportCaught passes a panic that eb caught to its OnError. A panic in OnError itself belongs to
// the next boundary up.
func (r *reconciler) reportCaught(eb *fiber, err error, stack string) {
	if props, ok := eb.PendingProps.(ErrorBoundaryProps); ok && props.OnError != nil {
		r.callGuarded(eb.Return, func() { props.OnError(err, stack) })
	}
}

func (r *reconciler) renderWithHooks(current, wip *fiber, renderLanes laneMask, isMount bool) (stateChanged bool, rendered Node, caughtStack string, suspended bool, suspSig suspenseSignal, caughtErr error) {
	ctx := &r.renderCtx
	ctx.current = current
	ctx.workInProgress = wip
	ctx.renderLanes = renderLanes
	ctx.currentHook = nil
	ctx.workInProgressHk = nil
	ctx.isMount = isMount
	ctx.idCounter = 0
	ctx.stateChanged = false
	ctx.catchUp = len(r.lanesStack) > 0
	wip.ContextDeps = nil
	wip.contextMask = 0
	wip.hookCount = 0
	if !isMount && current != nil && current.hookCount > 0 {
		if len(wip.hookBuf) > 0 && current.memoizedState == &wip.hookBuf[0] {
			wip.hookBuf, current.hookBuf = current.hookBuf, wip.hookBuf
		}
		if cap(wip.hookBuf) < current.hookCount {
			wip.hookBuf = make([]hook, current.hookCount)
		} else {
			wip.hookBuf = wip.hookBuf[:current.hookCount]
		}
	}
	clearFiberEffects(wip)
	if isMount {
		wip.memoizedState = nil
	}

	defer func() {
		stateChanged = ctx.stateChanged
		ctx.current = nil
		ctx.workInProgress = nil
		ctx.renderLanes = 0
		ctx.currentHook = nil
		ctx.workInProgressHk = nil
		ctx.isMount = false
		ctx.idCounter = 0
		ctx.stateChanged = false
		ctx.catchUp = false
		if rec := recover(); rec != nil {
			rendered = nil
			if sig, ok := rec.(suspenseSignal); ok {
				suspended = true
				suspSig = sig
				return
			}
			caughtErr = recoveredError(rec)
			caughtStack = string(debug.Stack())
		}
	}()
	if wip.RenderFn != nil {
		rendered = wip.RenderFn(ctx, wip.PendingProps)
	}
	if !isMount {
		next := current.memoizedState
		if ctx.currentHook != nil {
			next = ctx.currentHook.next
		}
		if next != nil {
			panic(errFewerHooks)
		}
	}
	return
}

var errFewerHooks = errors.New("matrix: rendered fewer hooks than during the previous render (hooks must be called unconditionally in the same order)")

func (r *reconciler) updateFunctionComponent(current, wip *fiber, renderLanes laneMask, propsSame bool) *fiber {
	strict := wip.Mode&modeStrict != 0
	isMount := current == nil || current.memoizedState == nil
	mustRender := wip.mustRender
	wip.mustRender = false
	queueMark := len(r.passQueues)

	stateChanged, rendered, caughtStack, suspended, suspSig, caughtErr := r.renderWithHooks(current, wip, renderLanes, isMount)
	if strict && !suspended && caughtErr == nil {
		if isMount {
			for hk := wip.memoizedState; hk != nil; hk = hk.next {
				if hk.queue != nil {
					hk.queue.kill()
				}
			}
		}
		stateChanged, rendered, caughtStack, suspended, suspSig, caughtErr = r.renderWithHooks(current, wip, renderLanes, isMount)
	}

	if suspended {
		return r.handleSuspension(current, wip, queueMark, suspSig)
	}

	if caughtErr != nil {
		return r.throwToBoundary(wip, caughtErr, caughtStack)
	}

	if !isMount && propsSame && !mustRender && !stateChanged {
		for cur, w := current.memoizedState, wip.memoizedState; cur != nil && w != nil; cur, w = cur.next, w.next {
			if _, ok := w.memoizedState.(*effect); ok {
				w.memoizedState = cur.memoizedState
			}
		}
		clearFiberEffects(wip)
		return r.bailoutOnAlreadyFinishedWork(current, wip, renderLanes)
	}

	wip.Child = r.reconcileOnlyChild(wip, childOf(current), rendered, renderLanes)
	return wip.Child
}

// throwToBoundary hands an error raised while rendering wip to the nearest
// ErrorBoundary above it, or panics when there is none.
func (r *reconciler) throwToBoundary(wip *fiber, err error, stack string) *fiber {
	if eb := r.findBoundary(wip, tagErrorBoundary); eb != nil {
		r.unwindTo(wip, eb)
		eb.CapturedError, eb.CapturedStack = err, stack
		r.wip = eb
		return eb
	}
	panic(fmt.Sprintf("matrix: uncaught error in component %s: %v\n%s", wip.Name, err, stack))
}

// catchRenderPanic runs user code that belongs to the render phase and
// returns what it panicked with, as renderWithHooks does for components.
func catchRenderPanic(fn func()) (stack string, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = recoveredError(rec)
			stack = string(debug.Stack())
		}
	}()
	fn()
	return "", nil
}

func (r *reconciler) handleSuspension(current, wip *fiber, queueMark int, sig suspenseSignal) *fiber {
	sb := r.findBoundary(wip, tagSuspense)

	if sb != nil && sb.Alternate != nil && !sb.Alternate.Suspended &&
		r.wipRenderLanes != noLanes && isSubsetOfLanes(transitionLane|offscreenLane, r.wipRenderLanes) {
		lanes := r.wipRenderLanes
		r.mu.Lock()
		r.root.suspendedLanes = mergeLanes(r.root.suspendedLanes, lanes)
		r.mu.Unlock()
		r.passAborted = true
		if sig.subscribe != nil {
			sig.subscribe(suspenseWaiter{rec: r, lanes: lanes}, func() { r.resumeLanes(lanes) })
		}
		return nil
	}

	if sb != nil {
		r.unwindTo(wip, sb)
		sb.Suspended = true
		if sig.subscribe != nil {
			target := sb
			sig.subscribe(suspenseWaiter{rec: r, fiber: sb.ID}, func() {
				r.scheduleUpdate(scheduledUpdate{fiber: target, lane: defaultLane})
			})
		}
		r.wip = sb
		return sb
	}

	r.truncatePassQueues(queueMark)
	clearFiberEffects(wip)
	if current != nil {
		wip.memoizedState = current.memoizedState
		wip.hookCount = current.hookCount
		wip.ContextDeps = current.ContextDeps
		wip.contextMask = current.contextMask
		wip.subtreeContextMask = current.subtreeContextMask
		wip.Child = current.Child
	} else {
		wip.memoizedState = nil
		wip.hookCount = 0
		wip.ContextDeps = nil
		wip.contextMask = 0
		wip.subtreeContextMask = 0
		wip.Child = nil
	}
	if sig.subscribe != nil {
		target := wip
		sig.subscribe(suspenseWaiter{rec: r, fiber: wip.ID}, func() {
			r.scheduleUpdate(scheduledUpdate{fiber: target, lane: defaultLane, force: true})
		})
	}
	if current == nil {
		return nil
	}
	// The component keeps its last output while it waits, and updates below it still render.
	return r.bailoutOnAlreadyFinishedWork(current, wip, r.subtreeLanes)
}

func (r *reconciler) bailoutOnAlreadyFinishedWork(current, wip *fiber, renderLanes laneMask) *fiber {
	if !includesSomeLane(wip.ChildLanes, renderLanes) {
		return nil
	}
	cloneChildFibers(current, wip)
	return wip.Child
}

func cloneChildFibers(current, wip *fiber) {
	if current != nil && wip.Child != current.Child {
		panic("matrix: cloneChildFibers called with already-cloned workInProgress children")
	}
	if wip.Child == nil {
		return
	}
	curChild := wip.Child
	newChild := createWorkInProgress(curChild, curChild.PendingProps)
	newChild.ClonedWithoutUpdate = true
	wip.Child = newChild
	newChild.Return = wip
	inheritMode(newChild, wip)

	for curChild.Sibling != nil {
		curChild = curChild.Sibling
		next := createWorkInProgress(curChild, curChild.PendingProps)
		next.ClonedWithoutUpdate = true
		next.Return = wip
		inheritMode(next, wip)
		newChild.Sibling = next
		newChild = next
	}
	newChild.Sibling = nil
}

func (r *reconciler) completeUnitOfWork(unit *fiber) {
	cur := unit
	for cur != nil {
		r.completeWork(cur.Alternate, cur)
		if cur.Sibling != nil {
			r.wip = cur.Sibling
			return
		}
		cur = cur.Return
		r.wip = cur
	}
}

func completeHostNode[P any](
	r *reconciler, current, wip *fiber,
	diffFn func(prev, next *P, themeChanged bool) fiberFlags,
	createFn func(tag string, next *P, th *Theme) *HostNode,
) {
	th := r.currentTheme()
	next := wip.PendingProps.(*P)
	if current == nil || wip.StateNode == nil {
		node := createFn(wip.Name, next, th)
		wip.StateNode = node
		if hostPropsRef(next) != nil {
			wip.Flags |= flagRef
		}
		if node.props.AutoFocus {
			wip.Flags |= flagAutoFocus
		}
		appendInitialHostChildren(node, wip)
		return
	}
	themeChanged := !sameTheme(wip.StateNode.(*HostNode).theme, th)
	if !wip.ClonedWithoutUpdate || themeChanged {
		wip.Flags |= diffFn(current.MemoizedProps.(*P), next, themeChanged)
		if !valuesEqual(hostPropsRef(current.MemoizedProps), hostPropsRef(next)) {
			wip.Flags |= flagRef
		}
	}
}

func (r *reconciler) completeWork(current, wip *fiber) {
	switch wip.Tag {
	case tagContextProvider:
		if _, ok := wip.PendingProps.(contextProviderProps); ok {
			r.popContext()
		}

	case tagOffscreen:
		r.popSubtreeLanes(wip)

	case tagHostBox:
		completeHostNode(r, current, wip, diffHostProps, r.root.host.createBox)

	case tagHostText:
		completeHostNode(r, current, wip, diffHostText, r.root.host.createText)

	case tagHostPixels:
		completeHostNode(r, current, wip, diffHostPixels, r.root.host.createPixels)

	case tagPortal:
		props, _ := wip.PendingProps.(PortalProps)
		if wip.StateNode == nil {
			pNode := r.root.host.createPortal(props)
			wip.StateNode = pNode
			appendInitialHostChildren(pNode, wip)
		} else if current != nil && !wip.ClonedWithoutUpdate {
			if prev, _ := current.MemoizedProps.(PortalProps); prev != props {
				wip.Flags |= flagUpdate
			}
		}
	}

	didBailout := current != nil && current.Child == wip.Child
	if wip.Tag == tagSuspenseList && !didBailout {
		wip.Flags |= flagUpdate
	}
	var subtreeFlags fiberFlags
	var childLanes laneMask
	var subtreeCtxMask uint64
	if didBailout {
		subtreeFlags = current.SubtreeFlags & flagStaticMask
		if wip.Child != nil {
			childLanes = wip.ChildLanes
		}
		subtreeCtxMask = current.subtreeContextMask
	} else {
		for ch := wip.Child; ch != nil; ch = ch.Sibling {
			subtreeFlags |= ch.SubtreeFlags | ch.Flags
			childLanes = mergeLanes(childLanes, mergeLanes(ch.Lanes, ch.ChildLanes))
			subtreeCtxMask |= ch.contextMask | ch.subtreeContextMask
		}
	}
	wip.SubtreeFlags = subtreeFlags
	wip.subtreeContextMask = subtreeCtxMask
	if wip.Tag == tagOffscreen && wip.Hidden && wip.deferredLanes != noLanes {
		childLanes = wip.ChildLanes
		if deferred := childLanes & wip.deferredLanes; deferred != noLanes {
			childLanes = removeLanes(childLanes, deferred)
			if wip.TypeID != suspensePrimaryType {
				childLanes = mergeLanes(childLanes, offscreenLane)
			}
		}
	}
	wip.ChildLanes = childLanes
}

func (r *reconciler) readContext(id uint64) (any, bool) {
	for i := len(r.contextStack) - 1; i >= 0; i-- {
		if r.contextStack[i].id == id {
			return r.contextStack[i].value, true
		}
	}
	return nil, false
}

func contextBit(id uint64) uint64 {
	return uint64(1) << (id & 63)
}

func propagateContextChange(provider *fiber, contextID uint64, renderLanes laneMask) {
	bit := contextBit(contextID)
	var walk func(node *fiber)
	walk = func(node *fiber) {
		for f := node; f != nil; f = f.Sibling {
			if (f.contextMask|f.subtreeContextMask)&bit == 0 {
				continue
			}
			if f.Tag == tagContextProvider {
				if p, ok := f.PendingProps.(contextProviderProps); ok && p.ContextID == contextID {
					continue
				}
			}
			if f.contextMask&bit != 0 {
				for _, dep := range f.ContextDeps {
					if dep == contextID {
						f.Lanes = mergeLanes(f.Lanes, renderLanes)
						f.mustRender = true
						if f.Alternate != nil {
							f.Alternate.Lanes = mergeLanes(f.Alternate.Lanes, renderLanes)
							f.Alternate.mustRender = true
						}
						for anc := f.Return; anc != nil && anc != provider; anc = anc.Return {
							anc.ChildLanes = mergeLanes(anc.ChildLanes, renderLanes)
							if anc.Alternate != nil {
								anc.Alternate.ChildLanes = mergeLanes(anc.Alternate.ChildLanes, renderLanes)
							}
						}
						break
					}
				}
			}
			if f.Child != nil && f.subtreeContextMask&bit != 0 {
				walk(f.Child)
			}
		}
	}
	if provider.Child != nil && provider.subtreeContextMask&bit != 0 {
		walk(provider.Child)
	}
	if provider.Alternate != nil && provider.Alternate.Child != nil && provider.Alternate.Child != provider.Child && provider.Alternate.subtreeContextMask&bit != 0 {
		walk(provider.Alternate.Child)
	}
}

func (r *reconciler) findBoundary(wip *fiber, tag workTag) *fiber {
	for cur := wip.Return; cur != nil; cur = cur.Return {
		if cur.Tag != tag || cur.Flags&flagDidCapture != 0 {
			continue
		}
		if tag == tagErrorBoundary && cur.CapturedError != nil {
			continue
		}
		if tag == tagSuspense && cur.Suspended {
			continue
		}
		return cur
	}
	return nil
}

func (r *reconciler) unwindTo(wip, target *fiber) {
	for cur := wip.Return; cur != nil && cur != target; cur = cur.Return {
		switch cur.Tag {
		case tagContextProvider:
			if _, ok := cur.PendingProps.(contextProviderProps); ok {
				r.popContext()
			}
		case tagOffscreen:
			r.popSubtreeLanes(cur)
		}
	}
	r.truncatePassQueues(target.queueMark)

	target.ClonedWithoutUpdate = false
	clear(target.Deletions)
	target.Deletions = target.Deletions[:0]
	target.Flags &^= flagChildDeletion
	target.Flags |= flagDidCapture
}

func childOf(f *fiber) *fiber {
	if f == nil {
		return nil
	}
	return f.Child
}

func (r *reconciler) arrangeSuspenseList(list *fiber) {
	order, _ := list.PendingProps.(RevealOrder)
	var boundaries []*fiber
	var collect func(f *fiber)
	collect = func(f *fiber) {
		for ch := f; ch != nil; ch = ch.Sibling {
			switch ch.Tag {
			case tagSuspense:
				boundaries = append(boundaries, ch)
			case tagFragment:
				collect(ch.Child)
			}
		}
	}
	collect(list.Child)
	natural := func(b *fiber) bool { return b.Suspended && !b.forceFallback }
	// Releasing a boundary changes what the others see, so every gate is settled first.
	gates := make([]bool, len(boundaries))
	for i := range boundaries {
		gated := false
		switch order {
		case RevealForwards:
			for _, o := range boundaries[:i] {
				gated = gated || o.Suspended
			}
		case RevealBackwards:
			for _, o := range boundaries[i+1:] {
				gated = gated || o.Suspended
			}
		default:
			for j, o := range boundaries {
				gated = gated || (j != i && natural(o))
			}
		}
		gates[i] = gated
	}
	for i, b := range boundaries {
		gated := gates[i]
		if gated == b.forceFallback || (gated && b.Suspended) {
			continue
		}
		b.forceFallback = gated
		if b.Alternate != nil {
			b.Alternate.forceFallback = gated
		}
		r.scheduleUpdate(scheduledUpdate{fiber: b, lane: syncLane, force: true})
	}
}
