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

type renderStats struct {
	UnitsProcessed int
	FibersBailed   int
	RenderDuration time.Duration
	CommitDuration time.Duration
	Lanes          laneMask
	ExpiredLanes   laneMask
	Interrupted    bool
	SlowComponents []slowRenderRecord
}

type slowRenderRecord struct {
	Name     string
	Duration time.Duration
}

type fiberRoot struct {
	current         *fiber
	host            *hostTree
	pendingLanes    laneMask
	expiredLanes    laneMask
	expirationTimes [32]time.Time
	rootElement     Node
	suspendedLanes  laneMask
}

type contextEntry struct {
	id    uint64
	value any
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

	root          *fiberRoot
	Services      runtimeServices
	onSchedule    func(laneMask)
	shouldYield   func() bool
	strictMode    bool
	slowThreshold atomic.Int64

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
	passStartSeq  uint64
	laneCommitSeq [32]uint64
	updateScratch []stateUpdate
	oneChild      [1]Node
	renderCtx     Ctx

	scopeMu          sync.Mutex
	scopes           []laneScope
	scopeCount       atomic.Int32
	nextTransLaneBit uint32

	contextStack []contextEntry

	pendingLayoutDestroys []ownedCleanup
	pendingLayoutEffects  []*effect
	pendingPassiveEffects []*effect
	pendingPassiveMarks   []int
	pendingDestroyEffects []ownedCleanup
	stagedPassives        []*effect
	insertionEffects      []*effect
	refAttach             []*fiber
	profiled              []*fiber
	attachedRefs          map[*HostNode]attachedRef

	hostSync      []*fiber
	hostScratch   []*HostNode
	portalScratch []*HostNode
	windowScratch []WindowProps

	fatal      *effectError
	unmounting atomic.Bool
	committing bool

	asyncMu     sync.Mutex
	asyncOwners map[uint64]*asyncAction

	lastStats            renderStats
	starvationPromotions atomic.Uint64
	commitSeq            uint64
	renderSeq            uint64
}

func newReconciler(host *hostTree, services runtimeServices) *reconciler {
	hostRoot := newFiber(tagHostRoot, nil, "")
	hostRoot.Name = "HostRoot"
	root := &fiberRoot{
		current: hostRoot,
		host:    host,
	}
	hostRoot.StateNode = root

	r := &reconciler{
		root:     root,
		Services: services,
	}
	r.renderCtx.reconciler = r
	r.slowThreshold.Store(int64(8 * time.Millisecond))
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

func (r *reconciler) SetStrictMode(on bool) {
	r.mu.Lock()
	r.strictMode = on
	r.mu.Unlock()
}

func (r *reconciler) SetSlowThreshold(d time.Duration) {
	r.slowThreshold.Store(int64(d))
}

func (r *reconciler) Render(el Node) {
	r.mu.Lock()
	r.root.rootElement = el
	r.pendingSchedules = append(r.pendingSchedules, scheduledUpdate{fiber: nil, lane: syncLane})
	r.markRootUpdated(syncLane)
	cb := r.onSchedule
	r.mu.Unlock()
	if cb != nil {
		cb(syncLane)
	}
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
	settled bool
	onEnd   map[any]func()
}

func (r *reconciler) beginAsyncTransition() *asyncAction {
	return &asyncAction{}
}

func (r *reconciler) endAsyncTransition(act *asyncAction) {
	r.asyncMu.Lock()
	act.settled = true
	fns := act.onEnd
	act.onEnd = nil
	r.asyncMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// runAsyncAction runs fn on the calling worker goroutine as act, routing a
// panic to owner's nearest ErrorBoundary like an effect panic.
func (r *reconciler) runAsyncAction(act *asyncAction, owner *fiber, fn func()) {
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
	r.callRef(owner, fn)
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
	return includesSomeLane(r.RequestUpdateLane(), allTransitionLanes)
}

func (r *reconciler) pushLaneScope(scope laneScope) laneScope {
	r.scopeMu.Lock()
	defer r.scopeMu.Unlock()
	if scope.lane == noLanes {
		for i := len(r.scopes) - 1; i >= 0; i-- {
			if s := r.scopes[i]; s.owner == scope.owner && includesSomeLane(s.lane, allTransitionLanes) {
				scope.lane = s.lane
				break
			}
		}
		if scope.lane == noLanes {
			scope.lane = transitionLane1 << (r.nextTransLaneBit % 4)
			r.nextTransLaneBit++
		}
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

func (r *reconciler) ScheduleUpdateOnFiber(f *fiber, lane laneMask) {
	r.schedule(f, lane, false)
}

func (r *reconciler) schedule(f *fiber, lane laneMask, force bool) {
	r.mu.Lock()
	r.pendingSchedules = append(r.pendingSchedules, scheduledUpdate{fiber: f, lane: lane, force: force})
	r.markRootUpdated(lane)
	cb := r.onSchedule
	r.mu.Unlock()

	if cb != nil {
		cb(lane)
	}
}

func (r *reconciler) markRootUpdated(lane laneMask) {
	r.root.pendingLanes = mergeLanes(r.root.pendingLanes, lane)
	r.pendingMirror.Store(uint32(r.root.pendingLanes))
	if lane != idleLane {
		r.root.suspendedLanes = noLanes
	}
}

func (r *reconciler) resumeLanes(lanes laneMask) {
	r.mu.Lock()
	r.root.suspendedLanes = removeLanes(r.root.suspendedLanes, lanes)
	cb := r.onSchedule
	r.mu.Unlock()
	if cb != nil {
		cb(lanes)
	}
}

func (r *reconciler) drainScheduledUpdates() {
	r.mu.Lock()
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

func (r *reconciler) HasPendingWork() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return removeLanes(r.root.pendingLanes, r.root.suspendedLanes) != noLanes
}

func (r *reconciler) HasPendingUrgentWork() bool {
	return isUrgent(laneMask(r.pendingMirror.Load()))
}

func (r *reconciler) HasYieldedWork() bool {
	return r.wip != nil
}

func (r *reconciler) HasOnlyBackgroundWork() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	pending := removeLanes(r.root.pendingLanes, r.root.suspendedLanes)
	return pending != noLanes && !includesSomeLane(pending, urgentLanes|defaultLane)
}

func (r *reconciler) LastStats() renderStats {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastStats
}

func (r *reconciler) StarvationPromotions() uint64 {
	return r.starvationPromotions.Load()
}

func (r *reconciler) now() time.Time {
	if r.Services != nil {
		if clk := r.Services.Clock(); clk != nil {
			return clk.Now()
		}
	}
	return time.Now()
}

func (r *reconciler) currentTheme() Theme {
	if val, ok := r.readContext(ThemeContext.id); ok {
		if th, ok2 := val.(Theme); ok2 && th.initialized {
			return th
		}
	}
	if r.Services != nil {
		if th := r.Services.Theme(); th.initialized {
			return th
		}
	}
	return DefaultDarkTheme()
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
			if !includesSomeLane(r.root.expiredLanes, lane) {
				r.starvationPromotions.Add(1)
			}
			r.root.expiredLanes = mergeLanes(r.root.expiredLanes, lane)
		}
	}
}

func (r *reconciler) PerformWork(timeSlice time.Duration) (bool, bool) {
	if r.committing {
		return false, true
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

	r.mu.Lock()
	pending := removeLanes(r.root.pendingLanes, r.root.suspendedLanes)
	if pending == noLanes {
		r.mu.Unlock()
		return false, false
	}
	r.markStarvedLanesAsExpired(pending, r.now())

	expired := r.root.expiredLanes & pending
	nextLane := highestPriorityLane(pending)
	if includesSomeLane(nextLane, allTransitionLanes) {
		nextLane = pending & allTransitionLanes
	}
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

	renderStart := time.Now()
	deadline := renderStart.Add(timeSlice)
	r.sliceNow = renderStart
	stats := renderStats{Lanes: nextLane, ExpiredLanes: expired}

	for r.wip != nil {
		if !urgent && timeSlice > 0 {
			if shouldYield != nil && shouldYield() {
				stats.Interrupted = true
				break
			}
			if isUrgent(laneMask(r.pendingMirror.Load())) {
				stats.Interrupted = true
				break
			}
			if stats.UnitsProcessed > 0 {
				if stats.UnitsProcessed%sliceClockStride == 0 {
					r.sliceNow = time.Now()
				}
				if r.sliceNow.After(deadline) {
					stats.Interrupted = true
					break
				}
			}
		}

		r.performUnitOfWork(r.wip, &stats)
		stats.UnitsProcessed++
	}

	stats.RenderDuration = time.Since(renderStart)

	if r.passAborted {
		r.discardPass()
		r.mu.Lock()
		r.lastStats = stats
		more := removeLanes(r.root.pendingLanes, r.root.suspendedLanes) != noLanes
		r.mu.Unlock()
		return false, more
	}

	if r.wip != nil {
		r.mu.Lock()
		r.lastStats = stats
		more := removeLanes(r.root.pendingLanes, r.root.suspendedLanes) != noLanes
		r.mu.Unlock()
		return false, more
	}

	commitStart := time.Now()
	finishedWork := r.wipRoot
	r.wipRoot = nil
	r.wipRenderLanes = noLanes

	r.commitRoot(finishedWork, nextLane)
	stats.CommitDuration = time.Since(commitStart)

	r.mu.Lock()
	r.lastStats = stats
	more := removeLanes(r.root.pendingLanes, r.root.suspendedLanes) != noLanes
	r.mu.Unlock()

	return true, more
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
	r.passStartSeq = r.updateSeq.Load()
	r.wipRenderLanes = lanes
	r.subtreeLanes = lanes
	r.renderSeq = r.commitSeq + 1
	r.wipRoot = createWorkInProgress(r.root.current, nil)
	if r.strictMode {
		r.wipRoot.Mode |= modeStrict
	} else {
		r.wipRoot.Mode &^= modeStrict
	}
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

func (r *reconciler) performUnitOfWork(unit *fiber, stats *renderStats) {
	next := r.beginWork(unit.Alternate, unit, r.subtreeLanes, stats)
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
	id := ThemeContext.id
	wip.contextMask |= contextBit(id)
	if len(wip.ContextDeps) == 0 {
		wip.ContextDeps = themeContextDepsSlice
	}
}

func (r *reconciler) beginWork(current, wip *fiber, renderLanes laneMask, stats *renderStats) *fiber {
	if (wip.Tag == tagErrorBoundary || wip.Tag == tagSuspense) && wip.Flags&flagDidCapture == 0 {
		wip.queueMark = len(r.passQueues)
	}

	if wip.Tag == tagOffscreen {
		return r.updateOffscreenComponent(current, wip, renderLanes, stats)
	}

	hasWork := includesSomeLane(wip.Lanes, renderLanes) || wip.mustRender

	if wip.Tag == tagSuspense && current != nil && current.Suspended && wip.Flags&flagDidCapture == 0 && !hasWork {
		if p := current.Child; p != nil && includesSomeLane(mergeLanes(p.Lanes, p.ChildLanes), renderLanes) {
			hasWork = true
		}
	}

	if current != nil && wip.Tag == tagHostRoot && current.Child != nil && !hasWork {
		stats.FibersBailed++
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
			if wip.Tag == tagContextProvider {
				if p, ok := wip.PendingProps.(contextProviderProps); ok {
					r.contextStack = append(r.contextStack, contextEntry{id: p.ContextID, value: p.Value})
				}
			}
			stats.FibersBailed++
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

	case tagFragment, tagPortal, tagWindow, tagSuspenseList:
		wip.mustRender = false
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
		return wip.Child

	case tagProfiler:
		wip.mustRender = false
		wip.Mode |= modeProfile
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
		return wip.Child

	case tagContextProvider:
		wip.mustRender = false
		if p, ok := wip.PendingProps.(contextProviderProps); ok {
			r.contextStack = append(r.contextStack, contextEntry{id: p.ContextID, value: p.Value})
			if current != nil {
				prevP, _ := current.MemoizedProps.(contextProviderProps)
				if !valuesEqual(prevP.Value, p.Value) {
					propagateContextChange(wip, p.ContextID, renderLanes)
				}
			}
		}
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
		return wip.Child

	case tagErrorBoundary:
		wip.mustRender = false
		props, _ := wip.PendingProps.(errorBoundaryProps)
		if wip.CapturedError != nil {
			var fallbackNode Node
			if props.Fallback != nil {
				reset := func() {
					lane := r.RequestUpdateLane()
					r.mu.Lock()
					r.pendingSchedules = append(r.pendingSchedules, scheduledUpdate{fiber: wip, lane: lane, resetBoundary: true})
					r.markRootUpdated(lane)
					cb := r.onSchedule
					r.mu.Unlock()
					if cb != nil {
						cb(lane)
					}
				}
				stack, err := catchRenderPanic(func() {
					fallbackNode = props.Fallback(wip.CapturedError, wip.CapturedStack, reset)
				})
				if err != nil {
					return r.throwToBoundary(wip, err, stack)
				}
			}
			wip.Child = r.reconcileOnlyChild(wip, childOf(current), fallbackNode, renderLanes)
			return wip.Child
		}
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
		return wip.Child

	case tagSuspense:
		wip.mustRender = false
		return r.updateSuspenseComponent(current, wip, renderLanes)

	case tagStrictMode:
		wip.mustRender = false
		wip.Mode |= modeStrict
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
		return wip.Child

	case tagFunction, tagMemo:
		return r.updateFunctionComponent(current, wip, renderLanes, propsSame, stats)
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
		kind:     kindOffscreen,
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
		kind:   kindFragment,
		typeID: suspenseFallbackType,
		name:   "Suspense.Fallback",
	}
	if !isNilNode(props.Fallback) {
		fallback.children = normalizeChildren([]Node{props.Fallback})
	}
	wip.Child = reconcileChildFibers(wip, childOf(current), []Node{primary, fallback}, renderLanes)
	return wip.Child
}

func (r *reconciler) updateOffscreenComponent(current, wip *fiber, renderLanes laneMask, stats *renderStats) *fiber {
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
		if suspended || !includesSomeLane(renderLanes, offscreenLane) {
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
		stats.FibersBailed++
		return r.bailoutOnAlreadyFinishedWork(current, wip, allLanes)
	}

	if current != nil && wasHidden {
		wip.Flags |= flagVisibility
		r.pushSubtreeLanes(wip)
		wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, allLanes)
		return wip.Child
	}
	if !ownWork {
		stats.FibersBailed++
		return r.bailoutOnAlreadyFinishedWork(current, wip, renderLanes)
	}
	wip.Child = reconcileChildFibers(wip, childOf(current), wip.PendingChild, renderLanes)
	return wip.Child
}

var errFewerHooks = errors.New("matrix: rendered fewer hooks than during the previous render (hooks must be called unconditionally in the same order)")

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
	clear(wip.effects)
	wip.effects = wip.effects[:0]
	wip.Flags &^= flagPassive | flagLayout | flagInsertion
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
			if err, ok := rec.(error); ok {
				caughtErr = err
			} else {
				caughtErr = fmt.Errorf("%v", rec)
			}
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

func (r *reconciler) updateFunctionComponent(current, wip *fiber, renderLanes laneMask, propsSame bool, stats *renderStats) *fiber {
	profile := wip.Mode&modeProfile != 0
	var start time.Time
	if profile {
		start = time.Now()
	}
	strict := wip.Mode&modeStrict != 0
	isMount := current == nil || current.memoizedState == nil
	mustRender := wip.mustRender
	wip.mustRender = false
	queueMark := len(r.passQueues)
	wip.RenderCount++
	wip.LastCommitSeq = r.renderSeq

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

	if profile {
		now := time.Now()
		r.sliceNow = now
		dur := now.Sub(start)
		wip.ActualDuration = dur
		if slow := time.Duration(r.slowThreshold.Load()); slow > 0 && dur > slow {
			stats.SlowComponents = append(stats.SlowComponents, slowRenderRecord{Name: wip.Name, Duration: dur})
		}
	}

	if suspended {
		return r.handleSuspension(current, wip, queueMark, suspSig)
	}

	if caughtErr != nil {
		return r.throwToBoundary(wip, caughtErr, caughtStack)
	}

	if !isMount && propsSame && !mustRender && !stateChanged {
		for cur, w := current.memoizedState, wip.memoizedState; cur != nil && w != nil; cur, w = cur.next, w.next {
			if w.kind == hookEffect || w.kind == hookLayoutEffect {
				w.memoizedState = cur.memoizedState
			}
		}
		clear(wip.effects)
		wip.effects = wip.effects[:0]
		wip.Flags &^= flagPassive | flagLayout | flagInsertion
		stats.FibersBailed++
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
		eb.CapturedError = err
		eb.CapturedStack = stack
		if props, ok := eb.PendingProps.(errorBoundaryProps); ok && props.OnError != nil {
			r.callRef(eb, func() { props.OnError(err, stack) })
		}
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
			if e, ok := rec.(error); ok {
				err = e
			} else {
				err = fmt.Errorf("%v", rec)
			}
			stack = string(debug.Stack())
		}
	}()
	fn()
	return "", nil
}

func (r *reconciler) handleSuspension(current, wip *fiber, queueMark int, sig suspenseSignal) *fiber {
	sb := r.findBoundary(wip, tagSuspense)

	if sb != nil && sb.Alternate != nil && !sb.Alternate.Suspended &&
		r.wipRenderLanes != noLanes && isSubsetOfLanes(allTransitionLanes, r.wipRenderLanes) {
		lanes := r.wipRenderLanes
		r.mu.Lock()
		r.root.suspendedLanes = mergeLanes(r.root.suspendedLanes, lanes)
		r.mu.Unlock()
		r.passAborted = true
		if sig.subscribe != nil {
			sig.subscribe(suspenseWaiter{rec: r, kind: waitTransition, lanes: lanes}, func() { r.resumeLanes(lanes) })
		}
		return nil
	}

	if sb != nil {
		r.unwindTo(wip, sb)
		sb.Suspended = true
		if sig.subscribe != nil {
			target := sb
			sig.subscribe(suspenseWaiter{rec: r, kind: waitBoundary, fiber: sb.ID}, func() {
				r.ScheduleUpdateOnFiber(target, defaultLane)
			})
		}
		r.wip = sb
		return sb
	}

	r.truncatePassQueues(queueMark)
	clear(wip.effects)
	wip.effects = wip.effects[:0]
	wip.Flags &^= flagPassive | flagLayout | flagInsertion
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
		sig.subscribe(suspenseWaiter{rec: r, kind: waitComponent, fiber: wip.ID}, func() {
			r.schedule(target, defaultLane, true)
		})
	}
	return nil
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

func (r *reconciler) completeWork(current, wip *fiber) {
	switch wip.Tag {
	case tagContextProvider:
		if _, ok := wip.PendingProps.(contextProviderProps); ok && len(r.contextStack) > 0 {
			r.contextStack = r.contextStack[:len(r.contextStack)-1]
		}

	case tagOffscreen:
		r.popSubtreeLanes(wip)

	case tagHostBox:
		th := r.currentTheme()
		props, _ := wip.PendingProps.(Props)
		if current != nil && wip.StateNode != nil {
			node, _ := wip.StateNode.(*HostNode)
			themeChanged := node != nil && node.theme != th
			if !wip.ClonedWithoutUpdate || themeChanged {
				prevProps, _ := current.MemoizedProps.(Props)
				wip.Flags |= diffHostProps(&prevProps, &props, themeChanged)
				if refChanged(prevProps.Ref, props.Ref) {
					wip.Flags |= flagRef
				}
			}
		} else {
			node := r.root.host.createBox(wip.Name, props, th)
			wip.StateNode = node
			if props.Ref != nil {
				wip.Flags |= flagRef
			}
			appendInitialHostChildren(node, wip)
		}

	case tagHostText:
		th := r.currentTheme()
		payload, _ := wip.PendingProps.(hostTextPayload)
		if current != nil && wip.StateNode != nil {
			node, _ := wip.StateNode.(*HostNode)
			themeChanged := node != nil && node.theme != th
			if !wip.ClonedWithoutUpdate || themeChanged {
				prevPayload, _ := current.MemoizedProps.(hostTextPayload)
				wip.Flags |= diffHostText(&prevPayload, &payload, themeChanged)
				if refChanged(prevPayload.props.Ref, payload.props.Ref) {
					wip.Flags |= flagRef
				}
			}
		} else {
			node := r.root.host.createText(wip.Name, payload, th)
			wip.StateNode = node
			if payload.props.Ref != nil {
				wip.Flags |= flagRef
			}
		}

	case tagHostPixels:
		th := r.currentTheme()
		payload, _ := wip.PendingProps.(hostPixelsPayload)
		if current != nil && wip.StateNode != nil {
			node, _ := wip.StateNode.(*HostNode)
			themeChanged := node != nil && node.theme != th
			if !wip.ClonedWithoutUpdate || themeChanged {
				prevPayload, _ := current.MemoizedProps.(hostPixelsPayload)
				wip.Flags |= diffHostPixels(&prevPayload, &payload, themeChanged)
				if refChanged(prevPayload.props.Ref, payload.props.Ref) {
					wip.Flags |= flagRef
				}
			}
		} else {
			node := r.root.host.createPixels(wip.Name, payload, th)
			wip.StateNode = node
			if payload.props.Ref != nil {
				wip.Flags |= flagRef
			}
		}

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

	if wip.Tag == tagSuspenseList {
		r.arrangeSuspenseList(wip)
	}

	didBailout := current != nil && current.Child == wip.Child
	var subtreeFlags fiberFlags
	var childLanes laneMask
	var treeDur time.Duration
	var passDur time.Duration
	var subtreeCtxMask uint64
	if wip.LastCommitSeq == r.renderSeq {
		passDur = wip.ActualDuration
	}
	if didBailout {
		subtreeFlags = current.SubtreeFlags & flagStaticMask
		childLanes = wip.ChildLanes
		treeDur = wip.ActualDuration + (current.TreeBaseDuration - current.ActualDuration)
		subtreeCtxMask = current.subtreeContextMask
	} else {
		treeDur = wip.ActualDuration
		for ch := wip.Child; ch != nil; ch = ch.Sibling {
			subtreeFlags |= ch.SubtreeFlags | ch.Flags
			passDur += ch.passDuration
			childLanes = mergeLanes(childLanes, mergeLanes(ch.Lanes, ch.ChildLanes))
			treeDur += ch.TreeBaseDuration
			subtreeCtxMask |= ch.contextMask | ch.subtreeContextMask
		}
	}
	wip.passDuration = passDur
	wip.SubtreeFlags = subtreeFlags
	wip.subtreeContextMask = subtreeCtxMask
	if wip.Tag == tagProfiler && (current == nil || !wip.ClonedWithoutUpdate || subtreeFlags&^flagStaticMask != flagNone) {
		wip.Flags |= flagProfile
		if current == nil {
			wip.Flags |= flagProfileMount
		}
	}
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
	wip.TreeBaseDuration = treeDur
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
			if _, ok := cur.PendingProps.(contextProviderProps); ok && len(r.contextStack) > 0 {
				r.contextStack = r.contextStack[:len(r.contextStack)-1]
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
	for i, b := range boundaries {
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
		if gated == b.forceFallback || (gated && b.Suspended) {
			continue
		}
		b.forceFallback = gated
		if b.Alternate != nil {
			b.Alternate.forceFallback = gated
		}
		r.schedule(b, syncLane, true)
	}
}
