package dispatch

import (
	"cmp"
	"math"
	"slices"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// reach describes a focusable node's eligibility relative to the active focus trap.
type reach uint8

const (
	outOfReach reach = iota // Blocked by a focus trap or not focusable.
	overTrap                // In a layer above the active trap: directly focusable, but excluded from Tab order.
	inScope                 // Inside the active focus scope and reachable by Tab.
)

// focusable records a visible node with Focusable set. Disabled nodes cannot
// receive new focus, but retain focus if already active.
type focusable struct {
	node     *dom.Node
	layer    int // Layer index starting at 0 for the root tree.
	reach    reach
	disabled bool
	met      bool // True once seen visible and enabled, so AutoFocus triggers at most once.
}

// order holds the focusable nodes, Tab stops, and active focus trap for the current tree.
type order struct {
	all   []focusable       // Focusable nodes in tree order (root followed by layers).
	index map[*dom.Node]int // Index of each node in all.
	stops []*dom.Node       // Enabled in-scope nodes in Tab order.
	trap  *dom.Node         // Active focus trap node, or nil.

	spare struct { // Backing storage swapped with all/index on each survey.
		all   []focusable
		index map[*dom.Node]int
	}
}

// canFocus reports whether n is visible, enabled, and focusable, ignoring traps.
func canFocus(n *dom.Node) bool {
	return n.Attrs().Focusable && n.Shown() && !isDisabled(n)
}

// survey rebuilds the focus order and Tab stops from the tree and queues newly visible AutoFocus nodes.
func (d *Dispatcher) survey() {
	o := &d.order
	before, was := o.all, o.index
	o.all, o.spare.all = o.spare.all[:0], o.all
	o.index, o.spare.index = o.spare.index, o.index
	if o.index == nil {
		o.index = make(map[*dom.Node]int)
	}
	clear(o.index)

	trapLayer := 0
	o.trap = nil
	layer := 0
	visit := func(n *dom.Node) bool {
		if !n.Shown() {
			return false
		}
		// A portal node can act as a focus trap even though its container renders elsewhere.
		if up := n.LogicalParent(); up != nil && up != n.Parent() && up.Portal() != nil && up.Attrs().FocusTrap {
			o.trap, trapLayer = up, layer
		}
		if n.Attrs().FocusTrap {
			o.trap, trapLayer = n, layer
		}
		if n.Attrs().Focusable {
			o.index[n] = len(o.all)
			o.all = append(o.all, focusable{node: n, layer: layer, disabled: isDisabled(n)})
		}
		return true
	}
	d.tree.Root().Walk(visit)
	for _, container := range d.tree.Layers() {
		layer++
		container.Walk(visit)
	}

	clear(o.stops)
	o.stops = o.stops[:0]
	for i := range o.all {
		f := &o.all[i]
		switch {
		case o.trap == nil || inTrap(o.trap, f.node):
			f.reach = inScope
			if f.node.Attrs().TabIndex >= 0 && !f.disabled {
				o.stops = append(o.stops, f.node)
			}
		case f.layer > trapLayer:
			f.reach = overTrap
		}
		at, known := was[f.node]
		met := known && before[at].met
		f.met = met || !f.disabled
		if f.met && !met && f.node.Attrs().AutoFocus {
			d.asks = append(d.asks, f.node)
		}
	}
	slices.SortStableFunc(o.stops, func(a, b *dom.Node) int { return cmp.Compare(tabRank(a), tabRank(b)) })

	if i, ok := was[d.active]; ok && d.line == nil && !d.keeps(d.active) {
		for _, f := range before[:i] {
			d.line = append(d.line, f.node)
		}
	}
	clear(before)
	clear(was)
}

// inTrap reports whether n belongs to trap physically or logically
// (for example, a panel opened in a separate layer by a dialog).
func inTrap(trap, n *dom.Node) bool { return trap.Contains(n) || within(trap, n) }

// tabRank returns the sort key for Tab ordering: positive TabIndex values come
// before non-positive ones.
func tabRank(n *dom.Node) int {
	if i := n.Attrs().TabIndex; i > 0 {
		return i
	}
	return math.MaxInt
}

func (o *order) reachOf(n *dom.Node) reach {
	if i, ok := o.index[n]; ok {
		return o.all[i].reach
	}
	return outOfReach
}

// reachable reports whether n (which may be nil) can receive focus.
func (o *order) reachable(n *dom.Node) bool { return o.keeps(n) && !o.all[o.index[n]].disabled }

// keeps reports whether n (which may be nil) may retain focus. Disabled nodes keep
// focus so repeated key presses do not jump to an unintended neighbor.
func (o *order) keeps(n *dom.Node) bool { return o.reachOf(n) != outOfReach }

// first returns the first Tab stop, or the first enabled in-scope focusable node
// (such as a key-handling container) if no Tab stops exist.
func (o *order) first() *dom.Node {
	if len(o.stops) > 0 {
		return o.stops[0]
	}
	for _, f := range o.all {
		if f.reach == inScope && !f.disabled {
			return f.node
		}
	}
	return nil
}

// Cycle moves focus to the next Tab stop (or the previous one when back is true),
// wrapping around at either end. It reports whether a Tab stop exists.
func (d *Dispatcher) Cycle(back bool) bool {
	if !d.look() || len(d.stops) == 0 {
		return false
	}
	stops := d.stops
	if d.reachOf(d.active) == inScope && !slices.Contains(stops, d.active) {
		stops = d.withActive()
	}
	at := slices.Index(stops, d.active)
	switch {
	case at < 0 && back:
		at = len(stops) - 1
	case at < 0:
		at = 0
	case back:
		at = (at + len(stops) - 1) % len(stops)
	default:
		at = (at + 1) % len(stops)
	}
	d.place(stops[at], true, true)
	d.tellFocus()
	return true
}

// withActive returns a copy of d.stops with the non-stop active node inserted
// at its natural Tab position so cycling continues from there.
func (d *Dispatcher) withActive() []*dom.Node {
	at := len(d.stops)
	for i, n := range d.stops {
		if c := cmp.Compare(tabRank(n), tabRank(d.active)); c > 0 || c == 0 && d.index[n] > d.index[d.active] {
			at = i
			break
		}
	}
	return slices.Insert(slices.Clone(d.stops), at, d.active)
}

// MoveFocus moves focus to the nearest visible Tab stop in direction toward and
// reports whether a target was found.
func (d *Dispatcher) MoveFocus(toward style.Side) bool {
	if !d.look() || toward == 0 {
		return false
	}
	var able []*dom.Node
	for _, f := range d.all {
		if f.reach == inScope && !f.disabled && f.node.Attrs().TabIndex >= 0 && !f.node.Visible().Empty() {
			able = append(able, f.node)
		}
	}
	if len(able) == 0 {
		return false
	}
	var best *dom.Node
	if d.active == nil || d.active.Bounds().Empty() {
		best = able[0]
	} else {
		best = nearest(d.active, able, toward)
	}
	if best == nil {
		return false
	}
	d.place(best, true, true)
	d.tellFocus()
	return true
}

// nearest returns the node in able closest to from in direction toward, or nil.
func nearest(from *dom.Node, able []*dom.Node, toward style.Side) (best *dom.Node) {
	least := math.Inf(1)
	for _, n := range able {
		if n == from {
			continue
		}
		if far, ok := distance(from.Bounds(), n.Bounds(), toward); ok && far < least {
			best, least = n, far
		}
	}
	if best == nil && !slices.Contains(able, from) {
		// When starting from a non-stop container, fall back to the first stop inside it.
		for _, n := range able {
			if from.Contains(n) {
				return n
			}
		}
	}
	return best
}

// distance scores the directional distance between from and to in direction toward,
// penalizing lateral offset. It returns ok=false if to does not lie in that direction.
// Compound sides (corners) require progress along both axes.
func distance(from, to style.Rect, toward style.Side) (far float64, ok bool) {
	across := func(r style.Rect) span { return span{r.X, r.Right()} }
	down := func(r style.Rect) span { return span{r.Y, r.Bottom()} }
	for _, way := range [...]struct {
		side        style.Side
		along, over func(style.Rect) span
		back        bool
	}{
		{style.Top, down, across, true},
		{style.Right, across, down, false},
		{style.Bottom, down, across, false},
		{style.Left, across, down, true},
	} {
		if !toward.Has(way.side) {
			continue
		}
		a, b := way.along(from), way.along(to)
		if way.back {
			a, b = a.flip(), b.flip()
		}
		part, there := advance(a, b, way.over(from), way.over(to))
		if !there {
			return 0, false
		}
		far += part
	}
	return far, true
}

// span is an interval [start, end) along one axis.
type span struct{ start, end int }

func (s span) flip() span         { return span{-s.end, -s.start} }
func (s span) middle() float64    { return float64(s.start+s.end) / 2 }
func (s span) overlap(o span) int { return min(s.end, o.end) - max(s.start, o.start) }

// advance computes the weighted directional distance along a single axis from a to b,
// given their perpendicular spans acrossA and acrossB.
func advance(a, b, acrossA, acrossB span) (far float64, ok bool) {
	overlap := acrossA.overlap(acrossB)
	switch {
	case b.start >= a.end:
		far = float64(b.start - a.end)
	case overlap > 0 && b.start > a.start && b.end > a.end:
		far = b.middle() - a.middle()
	default:
		return 0, false
	}
	aside := float64(max(0, -overlap))
	return far + 4*aside + 0.15*math.Abs(acrossB.middle()-acrossA.middle()), true
}
