package matrix

import (
	"math/bits"
	"runtime/debug"
	"slices"
	"time"
)

func (r *reconciler) commitRoot(finishedWork *fiber, committedLanes laneMask) {
	r.committing = true
	defer func() { r.committing = false }()

	clear(r.pendingLayoutDestroys)
	r.pendingLayoutDestroys = r.pendingLayoutDestroys[:0]
	clear(r.pendingLayoutEffects)
	r.pendingLayoutEffects = r.pendingLayoutEffects[:0]

	for _, q := range r.passQueues {
		q.commitProcessed()
	}
	clear(r.passQueues)
	r.passQueues = r.passQueues[:0]
	for lanes := committedLanes; lanes != noLanes; {
		idx := bits.TrailingZeros32(uint32(lanes))
		lanes &^= 1 << idx
		r.laneCommitSeq[idx] = r.passStartSeq
	}

	r.insertionEffects = r.insertionEffects[:0]
	r.collectInsertionEffects(finishedWork)
	r.runEffects(r.insertionEffects)
	clear(r.insertionEffects)
	r.insertionEffects = r.insertionEffects[:0]

	r.contextStack = r.contextStack[:0]
	r.hostSync = r.hostSync[:0]
	clear(r.suspenseLists)
	r.suspenseLists = r.suspenseLists[:0]
	r.commitMutationEffects(finishedWork, false)
	r.contextStack = r.contextStack[:0]
	for _, hp := range r.hostSync {
		r.syncHostChildren(hp)
	}
	clear(r.hostSync)
	r.hostSync = r.hostSync[:0]

	r.portalScratch = r.portalScratch[:0]
	walkStatic(finishedWork, flagPortalStatic, func(f *fiber) {
		node, _ := f.StateNode.(*HostNode)
		r.portalScratch = append(r.portalScratch, node)
	})

	r.windowScratch = r.windowScratch[:0]
	walkStatic(finishedWork, flagWindowStatic, func(f *fiber) {
		wp, _ := f.PendingProps.(WindowProps)
		r.windowScratch = append(r.windowScratch, wp)
	})

	r.mu.Lock()
	r.root.current = finishedWork
	r.root.host.setPortals(r.portalScratch)
	r.root.host.setWindows(r.windowScratch)
	remaining := mergeLanes(finishedWork.Lanes, finishedWork.ChildLanes)
	for _, s := range r.pendingSchedules {
		remaining = mergeLanes(remaining, s.lane)
	}
	if len(r.pendingErrors) > 0 {
		remaining = mergeLanes(remaining, syncLane)
	}
	r.root.pendingLanes = remaining
	r.pendingMirror.Store(uint32(remaining))
	r.root.suspendedLanes &= remaining
	r.root.expiredLanes = removeLanes(r.root.expiredLanes, committedLanes) & remaining
	for i := range numLanes {
		if !includesSomeLane(remaining, laneMask(1<<i)) {
			r.root.expirationTimes[i] = time.Time{}
		}
	}
	r.mu.Unlock()
	clear(r.portalScratch)
	clear(r.windowScratch)

	if len(r.suspenseLists) > 0 {
		for _, list := range r.suspenseLists {
			r.arrangeSuspenseList(list)
		}
		clear(r.suspenseLists)
		r.suspenseLists = r.suspenseLists[:0]
	}

	if len(r.root.host.layoutNotify) > 0 || len(r.pendingLayoutDestroys) > 0 || len(r.refAttach) > 0 || len(r.pendingLayoutEffects) > 0 || len(r.caughtBoundaries) > 0 {
		// Updates scheduled from layout observers, layout effects, refs, and
		// OnError are urgent, so they render before this commit is painted.
		r.RunWithUrgentLane(func() {
			r.root.host.resetAfterCommit()
			for _, d := range r.pendingLayoutDestroys {
				r.callGuarded(d.owner, d.fn)
			}
			clear(r.pendingLayoutDestroys)
			r.pendingLayoutDestroys = r.pendingLayoutDestroys[:0]
			for _, f := range r.refAttach {
				r.attachRef(f)
			}
			clear(r.refAttach)
			r.refAttach = r.refAttach[:0]
			r.runEffects(r.pendingLayoutEffects)
			clear(r.pendingLayoutEffects)
			r.pendingLayoutEffects = r.pendingLayoutEffects[:0]
			for _, eb := range r.caughtBoundaries {
				r.reportCaught(eb, eb.CapturedError, eb.CapturedStack)
			}
			clear(r.caughtBoundaries)
			r.caughtBoundaries = r.caughtBoundaries[:0]
		})
	}

	if len(r.stagedPassives) > 0 {
		r.mu.Lock()
		r.pendingPassiveEffects = append(r.pendingPassiveEffects, r.stagedPassives...)
		r.pendingPassiveMarks = append(r.pendingPassiveMarks, len(r.pendingPassiveEffects))
		r.mu.Unlock()
		clear(r.stagedPassives)
		r.stagedPassives = r.stagedPassives[:0]
	}
}

func (r *reconciler) commitMutationEffects(f *fiber, inHidden bool) {
	if f == nil {
		return
	}

	if r.pushProvider(f) {
		defer r.popContext()
	}

	if f.Flags&flagChildDeletion != 0 {
		for _, del := range f.Deletions {
			r.collectSubtreeCleanups(del, true)
		}
		clear(f.Deletions)
		f.Deletions = f.Deletions[:0]
		r.markHostSync(f)
	}
	if f.Flags&flagPlacement != 0 {
		r.markHostSync(f.Return)
	}

	if f.Tag == tagOffscreen {
		if f.Flags&flagVisibility != 0 {
			r.markHostSync(f.Return)
		}
		if f.Hidden {
			if f.Flags&flagVisibility != 0 && !inHidden {
				r.collectSubtreeCleanups(f, false)
			}
			if f.SubtreeFlags&^flagStaticMask != flagNone {
				r.commitMutationEffectsChildren(f, true)
			}
			return
		}
		if f.Flags&flagVisibility != 0 && !inHidden {
			if f.SubtreeFlags&^flagStaticMask != flagNone {
				r.commitMutationEffectsChildren(f, false)
			}
			r.reappearSubtreeEffects(f)
			return
		}
	}

	if f.SubtreeFlags&^flagStaticMask != flagNone {
		r.commitMutationEffectsChildren(f, inHidden)
	}

	if f.Flags&flagRef != 0 && !inHidden {
		if node, ok := f.StateNode.(*HostNode); ok {
			r.detachRef(node)
		}
		r.refAttach = append(r.refAttach, f)
	}
	if f.Flags&flagAutoFocus != 0 {
		r.root.host.requestAutoFocus(f.StateNode.(*HostNode).props)
	}
	if f.Tag == tagSuspenseList && f.Flags&flagUpdate != 0 && !inHidden {
		r.suspenseLists = append(r.suspenseLists, f)
	}
	if f.Tag == tagErrorBoundary && f.Flags&flagDidCapture != 0 {
		r.caughtBoundaries = append(r.caughtBoundaries, f)
	}

	if f.Flags&(flagUpdate|flagCallbacks) != 0 {
		r.commitHostUpdate(f, inHidden)
	}

	if len(f.effects) > 0 {
		if !inHidden {
			for _, eff := range f.effects {
				r.stageEffect(eff)
			}
		}
		clear(f.effects)
		f.effects = f.effects[:0]
	}
}

func (r *reconciler) stageEffect(eff *effect) {
	eff.state.cleaned = false
	eff.queuedPass = r.passSeq
	switch eff.kind {
	case effectInsertion:
	case effectLayout:
		r.pendingLayoutEffects = append(r.pendingLayoutEffects, eff)
	default:
		r.stagedPassives = append(r.stagedPassives, eff)
	}
}

func (r *reconciler) commitHostUpdate(f *fiber, inHidden bool) {
	node, ok := f.StateNode.(*HostNode)
	if !ok || node == nil {
		return
	}
	// Box, Row, Col and Grid share one host node, as Text and RichText do, so the tag follows the element.
	node.tag = f.Name
	switch f.Tag {
	case tagPortal:
		if props, ok := f.PendingProps.(PortalProps); ok && f.Flags&flagUpdate != 0 {
			r.root.host.updatePortal(node, props)
		}
	case tagHostBox:
		r.root.host.commitProps(node, f.PendingProps.(*Props), r.currentTheme(), f.Flags, !inHidden, false)
	case tagHostText:
		r.root.host.commitTextUpdate(node, f.PendingProps.(*hostTextPayload), r.currentTheme(), f.Flags, !inHidden)
	case tagHostPixels:
		r.root.host.commitPixelsUpdate(node, f.PendingProps.(*hostPixelsPayload), r.currentTheme(), f.Flags, !inHidden)
	}
}

func (r *reconciler) commitMutationEffectsChildren(f *fiber, inHidden bool) {
	for ch := f.Child; ch != nil; ch = ch.Sibling {
		r.commitMutationEffects(ch, inHidden)
	}
}

func (r *reconciler) reappearSubtreeEffects(f *fiber) {
	if f == nil {
		return
	}
	for ch := f.Child; ch != nil; ch = ch.Sibling {
		if ch.Tag == tagOffscreen && ch.Hidden {
			continue
		}
		r.reappearSubtreeEffects(ch)
	}
	if f.Tag == tagSuspenseList && !slices.Contains(r.suspenseLists, f) {
		r.suspenseLists = append(r.suspenseLists, f)
	}
	if f.Tag != tagPortal && hostPropsRef(f.PendingProps) != nil {
		if node, ok := f.StateNode.(*HostNode); ok && node != nil {
			if _, attached := r.attachedRefs[node]; !attached && !slices.Contains(r.refAttach, f) {
				r.refAttach = append(r.refAttach, f)
			}
		}
	}
	for hk := f.memoizedState; hk != nil; hk = hk.next {
		eff, ok := hk.memoizedState.(*effect)
		if !ok || eff == nil || eff.create == nil || eff.state == nil || eff.kind == effectInsertion {
			continue
		}
		eff.state.cleaned = false
		if eff.state.active || eff.queuedPass == r.passSeq {
			continue
		}
		r.stageEffect(eff)
	}
}

func (r *reconciler) collectSubtreeCleanups(f *fiber, unmount bool) {
	if f == nil {
		return
	}
	if unmount {
		f.unmounted = true
		if f.Alternate != nil {
			f.Alternate.unmounted = true
		}
	}
	if node, ok := f.StateNode.(*HostNode); ok && f.Tag != tagPortal {
		r.detachRef(node)
	}
	for ch := f.Child; ch != nil; ch = ch.Sibling {
		r.collectSubtreeCleanups(ch, unmount)
	}
	for hk := f.memoizedState; hk != nil; hk = hk.next {
		if unmount && hk.queue != nil {
			hk.queue.kill()
		}
		if eff, ok := hk.memoizedState.(*effect); ok && eff != nil && eff.state != nil {
			if !unmount && eff.kind == effectInsertion {
				continue
			}
			destroy := eff.state.destroy
			eff.state.destroy, eff.state.active, eff.state.cleaned = nil, false, true
			if destroy != nil {
				if eff.kind != effectPassive {
					r.pendingLayoutDestroys = append(r.pendingLayoutDestroys, ownedCleanup{fn: destroy, owner: f})
				} else {
					r.mu.Lock()
					r.pendingDestroyEffects = append(r.pendingDestroyEffects, ownedCleanup{fn: destroy, owner: f})
					r.mu.Unlock()
				}
			}
		}
	}
}

func (r *reconciler) markHostSync(f *fiber) {
	for cur := f; cur != nil; cur = cur.Return {
		switch cur.Tag {
		case tagHostBox, tagPortal, tagHostRoot:
			if cur.hostSyncSeq != r.passSeq {
				cur.hostSyncSeq = r.passSeq
				r.hostSync = append(r.hostSync, cur)
			}
			return
		}
	}
}

func (r *reconciler) syncHostChildren(parent *fiber) {
	var node *HostNode
	if parent.Tag == tagHostRoot {
		node = r.root.host.Root
	} else {
		node, _ = parent.StateNode.(*HostNode)
	}
	if node == nil {
		return
	}
	r.hostScratch = r.hostScratch[:0]
	collectDirectHostChildren(parent, &r.hostScratch)
	r.root.host.syncChildren(node, r.hostScratch)
	clear(r.hostScratch)
}

func collectDirectHostChildren(f *fiber, out *[]*HostNode) {
	for ch := f.Child; ch != nil; ch = ch.Sibling {
		if ch.Tag == tagOffscreen && ch.Hidden {
			continue
		}
		switch ch.Tag {
		case tagHostBox, tagHostText, tagHostPixels:
			if hn, ok := ch.StateNode.(*HostNode); ok {
				*out = append(*out, hn)
			}
		case tagPortal:
			continue
		default:
			collectDirectHostChildren(ch, out)
		}
	}
}

// walkStatic visits every fiber of the visible tree under f that carries flag, one of flagStaticMask.
func walkStatic(f *fiber, flag fiberFlags, visit func(*fiber)) {
	if f.Tag == tagOffscreen && f.Hidden {
		return
	}
	if f.Flags&flag != 0 {
		visit(f)
	}
	if f.SubtreeFlags&flag != 0 {
		for ch := f.Child; ch != nil; ch = ch.Sibling {
			walkStatic(ch, flag, visit)
		}
	}
}

func appendInitialHostChildren(parent *HostNode, f *fiber) {
	var children []*HostNode
	collectDirectHostChildren(f, &children)
	for _, ch := range children {
		parent.appendChild(ch)
	}
}

func (r *reconciler) FlushPassiveEffects() {
	r.mu.Lock()
	destroys := r.pendingDestroyEffects
	r.pendingDestroyEffects = nil
	passives := r.pendingPassiveEffects
	r.pendingPassiveEffects = nil
	marks := r.pendingPassiveMarks
	r.pendingPassiveMarks = nil
	r.mu.Unlock()

	for _, d := range destroys {
		r.callGuarded(d.owner, d.fn)
	}
	start := 0
	for _, end := range marks {
		r.runEffects(passives[start:end])
		start = end
	}
}

func (r *reconciler) runEffects(effs []*effect) {
	for _, eff := range effs {
		r.destroyEffect(eff)
	}
	for _, eff := range effs {
		r.createEffect(eff)
	}
}

// Once the tree unmounts, the state of every effect belongs to [reconciler.Unmount]. It can still be
// running when an effect that called [Root.Unmount] returns, if a cleanup outlasted the grace period.
func (r *reconciler) destroyEffect(eff *effect) {
	if r.unmounting.Load() {
		return
	}
	destroy := eff.state.destroy
	eff.state.destroy, eff.state.active = nil, false
	r.callGuarded(eff.fiber, destroy)
}

func (r *reconciler) createEffect(eff *effect) {
	if r.unmounting.Load() || eff.state.cleaned || eff.create == nil {
		return
	}
	var destroy Cleanup
	create := func() bool { return r.callGuarded(eff.fiber, func() { destroy = eff.create() }) }
	if eff.strictDoubleMount {
		eff.strictDoubleMount = false
		if create() {
			r.callGuarded(eff.fiber, destroy)
		}
	}
	if !create() {
		return
	}
	if r.unmounting.Load() || eff.state.cleaned {
		r.callGuarded(eff.fiber, destroy)
		return
	}
	eff.state.destroy, eff.state.active = destroy, true
}

// callGuarded runs fn, which may be nil, for owner and reports whether it returned. A panic goes to
// owner's nearest ErrorBoundary.
func (r *reconciler) callGuarded(owner *fiber, fn func()) (ok bool) {
	defer func() {
		if rec := recover(); rec != nil {
			r.captureEffectError(owner, rec)
		}
	}()
	if fn != nil {
		fn()
	}
	return true
}

func (r *reconciler) captureEffectError(owner *fiber, rec any) {
	if r.unmounting.Load() {
		return
	}
	ee := effectError{owner: owner, err: recoveredError(rec), stack: string(debug.Stack())}
	r.schedule(syncLane, func() {
		r.pendingErrors = append(r.pendingErrors, ee)
		r.markRootUpdated(syncLane)
	})
}

func findCommittedFiberByID(root *fiber, id uint64) *fiber {
	if root == nil {
		return nil
	}
	if root.ID == id {
		return root
	}
	for ch := root.Child; ch != nil; ch = ch.Sibling {
		if found := findCommittedFiberByID(ch, id); found != nil {
			return found
		}
	}
	return nil
}

func (r *reconciler) routeEffectError(e effectError) {
	for cur := e.owner; cur != nil; cur = cur.Return {
		if cur.unmounted || cur.Tag != tagErrorBoundary {
			continue
		}
		committed := findCommittedFiberByID(r.root.current, cur.ID)
		if committed == nil || committed.unmounted {
			continue
		}
		if committed.fallbackShown && !e.owner.unmounted {
			// The error comes from the fallback itself, which an outer boundary must take.
			continue
		}
		// A boundary that has already failed is replacing, or has replaced, the children this
		// error comes from.
		if committed.CapturedError == nil {
			committed.CapturedError, committed.CapturedStack = e.err, e.stack
			if alt := committed.Alternate; alt != nil {
				alt.CapturedError, alt.CapturedStack = e.err, e.stack
			}
			markUpdateLaneFromFiberToRoot(committed, syncLane)
		}
		r.reportCaught(committed, e.err, e.stack)
		return
	}
	if r.fatal == nil {
		r.fatal = &e
	}
}

func (r *reconciler) Unmount() {
	r.unmounting.Store(true)
	r.asyncMu.Lock()
	running := make([]*asyncAction, 0, len(r.asyncOwners))
	for _, act := range r.asyncOwners {
		running = append(running, act)
	}
	r.asyncMu.Unlock()
	for _, act := range running {
		r.atomically(func() { r.releaseHeld(act, noLanes) })
	}
	r.mu.Lock()
	cur := r.root.current
	r.mu.Unlock()
	if cur != nil {
		r.collectSubtreeCleanups(cur, true)
	}
	for node := range r.attachedRefs {
		r.detachRef(node)
	}
	for _, d := range r.pendingLayoutDestroys {
		r.callGuarded(d.owner, d.fn)
	}
	clear(r.pendingLayoutDestroys)
	r.pendingLayoutDestroys = r.pendingLayoutDestroys[:0]
	r.FlushPassiveEffects()
}

func sameScroll(a, b *ScrollOffset) bool {
	return a == b || (a != nil && b != nil && *a == *b)
}

func sameHostMeta(a, b *Props) bool {
	return sameScroll(a.Scroll, b.Scroll) &&
		a.ID == b.ID &&
		a.Focusable == b.Focusable &&
		a.AutoFocus == b.AutoFocus &&
		a.TabIndex == b.TabIndex &&
		a.FocusTrap == b.FocusTrap &&
		a.Cursor == b.Cursor
}

func diffHostProps(a, b *Props, themeChanged bool) fiberFlags {
	if themeChanged || !sameHostMeta(a, b) || !sameStyle(&a.Style, &b.Style) || (a.OnLayout == nil && b.OnLayout != nil) {
		return flagUpdate
	}
	return flagCallbacks
}

func diffHostText(a, b *hostTextPayload, themeChanged bool) fiberFlags {
	if a.text != b.text || !spansEqual(a.spans, b.spans) || !slices.Equal(a.levels, b.levels) ||
		a.goesOn != b.goesOn || a.lead != b.lead {
		return flagUpdate
	}
	return diffHostProps(&a.props, &b.props, themeChanged)
}

func diffHostPixels(a, b *hostPixelsPayload, themeChanged bool) fiberFlags {
	if a.mode != b.mode || (a.draw == nil) != (b.draw == nil) || !valuesEqual(a.data, b.data) {
		return flagUpdate | flagRaster
	}
	return diffHostProps(&a.props, &b.props, themeChanged)
}

func hostPropsOnlyPositionChanged(a, b *Props) bool {
	if !sameHostMeta(a, b) {
		return false
	}
	sa, sb := a.Style, b.Style
	sa.Top, sb.Top = OptInt{}, OptInt{}
	sa.Right, sb.Right = OptInt{}, OptInt{}
	sa.Bottom, sb.Bottom = OptInt{}, OptInt{}
	sa.Left, sb.Left = OptInt{}, OptInt{}
	sa.TranslateX, sb.TranslateX = 0, 0
	sa.TranslateY, sb.TranslateY = 0, 0
	return sameStyle(&sa, &sb)
}

func hostPropsRef(v any) any {
	switch p := v.(type) {
	case *Props:
		return p.Ref
	case *hostTextPayload:
		return p.props.Ref
	case *hostPixelsPayload:
		return p.props.Ref
	default:
		return nil
	}
}

type attachedRef struct {
	ref     any
	cleanup Cleanup
	owner   *fiber
}

func (r *reconciler) attachRef(f *fiber) {
	node, ok := f.StateNode.(*HostNode)
	refVal := hostPropsRef(f.PendingProps)
	if !ok || node == nil || refVal == nil {
		return
	}
	at := attachedRef{ref: refVal, owner: f}
	switch ref := refVal.(type) {
	case *Ref[*HostNode]:
		ref.Current = node
	case func(*HostNode):
		r.callGuarded(f, func() { ref(node) })
	case func(*HostNode) Cleanup:
		r.callGuarded(f, func() { at.cleanup = ref(node) })
	default:
		return
	}
	if r.attachedRefs == nil {
		r.attachedRefs = make(map[*HostNode]attachedRef)
	}
	r.attachedRefs[node] = at
}

func (r *reconciler) detachRef(node *HostNode) {
	at, ok := r.attachedRefs[node]
	if !ok {
		return
	}
	delete(r.attachedRefs, node)
	if at.cleanup != nil {
		r.callGuarded(at.owner, at.cleanup)
		return
	}
	switch ref := at.ref.(type) {
	case *Ref[*HostNode]:
		ref.Current = nil
	case func(*HostNode):
		r.callGuarded(at.owner, func() { ref(nil) })
	case func(*HostNode) Cleanup:
		r.callGuarded(at.owner, func() { ref(nil) })
	}
}

func (r *reconciler) collectInsertionEffects(f *fiber) {
	if f == nil {
		return
	}
	if f.SubtreeFlags&flagInsertion != 0 {
		for ch := f.Child; ch != nil; ch = ch.Sibling {
			r.collectInsertionEffects(ch)
		}
	}
	for _, eff := range f.effects {
		if eff.kind != effectInsertion {
			continue
		}
		eff.state.cleaned = false
		r.insertionEffects = append(r.insertionEffects, eff)
	}
}
