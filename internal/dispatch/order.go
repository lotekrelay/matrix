package dispatch

import (
	"cmp"
	"math"
	"slices"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/style"
)

// reach is whether a node can get the focus, as far as focus traps are concerned.
type reach uint8

const (
	outOfReach reach = iota // It cannot have the focus at all, or a trap keeps it away.
	overTrap                // It is in a layer above the trap, so it can have the focus, but Tab does not lead there.
	inScope                 // It is where Tab leads.
)

// focusable is a node that can have the focus, but for traps. While it is disabled it cannot get it, but keeps it if it
// has it already.
type focusable struct {
	node     *dom.Node
	layer    int // The layer that it is in, counted from the root up.
	reach    reach
	disabled bool
	met      bool // It has been in sight without being disabled, so that its AutoFocus has had its turn.
}

// order is what can have the focus.
type order struct {
	all   []focusable       // In the order of the tree, the root first and then the layers.
	index map[*dom.Node]int // The places of the nodes in all.
	stops []*dom.Node       // Where Tab leads, in that order.
	trap  *dom.Node         // What keeps the focus inside, or nil.

	spare struct { // Memory of the order before.
		all   []focusable
		index map[*dom.Node]int
	}
}

// canFocus reports whether n can get the focus, if no trap keeps it elsewhere.
func canFocus(n *dom.Node) bool {
	return n.Attrs().Focusable && n.Shown() && !isDisabled(n)
}

// survey finds out anew what can have the focus. What comes into sight with an AutoFocus asks for it.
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
		// The portal of a child that belongs somewhere else can be a trap without being on the screen itself.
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

// inTrap reports whether n is in trap, on the screen or in the tree of elements. A panel that something in a dialog
// opens in a layer of its own is part of the dialog.
func inTrap(trap, n *dom.Node) bool { return trap.Contains(n) || within(trap, n) }

// tabRank returns what the stops are sorted by, which puts those with an index ahead of those without one. What is no
// stop has the rank of those without.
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

// reachable reports whether n, which may be nil, can get the focus.
func (o *order) reachable(n *dom.Node) bool { return o.keeps(n) && !o.all[o.index[n]].disabled }

// keeps reports whether n, which may be nil, can stay the active node. Being disabled does not take the focus away: a
// key that the user presses again would go to a neighbor that it was never meant for.
func (o *order) keeps(n *dom.Node) bool { return o.reachOf(n) != outOfReach }

// first returns the first stop, or if there is none, something else that can have the focus, such as a container that
// handles the keys for all that is in it. Keys should have somewhere to go.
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

// Cycle moves the focus to the next stop of the Tab key, or to the previous one if back is true. From the last one it
// goes on to the first. It reports whether there is any.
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

// withActive returns the stops together with the active node, which is none, at the place that it would have among
// them, for Tab to go on from there.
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

// MoveFocus moves the focus to the nearest stop toward a side, and reports whether there is one.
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

// nearest returns the one of able that is closest to from in the given direction, or nil.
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
		// From a container that is no stop itself, the focus goes to the first thing inside.
		for _, n := range able {
			if from.Contains(n) {
				return n
			}
		}
	}
	return best
}

// distance returns how far it is from one box to another in the given direction, with what is off to the side counting
// for more. It reports whether to lies there at all. A corner is the direction of both of its sides.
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

// span is the extent of a box along one axis.
type span struct{ start, end int }

func (s span) flip() span         { return span{-s.end, -s.start} }
func (s span) middle() float64    { return float64(s.start+s.end) / 2 }
func (s span) overlap(o span) int { return min(s.end, o.end) - max(s.start, o.start) }

// advance is [distance] for one direction, in which a and b lie one after the other, and acrossA and acrossB beside
// each other.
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
