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
	pointer   bool
	unchecked bool
	// removedIdx is where in order the focused control was when it unregistered, or -1.
	removedIdx int
	onChange   func(prev, next string)
	notified   string
	subs       subList[func()]
	placed     uint64 // How many times something asked to place focus.
	// behind are the controls in inert layers and those a focus trap covers. One that asks for focus gets it only if the
	// render that follows closes the trap, so what it asked waits in wish.
	behind []string
	wish   focusWish

	// Only the commit loop changes the modal return targets and layout anchor.
	traps  []focusReturn
	anchor focusAnchor
	// waiting are the controls that asked for focus as they mounted behind a focus trap, the newest last. One of them takes
	// focus when the trap closes and what opened it is gone.
	waiting []string
}

// waitingKept is how many controls that asked for focus behind a focus trap are remembered.
const waitingKept = 8

type focusWish struct {
	id      string
	pointer bool
}

type focusReturn struct {
	trap   *HostNode // Nil once it closed under a newer one, whose target may be in it.
	target string
}

func newFocusManager(onChange func(prev, next string)) *focusManager {
	return &focusManager{onChange: onChange, removedIdx: -1}
}

func (fm *focusManager) notify() {
	fm.mu.Lock()
	active := fm.activeID
	prev := fm.notified
	fm.notified = active
	fm.reveal = !fm.pointer
	subs := fm.subs.snapshot(nil)
	cb := fm.onChange
	fm.mu.Unlock()
	for _, fn := range subs {
		fn()
	}
	if cb != nil {
		cb(prev, active)
	}
}

// settleLocked records that focus is on a control that can hold it.
func (fm *focusManager) settleLocked() {
	fm.unchecked = false
	fm.removedIdx = -1
}

func (fm *focusManager) Register(id string, autoFocus bool) {
	fm.mu.Lock()
	if !slices.Contains(fm.order, id) {
		fm.order = append(fm.order, id)
	}
	if fm.activeID == id {
		fm.settleLocked()
	}
	// With nothing focused, the first control to register takes focus so keys have
	// somewhere to go. It is indicated like any other, unless a pointer press was the
	// last thing the user did.
	first := fm.activeID == "" && !slices.Contains(fm.behind, id)
	fm.mu.Unlock()
	if autoFocus || first {
		fm.setFocus(id, autoFocus, false)
	}
}

func (fm *focusManager) Unregister(id string) {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	idx := slices.Index(fm.order, id)
	if idx >= 0 {
		fm.order = slices.Delete(fm.order, idx, idx+1)
		if idx < fm.removedIdx {
			fm.removedIdx--
		}
	}
	if fm.activeID == id {
		fm.unchecked = true
		if idx >= 0 {
			fm.removedIdx = idx
		}
	}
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
	fm.placed++
	if slices.Contains(fm.behind, id) {
		fm.wish = focusWish{id, pointer}
		fm.mu.Unlock()
		return
	}
	changed := fm.activeID != id || (updatePointer && fm.pointer != pointer)
	fm.activeID = id
	if updatePointer {
		fm.pointer = pointer
	}
	fm.settleLocked()
	fm.unchecked = id != "" && !slices.Contains(fm.order, id)
	fm.mu.Unlock()
	if changed {
		fm.notify()
	}
}

// placements counts the requests to place focus so far.
func (fm *focusManager) placements() uint64 {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	return fm.placed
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

// needsRepair reports whether focus has to be checked against the tree: once the tree changed, or,
// for a control behind a trap that asked for focus, once nothing is left to render that could.
func (fm *focusManager) needsRepair(committed, idle bool) bool {
	fm.mu.Lock()
	defer fm.mu.Unlock()
	if fm.wish.id != "" {
		return committed || idle
	}
	return committed && fm.unchecked
}

// Capture the opener before layout effects register the new controls. A
// palette can hand off directly to a dialog, so keep its original opener
// until focus returns to a scope where that control is still available.
func (fm *focusManager) returnTarget(root *HostNode, portals, scope []*HostNode, trapped bool, before string) string {
	if !trapped {
		if len(fm.traps) == 0 {
			return ""
		}
		target := fm.traps[0].target
		fm.traps = nil
		return target
	}
	for i := len(fm.traps) - 1; i >= 0; i-- {
		if trap := fm.traps[i].trap; trap != nil && (!trap.props.FocusTrap || !isNodeMounted(root, portals, trap)) {
			fm.traps[i].trap = nil
		}
	}
	for i := len(fm.traps) - 1; i >= 0; i-- {
		if fm.traps[i].trap == scope[0] {
			if i+1 == len(fm.traps) {
				return ""
			}
			target := fm.traps[i+1].target
			fm.traps = fm.traps[:i+1]
			return target
		}
	}
	fm.traps = append(fm.traps, focusReturn{trap: scope[0], target: before})
	return ""
}

func (fm *focusManager) repair(root *HostNode, portals []*HostNode, autoFocusIDs []string, before string) {
	scope, over, trapped := focusScope(root, portals)
	stops := tabStops(scope)
	inScope := focusIDs(scope)
	reach := append(focusIDs(over), inScope...)
	var behind []string
	if trapped || slices.ContainsFunc(portals, func(n *HostNode) bool { return n.inert }) {
		behind = slices.DeleteFunc(focusIDs(append([]*HostNode{root}, portals...)), func(id string) bool { return slices.Contains(reach, id) })
	}
	restore := fm.returnTarget(root, portals, scope, trapped, before)

	fm.mu.Lock()
	fm.behind = behind
	wish := fm.wish
	fm.wish = focusWish{}
	held := fm.activeID
	fm.mu.Unlock()
	if wish.id != "" {
		autoFocusIDs = append(autoFocusIDs, wish.id)
	}
	for _, id := range slices.Backward(autoFocusIDs) {
		if slices.Contains(reach, id) {
			fm.waiting = nil
			fm.setFocus(id, true, wish == focusWish{id, true})
			return
		}
	}
	if trapped {
		// A control that mounts under a dialog cannot take focus from it. Its wish is kept for when the dialog closes.
		for _, id := range autoFocusIDs {
			fm.waiting = append(slices.DeleteFunc(fm.waiting, func(w string) bool { return w == id }), id)
		}
		fm.waiting = fm.waiting[max(0, len(fm.waiting)-waitingKept):]
	}

	if restore != "" && slices.Contains(reach, restore) {
		fm.waiting = nil
		fm.moveFocus(restore)
		return
	}
	if !trapped {
		// The dialog closed and what opened it is gone, so the newest control that asked for focus under it takes it.
		waiting := fm.waiting
		fm.waiting = nil
		if held == "" || !slices.Contains(reach, held) {
			for _, id := range slices.Backward(waiting) {
				if slices.Contains(reach, id) {
					fm.SetFocus(id)
					return
				}
			}
		}
	}

	fm.mu.Lock()
	id, removedIdx := fm.activeID, fm.removedIdx
	fm.settleLocked()
	if slices.Contains(reach, id) || (!trapped && !slices.Contains(behind, id) && (id == "" || slices.Contains(fm.order, id))) {
		fm.mu.Unlock()
		return
	}

	// With no Tab stop left on screen, focus goes to an element that takes focus only when given it, such as a container that
	// handles the keys of everything inside it, so the keys still have somewhere to go.
	next := ""
	if len(stops) > 0 {
		next = stops[0]
	} else if len(inScope) > 0 {
		next = inScope[0]
	}
	switch {
	case trapped:
		if slices.Contains(inScope, before) {
			next = before
		}
	case len(fm.order) > 0 && (removedIdx >= 0 || next == ""):
		// The next control in line takes focus when it is on screen. One that is hidden or parked cannot show where the keys
		// go, so a control on screen is taken in its place when there is one.
		inLine := fm.order[0]
		if removedIdx > 0 && removedIdx < len(fm.order) {
			inLine = fm.order[removedIdx]
		}
		if next == "" || slices.Contains(stops, inLine) {
			next = inLine
		}
	}
	fm.activeID = next
	fm.mu.Unlock()
	if next != id {
		fm.notify()
	}
}

func (fm *focusManager) Cycle(root *HostNode, portals []*HostNode, delta int) {
	scope, _, trapped := focusScope(root, portals)
	candidates := tabStops(scope)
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
	fm.activeID = candidates[nextIdx]
	fm.pointer = false
	fm.settleLocked()
	fm.mu.Unlock()
	// Also where the focus comes back to the only stop, which may have been scrolled out of view.
	fm.notify()
}

func (fm *focusManager) MoveSpatial(root *HostNode, portals []*HostNode, dir FocusDirection) bool {
	scope, _, _ := focusScope(root, portals)
	var nodes []*HostNode
	walk(scope, func(n *HostNode) bool {
		if n.takesFocus() && n.props.TabIndex >= 0 && !n.rect.Empty() && !n.clipRect.Empty() {
			nodes = append(nodes, n)
		}
		return false
	})
	if len(nodes) == 0 {
		return false
	}

	activeID := fm.Active()
	current := findFocusedNode(root, portals, activeID)
	if current == nil || current.rect.Empty() {
		fm.SetFocus(nodes[0].props.ID)
		return nodes[0].props.ID != activeID
	}

	cur := current.rect
	curCX := float64(cur.X) + float64(cur.W)/2.0
	curCY := float64(cur.Y) + float64(cur.H)/2.0

	var best *HostNode
	bestScore := math.Inf(1)

	for _, cand := range nodes {
		if cand.props.ID == activeID {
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
	if best == nil && !slices.Contains(nodes, current) {
		// From a container that is no Tab stop, focus moves on to the first control inside it.
		if i := slices.IndexFunc(nodes, func(n *HostNode) bool { return isNodeMounted(current, nil, n) }); i >= 0 {
			best = nodes[i]
		}
	}
	if best == nil {
		return false
	}
	fm.SetFocus(best.props.ID)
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

// walk visits nodes and everything below them in tree order until visit returns true, and reports
// whether it did.
func walk(nodes []*HostNode, visit func(*HostNode) bool) bool {
	for _, n := range nodes {
		if visit(n) || walk(n.children, visit) {
			return true
		}
	}
	return false
}

// focusScope returns the trees keyboard navigation moves through: the newest focus trap of the
// topmost layer that has one, or else every layer. over are the layers stacked above the trap, which
// it does not cover, so they can hold focus although Tab does not lead there. Inert layers are in none.
func focusScope(root *HostNode, portals []*HostNode) (scope, over []*HostNode, trapped bool) {
	layers := slices.DeleteFunc(append([]*HostNode{root}, portals...), func(n *HostNode) bool { return n.inert })
	for i := len(layers) - 1; i >= 0; i-- {
		var trap *HostNode
		walk(layers[i:i+1], func(n *HostNode) bool {
			if n.props.FocusTrap {
				trap = n
			}
			return false
		})
		if trap != nil {
			return []*HostNode{trap}, layers[i+1:], true
		}
	}
	return layers, nil, false
}

func unfocusedPasteTarget(root *HostNode, portals []*HostNode) *HostNode {
	scope, _, _ := focusScope(root, portals)
	var match *HostNode
	if walk(scope[:1], func(n *HostNode) bool {
		if (n.props.OnPaste == nil && n.props.OnPasteCapture == nil) || n.rect.Empty() || n.clipRect.Empty() {
			return false
		}
		ambiguous := match != nil
		match = n
		return ambiguous
	}) {
		return nil
	}
	return match
}

// takesFocus reports whether n can hold the focus, Tab stop or not.
func (n *HostNode) takesFocus() bool { return n.props.Focusable && n.props.ID != "" }

// focusIDs returns the focus IDs of the elements within scope that can take focus, Tab stops or not. Like the Tab stops, they are
// read before layout, so an element that mounted in this commit counts although it has no place on screen yet.
func focusIDs(scope []*HostNode) []string {
	var ids []string
	walk(scope, func(n *HostNode) bool {
		if n.takesFocus() {
			ids = append(ids, n.props.ID)
		}
		return false
	})
	return ids
}

// tabStops returns the focus IDs Tab leads through within scope: positive tab indexes in ascending order, then the rest in
// tree order.
func tabStops(scope []*HostNode) []string {
	var stops []*HostNode
	walk(scope, func(n *HostNode) bool {
		if n.takesFocus() && n.props.TabIndex >= 0 {
			stops = append(stops, n)
		}
		return false
	})
	slices.SortStableFunc(stops, func(a, b *HostNode) int {
		// Index 0 wraps around to the largest value, past every positive one.
		return cmp.Compare(uint(a.props.TabIndex)-1, uint(b.props.TabIndex)-1)
	})
	ids := make([]string, len(stops))
	for i, n := range stops {
		ids[i] = n.props.ID
	}
	return ids
}

// findFocusedNode returns the element the focus ID activeID means, looking in the topmost layer first.
func findFocusedNode(root *HostNode, portals []*HostNode, activeID string) (found *HostNode) {
	if activeID == "" {
		return nil
	}
	// An element that can take focus is the one the ID means. Another element that only happens to have the same ID, such as a
	// notification keyed like a list, stands in for it only when there is none.
	visit := func(n *HostNode) bool {
		if n.props.ID == activeID && (n.props.Focusable || found == nil) {
			found = n
			return n.props.Focusable
		}
		return false
	}
	for i := len(portals) - 1; i >= 0; i-- {
		if walk(portals[i:i+1], visit) {
			return found
		}
	}
	walk([]*HostNode{root}, visit)
	return found
}
