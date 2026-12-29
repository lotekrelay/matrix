package dom

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"math"
	"math/bits"
	"slices"

	"github.com/lotekrelay/matrix/internal/cond"
	"github.com/lotekrelay/matrix/style"
)

// rule pairs a conditional style override with the conjunction of conditions that activate it.
type rule struct {
	conditions []any
	over       style.Style // Style override with nested When rules flattened out.
	rank       rank
}

// rank orders matching rules in cascade precedence (higher rank wins).
// Fields are compared in declaration order.
type rank struct {
	states     int         // Number of style states matched.
	mask       style.State // Bitmask of states; higher-bit states break ties.
	height     bool        // Depends on parent height.
	heightRare int         // Negated width of the matched height range (narrower ranges rank higher).
	width      bool        // Depends on parent width.
	widthRare  int         // Negated width of the matched width range (narrower ranges rank higher).
	theme      int         // Number of theme conditions.
	strict     bool        // True when all conditions are conjunctive (no AnyOf or NotOf).
}

func (r *rank) compare(o *rank) int {
	return cmp.Or(
		cmp.Compare(r.states, o.states),
		cmp.Compare(r.mask, o.mask),
		compareBool(r.height, o.height),
		cmp.Compare(r.heightRare, o.heightRare),
		compareBool(r.width, o.width),
		cmp.Compare(r.widthRare, o.widthRare),
		cmp.Compare(r.theme, o.theme),
		compareBool(r.strict, o.strict),
	)
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}

// lengths is an inclusive range of cell lengths [lo, hi].
type lengths struct{ lo, hi int }

var anyLength = lengths{0, math.MaxInt}

// rarity returns a higher score for narrower ranges.
func (l lengths) rarity() int { return -max(l.hi-l.lo, 0) }

func (l lengths) and(o lengths) lengths { return lengths{max(l.lo, o.lo), min(l.hi, o.hi)} }
func (l lengths) or(o lengths) lengths  { return lengths{min(l.lo, o.lo), max(l.hi, o.hi)} }

// not returns the complement of l, or anyLength when the complement is disjoint.
func (l lengths) not() lengths {
	switch {
	case l == anyLength:
		return l
	case l.lo <= 0:
		return lengths{l.hi + 1, math.MaxInt}
	case l.hi == math.MaxInt:
		return lengths{0, l.lo - 1}
	}
	return anyLength
}

// subject summarizes the dimensions and states constrained by a rule's conditions.
type subject struct {
	states        style.State
	width, height bool
	columns, rows lengths
	theme         int
	loose         bool
}

func (s *subject) add(o subject, join func(a, b lengths) lengths) {
	s.states |= o.states
	s.width, s.height = s.width || o.width, s.height || o.height
	s.columns, s.rows = join(s.columns, o.columns), join(s.rows, o.rows)
	s.theme += o.theme
	s.loose = s.loose || o.loose
}

func subjectOf(condition any) subject {
	s := subject{columns: anyLength, rows: anyLength}
	switch c := condition.(type) {
	case style.State:
		s.states = c
	case cond.Ruled:
		r := c.Ruling()
		switch r.Kind {
		case cond.MinWidth:
			s.width, s.columns = true, lengths{r.Cells, math.MaxInt}
		case cond.MaxWidth:
			s.width, s.columns = true, lengths{0, r.Cells}
		case cond.MinHeight:
			s.height, s.rows = true, lengths{r.Cells, math.MaxInt}
		case cond.MaxHeight:
			s.height, s.rows = true, lengths{0, r.Cells}
		case cond.NotOf:
			s = subjectOf(r.Parts()[0])
			s.columns, s.rows, s.loose = s.columns.not(), s.rows.not(), true
		case cond.AnyOf:
			for i, part := range r.Parts() {
				if i == 0 {
					s = subjectOf(part)
				} else {
					s.add(subjectOf(part), lengths.or)
				}
			}
			s.loose = true
		}
	default:
		s.theme = 1
	}
	return s
}

func rankOf(conditions []any) rank {
	all := subject{columns: anyLength, rows: anyLength}
	for _, c := range conditions {
		all.add(subjectOf(c), lengths.and)
	}
	return rank{
		states: bits.OnesCount16(uint16(all.states)), mask: all.states,
		height: all.height, heightRare: all.rows.rarity(),
		width: all.width, widthRare: all.columns.rarity(),
		theme: all.theme, strict: !all.loose,
	}
}

// spell appends a canonical binary encoding of condition to dst for deterministic tie-breaking.
func spell(dst []byte, condition any) []byte {
	word := func(kind byte, value int) {
		dst = binary.BigEndian.AppendUint64(append(dst, kind), uint64(value))
	}
	switch c := condition.(type) {
	case style.State:
		word('s', int(c))
	case style.Scheme:
		word('c', int(c))
	case style.Density:
		word('d', int(c))
	case style.RenderMode:
		word('r', int(c))
	case style.MotionLevel:
		word('m', int(c))
	case cond.Ruled:
		r := c.Ruling()
		word('0'+byte(r.Kind), r.Cells)
		for _, part := range r.Parts() {
			dst = spell(dst, part)
		}
		dst = append(dst, ';')
	}
	return dst
}

func spellAll(conditions []any) (dst []byte) {
	for _, c := range conditions {
		dst = spell(dst, c)
	}
	return dst
}

// rulesOf flattens when into rules sorted in ascending cascade order.
func rulesOf(when style.When) []rule {
	rules := appendRules(nil, when, nil)
	slices.SortFunc(rules, func(a, b rule) int {
		if c := a.rank.compare(&b.rank); c != 0 {
			return c
		}
		return bytes.Compare(spellAll(a.conditions), spellAll(b.conditions))
	})
	return rules
}

func appendRules(rules []rule, when style.When, around []any) []rule {
	for condition, over := range when {
		if condition == nil {
			continue
		}
		conditions := append(slices.Clip(around), condition)
		inner := over.When
		over.When = nil
		rules = append(rules, rule{conditions: conditions, over: over, rank: rankOf(conditions)})
		rules = appendRules(rules, inner, conditions)
	}
	return rules
}

// dependsOnRoom reports whether r matches against the parent's offered size.
func (r *rule) dependsOnRoom() bool { return r.rank.width || r.rank.height }

// surroundings holds the node context evaluated against rule conditions.
type surroundings struct {
	state style.State
	theme *style.Theme
	room  style.Size
}

func (s *surroundings) meet(condition any) bool {
	switch c := condition.(type) {
	case style.State:
		return s.state.Has(c)
	case style.Scheme:
		return s.theme != nil && s.theme.Scheme == c
	case style.Density:
		return s.theme != nil && s.theme.Density == c
	case style.RenderMode:
		return s.theme != nil && s.theme.Render == c
	case style.MotionLevel:
		return s.theme != nil && s.theme.Motion == c
	case cond.Ruled:
		r := c.Ruling()
		switch r.Kind {
		case cond.MinWidth:
			return s.room.W >= r.Cells
		case cond.MaxWidth:
			return s.room.W <= r.Cells
		case cond.MinHeight:
			return s.room.H >= r.Cells
		case cond.MaxHeight:
			return s.room.H <= r.Cells
		case cond.AnyOf:
			return slices.ContainsFunc(r.Parts(), s.meet)
		case cond.NotOf:
			return !s.meet(r.Parts()[0])
		}
	}
	return false
}

func (s *surroundings) meetAll(conditions []any) bool {
	for _, c := range conditions {
		if !s.meet(c) {
			return false
		}
	}
	return true
}

// look caches a resolved cascade result for a specific set of matched rules and parent size.
type look struct {
	id    uint32       // Unique per-node identifier for measurement cache keys.
	style *style.Style // Merged style from base and all matched rules.
	box   box

	met  []uint64   // Bitset of matched rules.
	room style.Size // Parent offered size when style has relative spacing.
}

// maxLooks limits the per-node look cache size.
const maxLooks = 16

// setBase sets n's base style, recompiles its conditional rules, and clears cached looks.
func (n *Node) setBase(base *style.Style) {
	n.base = base
	n.rules, n.looks = nil, nil
	relative, byRoom := hasRelativeSpace(base), false
	if len(base.When) > 0 {
		n.rules = rulesOf(base.When)
		for i := range n.rules {
			relative = relative || hasRelativeSpace(&n.rules[i].over)
			byRoom = byRoom || n.rules[i].dependsOnRoom()
		}
	}
	n.relative = relative
	if roomy := relative || byRoom; roomy != n.roomy {
		n.roomy = roomy
		if roomy {
			n.tree.roomy++
		} else {
			n.tree.roomy--
		}
	}
}

// cascade resolves and caches n's active look for its current state, theme, and parent room.
func (n *Node) cascade(room style.Size) *look {
	if len(n.rules) == 0 && !n.relative {
		if len(n.looks) == 0 {
			n.keepLook(&look{style: n.base, box: newBox(n.base, room)})
		}
		return n.looks[0]
	}
	around := surroundings{state: n.State(), theme: n.inherits.theme, room: room}
	met := n.tree.met[:0]
	some := false
	for i := range n.rules {
		if i%64 == 0 {
			met = append(met, 0)
		}
		if around.meetAll(n.rules[i].conditions) {
			met[i/64] |= 1 << (i % 64)
			some = true
		}
	}
	n.tree.met = met
	if !n.relative {
		room = style.Size{}
	}
	for _, l := range n.looks {
		if l.room == room && slices.Equal(l.met, met) {
			return l
		}
	}
	l := &look{style: n.base, met: slices.Clone(met), room: room}
	if some {
		styles := append(n.tree.styles[:0], *n.base)
		for i := range n.rules {
			if met[i/64]&(1<<(i%64)) != 0 {
				styles = append(styles, n.rules[i].over)
			}
		}
		merged := style.Merge(styles...)
		l.style = &merged
		clear(styles)
		n.tree.styles = styles[:0]
	}
	l.box = newBox(l.style, room)
	n.keepLook(l)
	return l
}

func (n *Node) keepLook(l *look) {
	n.lastLook++
	l.id = n.lastLook
	if len(n.looks) >= maxLooks {
		n.looks = slices.Delete(n.looks, 0, 1)
	}
	n.looks = append(n.looks, l)
	n.tree.sticky = n.tree.sticky || l.box.sticky
}

// offer updates n's provisional look for a candidate parent room before reading its style.
// During layout probing, n.look may switch repeatedly without mutating n.shown.
func (n *Node) offer(room style.Size) {
	if n.roomy && room != n.room {
		n.room = room
		n.look = n.cascade(room)
	}
}

// offerAll propagates room to n's children if any node in the tree is size-dependent.
func (n *Node) offerAll(room style.Size) {
	if n.tree.roomy == 0 {
		return
	}
	for _, ch := range n.children {
		ch.offer(room)
	}
}
