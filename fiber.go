package matrix

import (
	"math/bits"
	"sync/atomic"
	"time"
)

// laneMask is a 32-bit priority bitmask modeled on React's ReactFiberLane.
// Lower bit index = higher priority.
type laneMask uint32

const (
	noLanes             laneMask = 0
	syncLane            laneMask = 1 << 0 // Urgent discrete input (keypress, click, focus)
	inputContinuousLane laneMask = 1 << 1 // Continuous pointer gestures (drag, hover, wheel)
	defaultLane         laneMask = 1 << 2 // Standard state updates, timers, frame animations
	transitionLane1     laneMask = 1 << 3 // Interruptible startTransition lanes
	transitionLane2     laneMask = 1 << 4
	transitionLane3     laneMask = 1 << 5
	transitionLane4     laneMask = 1 << 6
	idleLane            laneMask = 1 << 7
	offscreenLane       laneMask = 1 << 8 // Hidden Activity background pre-render
	allTransitionLanes  laneMask = transitionLane1 | transitionLane2 | transitionLane3 | transitionLane4
	urgentLanes         laneMask = syncLane | inputContinuousLane
	allLanes            laneMask = urgentLanes | defaultLane | allTransitionLanes | idleLane | offscreenLane
)

func mergeLanes(a, b laneMask) laneMask         { return a | b }
func removeLanes(set, subset laneMask) laneMask { return set &^ subset }
func includesSomeLane(a, b laneMask) bool       { return (a & b) != noLanes }
func isSubsetOfLanes(set, sub laneMask) bool    { return (set & sub) == sub }

func highestPriorityLane(lanes laneMask) laneMask {
	if lanes == noLanes {
		return noLanes
	}
	return laneMask(1 << bits.TrailingZeros32(uint32(lanes)))
}

func isUrgent(lanes laneMask) bool {
	return includesSomeLane(lanes, urgentLanes)
}

func laneIndex(lane laneMask) int {
	if lane == noLanes {
		return -1
	}
	return bits.TrailingZeros32(uint32(lane))
}

func laneExpirationTimeout(lane laneMask) time.Duration {
	switch lane {
	case syncLane, offscreenLane:
		return 0
	case inputContinuousLane:
		return 250 * time.Millisecond
	case defaultLane:
		return 500 * time.Millisecond
	case transitionLane1, transitionLane2, transitionLane3, transitionLane4:
		return 3 * time.Second
	case idleLane:
		return 10 * time.Second
	default:
		return 5 * time.Second
	}
}

// fiberFlags tracks commit-phase side effects discovered during render.
type fiberFlags uint32

const (
	flagNone          fiberFlags = 0
	flagPlacement     fiberFlags = 1 << 0
	flagUpdate        fiberFlags = 1 << 1
	flagChildDeletion fiberFlags = 1 << 2
	flagPassive       fiberFlags = 1 << 3
	flagLayout        fiberFlags = 1 << 4
	flagDidCapture    fiberFlags = 1 << 5
	flagVisibility    fiberFlags = 1 << 6
	flagCallbacks     fiberFlags = 1 << 7
	flagPortalStatic  fiberFlags = 1 << 8
	flagWindowStatic  fiberFlags = 1 << 9
	flagInsertion     fiberFlags = 1 << 10
	flagRef           fiberFlags = 1 << 11
	flagProfile       fiberFlags = 1 << 12
	flagProfileMount  fiberFlags = 1 << 13
	flagRaster        fiberFlags = 1 << 14

	flagStaticMask fiberFlags = flagPortalStatic | flagWindowStatic
)

var nextFiberID atomic.Uint64

type workTag uint8

const (
	tagHostRoot workTag = iota
	tagHostBox
	tagHostText
	tagHostPixels
	tagFunction
	tagMemo
	tagFragment
	tagContextProvider
	tagPortal
	tagWindow
	tagErrorBoundary
	tagSuspense
	tagOffscreen
	tagStrictMode
	tagProfiler
	tagSuspenseList
)

type fiberMode uint8

const (
	modeNone    fiberMode = 0
	modeStrict  fiberMode = 1 << 0
	modeProfile fiberMode = 1 << 1
)

// fiber is a unit of work in the double-buffered Virtual DOM tree.
type fiber struct {
	ID     uint64
	Tag    workTag
	Key    string
	TypeID any
	Name   string

	StateNode any

	Return  *fiber
	Child   *fiber
	Sibling *fiber
	Index   int

	Alternate *fiber

	PendingProps       any
	MemoizedProps      any
	memoizedState      *hook
	hookBuf            []hook
	hookCount          int
	ContextDeps        []uint64
	contextMask        uint64
	subtreeContextMask uint64
	RenderFn           func(ctx any, props any) Node
	CompareFn          func(prev, next any) bool
	PendingChild       []Node

	effects   []*effect
	Deletions []*fiber

	CapturedError error
	CapturedStack string
	Suspended     bool
	forceFallback bool
	Hidden        bool
	Mode          fiberMode

	Lanes               laneMask
	ChildLanes          laneMask
	ClonedWithoutUpdate bool

	mustRender    bool
	unmounted     bool
	queueMark     int
	hostSyncSeq   uint64
	deferredLanes laneMask

	Flags        fiberFlags
	SubtreeFlags fiberFlags

	ActualDuration   time.Duration
	TreeBaseDuration time.Duration
	passDuration     time.Duration
	RenderCount      uint64
	LastCommitSeq    uint64
}

func newFiber(tag workTag, pendingProps any, key string) *fiber {
	return &fiber{
		ID:           nextFiberID.Add(1),
		Tag:          tag,
		Key:          key,
		PendingProps: pendingProps,
	}
}

func createFiberFromElement(el *Element, lanes laneMask) *fiber {
	var tag workTag
	switch el.kind {
	case kindHostBox:
		tag = tagHostBox
	case kindHostText:
		tag = tagHostText
	case kindHostPixels:
		tag = tagHostPixels
	case kindFunction:
		tag = tagFunction
	case kindMemo:
		tag = tagMemo
	case kindFragment:
		tag = tagFragment
	case kindContextProvider:
		tag = tagContextProvider
	case kindPortal:
		tag = tagPortal
	case kindWindow:
		tag = tagWindow
	case kindErrorBoundary:
		tag = tagErrorBoundary
	case kindSuspense:
		tag = tagSuspense
	case kindOffscreen:
		tag = tagOffscreen
	case kindStrictMode:
		tag = tagStrictMode
	case kindProfiler:
		tag = tagProfiler
	case kindSuspenseList:
		tag = tagSuspenseList
	}
	f := newFiber(tag, el.props, el.key)
	switch tag {
	case tagPortal:
		f.Flags |= flagPortalStatic
	case tagWindow:
		f.Flags |= flagWindowStatic
	}
	f.TypeID = el.typeID
	f.Name = el.name
	f.RenderFn = el.render
	f.CompareFn = el.compare
	f.PendingChild = el.children
	f.Lanes = lanes
	return f
}

func createWorkInProgress(current *fiber, pendingProps any) *fiber {
	wip := current.Alternate
	if wip == nil {
		wip = &fiber{
			ID:        current.ID,
			Tag:       current.Tag,
			Key:       current.Key,
			TypeID:    current.TypeID,
			Name:      current.Name,
			StateNode: current.StateNode,
			Alternate: current,
		}
		current.Alternate = wip
	} else {
		clear(wip.Deletions)
		wip.Deletions = wip.Deletions[:0]
		clear(wip.effects)
		wip.effects = wip.effects[:0]
	}

	wip.Flags = current.Flags & flagStaticMask
	wip.SubtreeFlags = flagNone
	wip.ClonedWithoutUpdate = false
	wip.mustRender = current.mustRender
	wip.deferredLanes = current.deferredLanes
	wip.PendingProps = pendingProps
	wip.TypeID = current.TypeID
	wip.Name = current.Name
	wip.RenderFn = current.RenderFn
	wip.CompareFn = current.CompareFn
	wip.PendingChild = current.PendingChild
	wip.Child = current.Child
	wip.MemoizedProps = current.MemoizedProps
	wip.memoizedState = current.memoizedState
	wip.hookCount = current.hookCount
	wip.ContextDeps = current.ContextDeps
	wip.contextMask = current.contextMask
	wip.subtreeContextMask = current.subtreeContextMask
	wip.Lanes = current.Lanes
	wip.ChildLanes = current.ChildLanes
	wip.CapturedError = current.CapturedError
	wip.CapturedStack = current.CapturedStack
	wip.Suspended = current.Suspended
	wip.forceFallback = current.forceFallback
	wip.Hidden = current.Hidden
	wip.Mode = current.Mode
	wip.Index = current.Index
	wip.RenderCount = current.RenderCount
	wip.ActualDuration = current.ActualDuration
	wip.TreeBaseDuration = current.TreeBaseDuration
	wip.LastCommitSeq = current.LastCommitSeq
	return wip
}

// reconcileChildFibers implements React's two-pass keyed child reconciliation algorithm.
func reconcileChildFibers(returnFiber, currentFirstChild *fiber, newChildren []Node, lanes laneMask) *fiber {
	if len(newChildren) == 0 {
		deleteRemainingChildren(returnFiber, currentFirstChild)
		return nil
	}

	if len(newChildren) == 1 {
		if el := nodeAsElement(newChildren[0]); el != nil {
			child := reconcileSingleElement(returnFiber, currentFirstChild, el, lanes)
			if child != nil {
				child.Return = returnFiber
				child.Index = 0
			}
			return child
		}
		deleteRemainingChildren(returnFiber, currentFirstChild)
		return nil
	}

	return reconcileChildrenArray(returnFiber, currentFirstChild, newChildren, lanes)
}

func nodeAsElement(n Node) *Element {
	switch v := n.(type) {
	case *Element:
		return v
	case TextNode:
		return Text(string(v))
	case Stack:
		return v.element()
	default:
		return nil
	}
}

func reconcileSingleElement(returnFiber, currentFirstChild *fiber, el *Element, lanes laneMask) *fiber {
	key := el.key
	child := currentFirstChild
	for child != nil {
		if child.Key == key {
			if sameElementType(child, el) {
				deleteRemainingChildren(returnFiber, child.Sibling)
				existing := useFiber(child, el)
				existing.Return = returnFiber
				inheritMode(existing, returnFiber)
				return existing
			}
			deleteRemainingChildren(returnFiber, child)
			break
		}
		deleteChild(returnFiber, child)
		child = child.Sibling
	}

	created := createFiberFromElement(el, lanes)
	created.Return = returnFiber
	inheritMode(created, returnFiber)
	created.Flags |= flagPlacement
	return created
}

func reconcileChildrenArray(returnFiber, currentFirstChild *fiber, newChildren []Node, lanes laneMask) *fiber {
	var resultingFirstChild *fiber
	var previousNewFiber *fiber

	oldFiber := currentFirstChild
	lastPlacedIndex := 0
	newIdx := 0
	var nextOldFiber *fiber

	for ; oldFiber != nil && newIdx < len(newChildren); newIdx++ {
		if oldFiber.Index > newIdx {
			nextOldFiber = oldFiber
			oldFiber = nil
		} else {
			nextOldFiber = oldFiber.Sibling
		}

		el := nodeAsElement(newChildren[newIdx])
		nf := updateSlot(returnFiber, oldFiber, el, lanes)
		if nf == nil {
			if oldFiber == nil {
				oldFiber = nextOldFiber
			}
			break
		}
		if oldFiber != nil && nf.Alternate == nil {
			deleteChild(returnFiber, oldFiber)
		}
		lastPlacedIndex = placeChild(nf, lastPlacedIndex, newIdx)
		if previousNewFiber == nil {
			resultingFirstChild = nf
		} else {
			previousNewFiber.Sibling = nf
		}
		previousNewFiber = nf
		oldFiber = nextOldFiber
	}

	if newIdx == len(newChildren) {
		deleteRemainingChildren(returnFiber, oldFiber)
		return resultingFirstChild
	}

	if oldFiber == nil {
		for ; newIdx < len(newChildren); newIdx++ {
			el := nodeAsElement(newChildren[newIdx])
			if el == nil {
				continue
			}
			nf := createFiberFromElement(el, lanes)
			nf.Return = returnFiber
			inheritMode(nf, returnFiber)
			lastPlacedIndex = placeChild(nf, lastPlacedIndex, newIdx)
			if previousNewFiber == nil {
				resultingFirstChild = nf
			} else {
				previousNewFiber.Sibling = nf
			}
			previousNewFiber = nf
		}
		return resultingFirstChild
	}

	remainingOld := oldFiber
	existingChildren := mapRemainingChildren(returnFiber, remainingOld)
	for ; newIdx < len(newChildren); newIdx++ {
		el := nodeAsElement(newChildren[newIdx])
		if el == nil {
			continue
		}
		nf := updateFromMap(existingChildren, returnFiber, newIdx, el, lanes)
		if nf != nil {
			if nf.Alternate != nil {
				if el.key != "" {
					delete(existingChildren, el.key)
				} else {
					delete(existingChildren, newIdx)
				}
			}
			lastPlacedIndex = placeChild(nf, lastPlacedIndex, newIdx)
			if previousNewFiber == nil {
				resultingFirstChild = nf
			} else {
				previousNewFiber.Sibling = nf
			}
			previousNewFiber = nf
		}
	}

	if len(existingChildren) > 0 {
		for ch := remainingOld; ch != nil; ch = ch.Sibling {
			if existingChildren[childMapKey(ch)] == ch {
				deleteChild(returnFiber, ch)
			}
		}
	}

	return resultingFirstChild
}

func updateSlot(returnFiber, oldFiber *fiber, el *Element, lanes laneMask) *fiber {
	if el == nil {
		return nil
	}
	var key string
	if oldFiber != nil {
		key = oldFiber.Key
	}
	if el.key != key {
		return nil
	}
	return updateElement(returnFiber, oldFiber, el, lanes)
}

func updateFromMap(existing map[any]*fiber, returnFiber *fiber, newIdx int, el *Element, lanes laneMask) *fiber {
	var matched *fiber
	if el.key != "" {
		matched = existing[el.key]
	} else {
		matched = existing[newIdx]
	}
	return updateElement(returnFiber, matched, el, lanes)
}

func updateElement(returnFiber, current *fiber, el *Element, lanes laneMask) *fiber {
	if current != nil && sameElementType(current, el) {
		existing := useFiber(current, el)
		existing.Return = returnFiber
		inheritMode(existing, returnFiber)
		return existing
	}
	created := createFiberFromElement(el, lanes)
	created.Return = returnFiber
	inheritMode(created, returnFiber)
	return created
}

func useFiber(current *fiber, el *Element) *fiber {
	clone := createWorkInProgress(current, el.props)
	clone.Index = 0
	clone.Sibling = nil
	clone.RenderFn = el.render
	clone.CompareFn = el.compare
	clone.PendingChild = el.children
	clone.Name = el.name
	return clone
}

func placeChild(newFiber *fiber, lastPlacedIndex, newIndex int) int {
	newFiber.Index = newIndex
	current := newFiber.Alternate
	if current != nil {
		oldIndex := current.Index
		if oldIndex < lastPlacedIndex {
			newFiber.Flags |= flagPlacement
			return lastPlacedIndex
		}
		return oldIndex
	}
	newFiber.Flags |= flagPlacement
	return lastPlacedIndex
}

func deleteChild(returnFiber, childToDelete *fiber) {
	returnFiber.Deletions = append(returnFiber.Deletions, childToDelete)
	returnFiber.Flags |= flagChildDeletion
}

func deleteRemainingChildren(returnFiber, currentFirstChild *fiber) {
	for ch := currentFirstChild; ch != nil; ch = ch.Sibling {
		deleteChild(returnFiber, ch)
	}
}

func mapRemainingChildren(returnFiber, currentFirstChild *fiber) map[any]*fiber {
	m := make(map[any]*fiber)
	for ch := currentFirstChild; ch != nil; ch = ch.Sibling {
		k := childMapKey(ch)
		if prev, dup := m[k]; dup {
			deleteChild(returnFiber, prev)
		}
		m[k] = ch
	}
	return m
}

func childMapKey(f *fiber) any {
	if f.Key != "" {
		return f.Key
	}
	return f.Index
}

func inheritMode(child, parent *fiber) {
	child.Mode = parent.Mode
	if child.Tag == tagStrictMode {
		child.Mode |= modeStrict
	}
	if child.Tag == tagProfiler {
		child.Mode |= modeProfile
	}
}

func sameElementType(f *fiber, el *Element) bool {
	if f == nil || el == nil {
		return false
	}
	return f.TypeID == el.typeID && tagMatchesKind(f.Tag, el.kind)
}

func tagMatchesKind(tag workTag, kind elementKind) bool {
	switch kind {
	case kindHostBox:
		return tag == tagHostBox
	case kindHostText:
		return tag == tagHostText
	case kindHostPixels:
		return tag == tagHostPixels
	case kindFunction:
		return tag == tagFunction
	case kindMemo:
		return tag == tagMemo
	case kindFragment:
		return tag == tagFragment
	case kindContextProvider:
		return tag == tagContextProvider
	case kindPortal:
		return tag == tagPortal
	case kindWindow:
		return tag == tagWindow
	case kindErrorBoundary:
		return tag == tagErrorBoundary
	case kindSuspense:
		return tag == tagSuspense
	case kindOffscreen:
		return tag == tagOffscreen
	case kindStrictMode:
		return tag == tagStrictMode
	case kindProfiler:
		return tag == tagProfiler
	case kindSuspenseList:
		return tag == tagSuspenseList
	default:
		return false
	}
}
