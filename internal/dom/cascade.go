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

// rule is a style that applies under conditions, all of which have to be met.
type rule struct {
	conditions []any
	over       style.Style // Without its When, which has become rules of its own.
	rank       rank
}

// rank is where a rule stands among those that apply. A higher one is laid over a lower one. The fields are compared
// from the first to the last.
type rank struct {
	states     int         // How many states the conditions name.
	mask       style.State // The states. Of as many, those that are declared last make the greater number.
	height     bool        // Rows of the parent count,
	heightRare int         // and this is how seldom the conditions on them are met.
	width      bool        // The same for columns.
	widthRare  int
	theme      int  // How many conditions there are on the theme.
	strict     bool // All of the conditions have to be met, without a choice between some.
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

// lengths is a range of lengths, both ends included.
type lengths struct{ lo, hi int }

var anyLength = lengths{0, math.MaxInt}

// rarity returns a number that is greater for a smaller range.
func (l lengths) rarity() int { return -max(l.hi-l.lo, 0) }

func (l lengths) and(o lengths) lengths { return lengths{max(l.lo, o.lo), min(l.hi, o.hi)} }
func (l lengths) or(o lengths) lengths  { return lengths{min(l.lo, o.lo), max(l.hi, o.hi)} }

// not returns the lengths outside of l, or all if they are on both sides of it.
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

// subject is what a condition is about.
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

// spell appends a notation of condition to dst, to tell apart those that nothing else puts in an order.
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

// rulesOf returns what when comes to, in the order in which it applies.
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

// dependsOnRoom reports whether r applies by what the parent offers.
func (r *rule) dependsOnRoom() bool { return r.rank.width || r.rank.height }

// surroundings is what conditions are checked against.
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

// look is what the cascade comes to under certain conditions.
type look struct {
	id    uint32       // Tells the looks of a node apart.
	style *style.Style // The styles that apply, laid over each other.
	box   box

	met  []uint64   // The rules that are met, one bit for each.
	room style.Size // What the parent offers, if lengths in style are a share of that.
}

// maxLooks is how many looks a node remembers.
const maxLooks = 16

// setBase makes base the style that the cascade of n starts from.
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

// cascade returns the look that n has in what is around it, if its parent offers room.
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

// offer tells n what room its parent has for it, before its style is read. While a layout tries out sizes, that can
// change its look back and forth.
func (n *Node) offer(room style.Size) {
	if n.roomy && room != n.room {
		n.room = room
		n.look = n.cascade(room)
	}
}

// offerAll offers room to the children of n.
func (n *Node) offerAll(room style.Size) {
	if n.tree.roomy == 0 {
		return
	}
	for _, ch := range n.children {
		ch.offer(room)
	}
}
