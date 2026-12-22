package matrix

import (
	"cmp"
	"math"
	"slices"
	"sync"
)

// FocusDirection specifies a geometric direction for spatial keyboard focus navigation.
type FocusDirection uint8

// FocusDirection constants specify geometric directions for [Root.MoveFocus] and [FocusHandle.Move].
const (
	FocusUp FocusDirection = iota
	FocusDown
	FocusLeft
	FocusRight
)

// focusManager tracks active keyboard focus, Tab/Shift+Tab ordering, and modal focus traps.
//
// Focus is indicated unless a pointer press put it where it is. The indicator comes back as
// soon as the keyboard is used: Tab or spatial navigation, a key the focused control acts on,
// or a focus request from the application. Focus the runtime moves on its own, when the
// focused control unmounts or a dialog closes, keeps whichever state was current.
type focusManager struct {
	mu       sync.Mutex
	order    []string
	activeID string
	reveal   bool
	// pointer records that a pointer press was the last thing to place focus.
	pointer    bool
	unchecked  bool
	hasRemoved bool
	removedIdx int
	onChange   func(prev, next string)
	notified   string
	subs       subList[func(activeID string)]

	// Only the commit loop changes the modal return targets and layout anchor.
	traps  []focusReturn
	anchor focusAnchor
}

type focusReturn struct {
	trap   uint64
	target string
}

func newFocusManager(onChange func(prev, next string)) *focusManager {
	return &focusManager{onChange: onChange, removedIdx: -1}
}

func (fm *focusManager) Subscribe(fn func(activeID string)) func() {
	if fn == nil {
		return func() {}
	}
	return subscribeLocked(&fm.mu, &fm.subs, fn)
}

func (fm *focusManager) notify() {
	fm.mu.Lock()
	active := fm.activeID
	prev := fm.notified
	fm.notified = active
	fm.reveal = !fm.pointer
	subs := fm.subs.clone()
	cb := fm.onChange
	fm.mu.Unlock()
	for _, fn := range subs {
		fn(active)
	}
	if cb != nil {
		cb(prev, active)
	}
}

func (fm *focusManager) Register(id string, autoFocus bool) bool {
	fm.mu.Lock()
	changed := false
	if !slices.Contains(fm.order, id) {
		fm.order = append(fm.order, id)
	}
	if autoFocus {
		if fm.activeID != id || fm.pointer {
			fm.activeID = id
			fm.pointer = false
			changed = true
		}
	} else if fm.activeID == "" {
		// With nothing focused, the first control to register takes focus so keys have
		// somewhere to go. It is indicated like any other, unless a pointer press was the
		// last thing the user did.
		fm.activeID = id
		changed = true
	}
	if changed || fm.activeID == id {
		fm.hasRemoved = false
		fm.removedIdx = -1
	}
	focused := fm.activeID == id
	fm.mu.Unlock()
	if changed {
		fm.notify()
	}
	return focused
}

func (fm *focusManager) Unregister(id string) {
	fm.mu.Lock()
	idx := slices.Index(fm.order, id)
	if idx >= 0 {
		fm.order = append(fm.order[:idx], fm.order[idx+1:]...)
		if fm.hasRemoved && idx < fm.removedIdx {
			fm.removedIdx--
		}
	}
	if fm.activeID == id {
		fm.unchecked = true
		if idx >= 0 {
			fm.hasRemoved = true
			fm.removedIdx = idx
		}
	}
	fm.mu.Unlock()
}

func (fm *focusManager) Active() string {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.activeID
}

func (fm *focusManager) FocusVisible() bool {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.activeID != "" && !fm.pointer
}

func (fm *focusManager) setFocus(id string, updatePointer, pointer bool) {
	fm.mu.Lock()
	if fm.activeID == id && (!updatePointer || fm.pointer == pointer) {
		fm.hasRemoved = false
		fm.removedIdx = -1
		fm.mu.Unlock()
		return
	}
	fm.activeID = id
	if updatePointer {
		fm.pointer = pointer
	}
	fm.hasRemoved = false
	fm.removedIdx = -1
	fm.unchecked = id != "" && !slices.Contains(fm.order, id)
	fm.mu.Unlock()
	fm.notify()
}

func (fm *focusManager) SetFocus(id string)        { fm.setFocus(id, true, false) }
func (fm *focusManager) SetPointerFocus(id string) { fm.setFocus(id, true, true) }
func (fm *focusManager) Blur()                     { fm.setFocus("", true, false) }

// Reveal shows the focus indicator again after a pointer press hid it.
func (fm *focusManager) Reveal() {
	fm.mu.Lock()
	fm.reveal = true
	if fm.activeID == "" || !fm.pointer {
		fm.mu.Unlock()
		return
	}
	fm.pointer = false
	fm.mu.Unlock()
	fm.notify()
}

// moveFocus hands focus to id without changing whether it is indicated.
func (fm *focusManager) moveFocus(id string) { fm.setFocus(id, false, false) }

func (fm *focusManager) needsRepair() bool {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.unchecked
}

// Capture the opener before layout effects register the new controls. A
// palette can hand off directly to a dialog, so keep its original opener
// until focus returns to a scope where that control is still available.
func (fm *focusManager) returnTarget(scope []*HostNode, trapped bool, before string) string {
	if !trapped {
		if len(fm.traps) == 0 {
			return ""
		}
		target := fm.traps[0].target
		fm.traps = nil
		return target
	}
	id := scope[0].id
	for i := len(fm.traps) - 1; i >= 0; i-- {
		if fm.traps[i].trap == id {
			if i+1 == len(fm.traps) {
				return ""
			}
			target := fm.traps[i+1].target
			fm.traps = fm.traps[:i+1]
			return target
		}
	}
	fm.traps = append(fm.traps, focusReturn{trap: id, target: before})
	return ""
}

func (fm *focusManager) repair(root *HostNode, portals []*HostNode, autoFocusIDs []string, before string) {
	scope, trapped := focusScope(root, portals)
	candidates := focusableIDs(scope)
	restore := fm.returnTarget(scope, trapped, before)
	for i := len(autoFocusIDs) - 1; i >= 0; i-- {
		cand := autoFocusIDs[i]
		if slices.Contains(candidates, cand) {
			fm.mu.Lock()
			fm.unchecked = false
			fm.hasRemoved = false
			fm.removedIdx = -1
			fm.mu.Unlock()
			fm.SetFocus(cand)
			return
		}
	}

	if restore != "" && slices.Contains(candidates, restore) {
		fm.mu.Lock()
		fm.unchecked = false
		fm.hasRemoved = false
		fm.removedIdx = -1
		fm.mu.Unlock()
		fm.moveFocus(restore)
		return
	}

	fm.mu.Lock()
	id := fm.activeID
	hasRemoved, removedIdx := fm.hasRemoved, fm.removedIdx
	fm.unchecked = false
	fm.hasRemoved = false
	fm.removedIdx = -1
	exists := id == "" && !trapped
	if id != "" {
		if trapped {
			exists = slices.Contains(candidates, id)
		} else if slices.Contains(fm.order, id) || slices.Contains(candidates, id) {
			exists = true
		} else if n := findFocusedNode(root, portals, id); n != nil && n.focusable {
			exists = true
		}
	}
	if exists {
		fm.mu.Unlock()
		return
	}

	switch {
	case trapped:
		if len(candidates) > 0 {
			fm.activeID = candidates[0]
		} else {
			fm.activeID = ""
		}
	case hasRemoved && len(fm.order) > 0:
		nextIdx := removedIdx
		if nextIdx < 0 || nextIdx >= len(fm.order) {
			nextIdx = 0
		}
		fm.activeID = fm.order[nextIdx]
	case len(candidates) > 0:
		fm.activeID = candidates[0]
	case len(fm.order) > 0:
		fm.activeID = fm.order[0]
	default:
		fm.activeID = ""
	}
	changed := fm.activeID != id
	fm.mu.Unlock()
	if changed {
		fm.notify()
	}
}

func (fm *focusManager) Cycle(root *HostNode, portals []*HostNode, delta int) {
	scope, trapped := focusScope(root, portals)
	candidates := focusableIDs(scope)
	fm.mu.Lock()
	if len(candidates) == 0 && !trapped {
		candidates = fm.order
	}
	if len(candidates) == 0 {
		fm.mu.Unlock()
		return
	}
	curIdx := slices.Index(candidates, fm.activeID)
	nextIdx := 0
	if curIdx >= 0 {
		nextIdx = (curIdx + delta) % len(candidates)
		if nextIdx < 0 {
			nextIdx += len(candidates)
		}
	} else if delta < 0 {
		nextIdx = len(candidates) - 1
	}
	changed := fm.activeID != candidates[nextIdx] || fm.pointer
	fm.activeID = candidates[nextIdx]
	fm.pointer = false
	fm.hasRemoved = false
	fm.removedIdx = -1
	fm.mu.Unlock()
	if changed {
		fm.notify()
	}
}

func (fm *focusManager) MoveSpatial(root *HostNode, portals []*HostNode, dir FocusDirection) bool {
	nodes := collectFocusableNodes(root, portals)
	if len(nodes) == 0 {
		return false
	}

	activeID := fm.Active()
	var current *HostNode
	for _, n := range nodes {
		if n.focusID == activeID {
			current = n
			break
		}
	}
	if current == nil {
		fm.SetFocus(nodes[0].focusID)
		return nodes[0].focusID != activeID
	}

	cur := current.rect
	curCX := float64(cur.X) + float64(cur.W)/2.0
	curCY := float64(cur.Y) + float64(cur.H)/2.0

	var best *HostNode
	bestScore := math.Inf(1)

	for _, cand := range nodes {
		if cand == current || cand.focusID == current.focusID {
			continue
		}
		score, ok := spatialScore(cur, curCX, curCY, cand.rect, dir)
		if !ok {
			continue
		}
		if score < bestScore {
			bestScore = score
			best = cand
		}
	}
	if best == nil {
		return false
	}
	fm.SetFocus(best.focusID)
	return true
}

func spatialScore(cur Rect, curCX, curCY float64, cand Rect, dir FocusDirection) (float64, bool) {
	candCX := float64(cand.X) + float64(cand.W)/2.0
	candCY := float64(cand.Y) + float64(cand.H)/2.0

	var curStart, curEnd, candStart, candEnd, orthoOverlap int
	var curC, candC, centerOrtho float64
	var forward bool

	switch dir {
	case FocusRight, FocusLeft:
		curStart, curEnd = cur.X, cur.X+cur.W
		candStart, candEnd = cand.X, cand.X+cand.W
		curC, candC = curCX, candCX
		orthoOverlap = min(cur.Y+cur.H, cand.Y+cand.H) - max(cur.Y, cand.Y)
		centerOrtho = math.Abs(candCY - curCY)
		forward = dir == FocusRight
	case FocusDown, FocusUp:
		curStart, curEnd = cur.Y, cur.Y+cur.H
		candStart, candEnd = cand.Y, cand.Y+cand.H
		curC, candC = curCY, candCY
		orthoOverlap = min(cur.X+cur.W, cand.X+cand.W) - max(cur.X, cand.X)
		centerOrtho = math.Abs(candCX - curCX)
		forward = dir == FocusDown
	default:
		return 0, false
	}

	var primaryDist float64
	if forward {
		switch {
		case candStart >= curEnd:
			primaryDist = float64(candStart - curEnd)
		case orthoOverlap > 0 && candStart > curStart && candEnd > curEnd:
			primaryDist = candC - curC
		default:
			return 0, false
		}
	} else {
		switch {
		case candEnd <= curStart:
			primaryDist = float64(curStart - candEnd)
		case orthoOverlap > 0 && candStart < curStart && candEnd < curEnd:
			primaryDist = curC - candC
		default:
			return 0, false
		}
	}

	var edgeOrthoDist float64
	if orthoOverlap <= 0 {
		edgeOrthoDist = float64(-orthoOverlap)
	}
	if primaryDist < 0 {
		primaryDist = 0
	}
	return primaryDist + 4.0*edgeOrthoDist + 0.15*centerOrtho, true
}

func focusScope(root *HostNode, portals []*HostNode) (scope []*HostNode, trapped bool) {
	for i := len(portals) - 1; i >= 0; i-- {
		if trap := lastFocusTrap(portals[i]); trap != nil {
			return []*HostNode{trap}, true
		}
	}
	if trap := lastFocusTrap(root); trap != nil {
		return []*HostNode{trap}, true
	}
	scope = make([]*HostNode, 0, len(portals)+1)
	scope = append(scope, root)
	scope = append(scope, portals...)
	return scope, false
}

func unfocusedPasteTarget(root *HostNode, portals []*HostNode) *HostNode {
	scope, trapped := focusScope(root, portals)
	if !trapped {
		scope = scope[:1]
	}
	queue := make([]*HostNode, 0, len(scope))
	for _, n := range scope {
		if n != nil {
			queue = append(queue, n)
		}
	}
	var match *HostNode
	for head := 0; head < len(queue); head++ {
		cur := queue[head]
		if (cur.handlers.OnPaste != nil || cur.handlers.OnPasteCapture != nil) &&
			!cur.rect.Empty() && !cur.clipRect.Empty() {
			if match != nil {
				return nil
			}
			match = cur
		}
		for _, ch := range cur.children {
			if ch != nil {
				queue = append(queue, ch)
			}
		}
	}
	return match
}

func lastFocusTrap(n *HostNode) *HostNode {
	if n == nil {
		return nil
	}
	for i := len(n.children) - 1; i >= 0; i-- {
		if trap := lastFocusTrap(n.children[i]); trap != nil {
			return trap
		}
	}
	if n.focusTrap {
		return n
	}
	return nil
}

func collectFocusableNodes(root *HostNode, portals []*HostNode) []*HostNode {
	scope, _ := focusScope(root, portals)
	var out []*HostNode
	for _, n := range scope {
		walkFocusableNodes(n, &out)
	}
	return out
}

func walkFocusableNodes(n *HostNode, out *[]*HostNode) {
	if n == nil {
		return
	}
	if n.focusable && n.focusID != "" && n.focusTabIndex >= 0 && !n.rect.Empty() && !n.clipRect.Empty() {
		*out = append(*out, n)
	}
	for _, ch := range n.children {
		walkFocusableNodes(ch, out)
	}
}

func focusableIDs(scope []*HostNode) []string {
	var stops []tabStop
	for _, n := range scope {
		walkTabStops(n, &stops)
	}
	if len(stops) == 0 {
		return nil
	}
	slices.SortStableFunc(stops, func(a, b tabStop) int {
		switch {
		case a.index > 0 && b.index > 0:
			return cmp.Compare(a.index, b.index)
		case a.index > 0:
			return -1
		case b.index > 0:
			return 1
		}
		return 0
	})
	ids := make([]string, len(stops))
	for i, st := range stops {
		ids[i] = st.id
	}
	return ids
}

type tabStop struct {
	id    string
	index int
}

func walkTabStops(n *HostNode, out *[]tabStop) {
	if n == nil {
		return
	}
	if n.focusable && n.focusID != "" && n.focusTabIndex >= 0 {
		*out = append(*out, tabStop{id: n.focusID, index: n.focusTabIndex})
	}
	for _, ch := range n.children {
		walkTabStops(ch, out)
	}
}

func findFocusedNode(root *HostNode, portals []*HostNode, activeID string) *HostNode {
	if activeID == "" {
		return nil
	}
	for i := len(portals) - 1; i >= 0; i-- {
		if found := findNodeByFocusID(portals[i], activeID); found != nil {
			return found
		}
	}
	return findNodeByFocusID(root, activeID)
}

func findNodeByFocusID(n *HostNode, id string) *HostNode {
	if n == nil {
		return nil
	}
	if n.focusID == id {
		return n
	}
	for _, ch := range n.children {
		if found := findNodeByFocusID(ch, id); found != nil {
			return found
		}
	}
	return nil
}
