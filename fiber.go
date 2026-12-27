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
	noLanes        laneMask = 0
	syncLane       laneMask = 1 << 0 // Urgent discrete input (keypress, click, focus)
	defaultLane    laneMask = 1 << 1 // Standard state updates, timers, frame animations
	transitionLane laneMask = 1 << 2 // Interruptible startTransition lane
	offscreenLane  laneMask = 1 << 3 // Hidden Activity background pre-render
	numLanes                = 4
	urgentLanes    laneMask = syncLane
	allLanes       laneMask = syncLane | defaultLane | transitionLane | offscreenLane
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
	case defaultLane:
		return 500 * time.Millisecond
	case transitionLane:
		return 3 * time.Second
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
	flagEffect        fiberFlags = 1 << 3
	flagDidCapture    fiberFlags = 1 << 4
	flagVisibility    fiberFlags = 1 << 5
	flagCallbacks     fiberFlags = 1 << 6
	flagPortalStatic  fiberFlags = 1 << 7
	flagWindowStatic  fiberFlags = 1 << 8
	flagInsertion     fiberFlags = 1 << 9
	flagRef           fiberFlags = 1 << 10
	flagRaster        fiberFlags = 1 << 11
	flagAutoFocus     fiberFlags = 1 << 12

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
	tagSuspenseList
)

type fiberMode uint8

const (
	modeStrict fiberMode = 1 << 0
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
	fallbackShown bool // An error boundary rendered its fallback in place of its children.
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
	f := newFiber(el.tag, el.props, el.key)
	switch el.tag {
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
	wip.fallbackShown = current.fallbackShown
	wip.Suspended = current.Suspended
	wip.forceFallback = current.forceFallback
	wip.Hidden = current.Hidden
	wip.Mode = current.Mode
	wip.Index = current.Index
	return wip
}

// reconcileChildFibers matches newChildren with the old siblings that start at oldFiber: pairwise
// while the keys agree, then by key, or by position for a child without one. It returns the first
// new child and records the old ones that matched nothing as deletions of returnFiber.
func reconcileChildFibers(returnFiber, oldFiber *fiber, newChildren []Node, lanes laneMask) *fiber {
	if len(newChildren) == 1 {
		// A lone child keeps its state wherever its match stood among the old siblings.
		for oldFiber != nil && oldFiber.Key != newChildren[0].(*Element).key {
			deleteChild(returnFiber, oldFiber)
			oldFiber = oldFiber.Sibling
		}
	}
	var first, last, unmatched *fiber
	var existing map[any]*fiber
	lastPlacedIndex := 0
	for i, node := range newChildren {
		el := node.(*Element)
		if oldFiber != nil && oldFiber.Key != el.key {
			existing = mapRemainingChildren(returnFiber, oldFiber)
			unmatched, oldFiber = oldFiber, nil
		}
		old := oldFiber
		if old != nil {
			oldFiber = old.Sibling
		} else if len(existing) > 0 {
			key := elementMapKey(el, i)
			old = existing[key]
			delete(existing, key)
		}
		nf := updateElement(returnFiber, old, el, lanes)
		if old != nil && nf.Alternate == nil {
			deleteChild(returnFiber, old)
		}
		lastPlacedIndex = placeChild(nf, lastPlacedIndex, i)
		if last == nil {
			first = nf
		} else {
			last.Sibling = nf
		}
		last = nf
	}
	deleteRemainingChildren(returnFiber, oldFiber)
	for ch := unmatched; ch != nil && len(existing) > 0; ch = ch.Sibling {
		if existing[childMapKey(ch)] == ch {
			deleteChild(returnFiber, ch)
		}
	}
	return first
}

func elementMapKey(el *Element, idx int) any {
	if el.key != "" {
		return el.key
	}
	return idx
}

// updateElement gives el a fiber under returnFiber: the work in progress of current when el is of
// its type, or a new one.
func updateElement(returnFiber, current *fiber, el *Element, lanes laneMask) *fiber {
	var f *fiber
	if sameElementType(current, el) {
		f = useFiber(current, el)
	} else {
		f = createFiberFromElement(el, lanes)
	}
	f.Return = returnFiber
	inheritMode(f, returnFiber)
	return f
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
}

func sameElementType(f *fiber, el *Element) bool {
	return f != nil && el != nil && f.TypeID == el.typeID && f.Tag == el.tag
}
