package dom

import (
	"math"
	"sync"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// measureMode says what a measurement is to find out. Without a flag that is the size a node likes to have in the
// space that is given.
type measureMode uint8

const (
	exactWidth  measureMode = 1 << iota // The given width is the width of the node.
	leastHeight                         // Boxes that clip their content and have no height of their own count as empty.
	anyHeight                           // The height that the style of the node gives it does not count.
)

// measures are the sizes that are known of a node. They hold until something in it changes.
type measures struct {
	measured bool // What follows is up to date.
	entries  [4]measureEntry
	count    uint8
	next     uint8
	spill    []measureEntry // Entries that a layout has had no room for, kept until the next one.
	spilled  uint64         // The layout that spill is from.
	collapse collapse
	least    int  // Fewest columns, if hasLeast.
	hasLeast bool // The node has been asked for them.
	offers   bool // The look of a child depends on the room that the node offers.
}

// collapse is what is known about the answer of canCollapse.
type collapse uint8

const (
	collapseUnknown collapse = iota
	collapseNever
	collapsePossible
)

// measureEntry is the size that a node takes up for any width from lo to hi, and any height or, if it depends on that,
// for maxH.
type measureEntry struct {
	look     uint32
	lo, hi   int32
	maxH     int32
	w, h     int32
	mode     measureMode
	dependsH bool
}

func (e *measureEntry) matches(look uint32, maxW, maxH int, mode measureMode) bool {
	return e.look == look && e.mode == mode && int(e.lo) <= maxW && maxW <= int(e.hi) &&
		maxW > math.MinInt32 && maxW < math.MaxInt32 && (!e.dependsH || int(e.maxH) == maxH)
}

func (e *measureEntry) widths() widthRange {
	r := widthRange{int(e.lo), int(e.hi)}
	if e.lo == math.MinInt32 {
		r.lo = math.MinInt
	}
	if e.hi == math.MaxInt32 {
		r.hi = math.MaxInt
	}
	return r
}

func newMeasureEntry(look uint32, maxW, maxH int, m measurement, mode measureMode) (measureEntry, bool) {
	fits := func(v int) bool { return v > math.MinInt32 && v < math.MaxInt32 }
	if !fits(maxW) || !fits(maxH) || !fits(m.w) || !fits(m.h) {
		return measureEntry{}, false
	}
	lo, hi := int32(math.MinInt32), int32(math.MaxInt32)
	if m.widths.lo != math.MinInt {
		lo = int32(min(max(m.widths.lo, math.MinInt32+1), maxW))
	}
	if m.widths.hi != math.MaxInt {
		hi = int32(max(min(m.widths.hi, math.MaxInt32-1), maxW))
	}
	return measureEntry{
		look: look, lo: lo, hi: hi, maxH: int32(maxH), w: int32(m.w), h: int32(m.h), mode: mode, dependsH: m.dependsH,
	}, true
}

// widthRange is the widths for which a measurement stays the same.
type widthRange struct{ lo, hi int }

var anyWidth = widthRange{math.MinInt, math.MaxInt}

func onlyWidth(w int) widthRange { return widthRange{w, w} }

func (r widthRange) intersect(o widthRange) widthRange {
	return widthRange{max(r.lo, o.lo), min(r.hi, o.hi)}
}

// side cuts r at t, and keeps the side that w is on.
func (r widthRange) side(w, t int) widthRange {
	if w >= t {
		return r.intersect(widthRange{t, math.MaxInt})
	}
	return r.intersect(widthRange{math.MinInt, t - 1})
}

func (r widthRange) shift(d int) widthRange {
	if r.lo != math.MinInt {
		r.lo += d
	}
	if r.hi != math.MaxInt {
		r.hi += d
	}
	return r
}

func (r widthRange) has(w int) bool { return r.lo <= w && w <= r.hi }

// measurement is a size, and what it depends on.
type measurement struct {
	w, h     int
	dependsH bool       // Another height to be in may change it.
	widths   widthRange // The widths to be in that do not change it.
}

// validate drops what is known about n if it has changed since.
func (n *Node) validate() {
	if n.measured {
		return
	}
	n.measures = measures{measured: true, spill: n.spill[:0]}
	if n.tree.roomy > 0 {
		for _, ch := range n.children {
			n.offers = n.offers || ch.roomy
		}
	}
}

// gone reports whether n takes no part in the layout of its parent.
func (n *Node) gone() bool { return n.hidden || n.look.box.display == style.DisplayNone }

// flows reports whether n takes up space in its parent.
func (n *Node) flows() bool { return !n.look.box.absolute && !n.gone() }

// measure returns the size that n takes up with maxW by maxH cells to be in, with its own bounds applied.
func (n *Node) measure(maxW, maxH int, mode measureMode) measurement {
	m := n.measureContent(maxW, maxH, mode)
	m.w = n.look.box.x.clamp(m.w, maxW)
	m.h = n.clampHeight(m.h, maxH, mode)
	return m
}

// measureAt returns the height that n has at the width w.
func (n *Node) measureAt(w, maxH int, mode measureMode) (h int, dependsH bool) {
	m := n.measureContent(w, maxH, mode|exactWidth)
	return n.clampHeight(m.h, maxH, mode), m.dependsH
}

func (n *Node) clampHeight(h, maxH int, mode measureMode) int {
	if mode == 0 {
		return n.look.box.y.clamp(h, maxH)
	}
	vertical := n.axis(false, mode)
	return vertical.clamp(h, maxH)
}

// axis returns an axis of n as measurements in the given mode see it.
func (n *Node) axis(horizontal bool, mode measureMode) axis {
	a := *n.look.box.axis(horizontal)
	switch {
	case horizontal || mode == 0:
	case mode&anyHeight != 0:
		a.size = style.Auto
	case mode&leastHeight != 0 && n.collapses():
		lo, hi := openBounds(indefinite(a.size), 0)
		_, insets := n.look.box.insets()
		a.size = style.Cells(roundCells(within(float64(insets), lo, hi)))
	}
	return a
}

// collapses reports whether n is a box that clips its content and has no height of its own.
func (n *Node) collapses() bool {
	if n.attrs.Kind != Box || !n.look.box.clips {
		return false
	}
	_, fixed := fixedCells(n.look.box.y.size)
	return !fixed
}

// canCollapse reports whether the least height of n may be less than its usual one, because a box in it that counts for
// its height collapses.
func (n *Node) canCollapse() bool {
	if n.attrs.Kind != Box || n.look.box.clips {
		return n.collapses()
	}
	n.validate()
	if n.collapse == collapseUnknown {
		n.collapse = collapseNever
		b := &n.look.box
		column := b.display == style.DisplayFlex && !b.row
		for _, ch := range n.children {
			if ch.flows() && (!column || ch.look.box.shrinks) && ch.canCollapse() {
				n.collapse = collapsePossible
				break
			}
		}
		if n.offers || n.roomy {
			n.collapse = collapsePossible // With another look it may.
		}
	}
	return n.collapse == collapsePossible
}

// measureContent is measure without the bounds that the style of n sets.
func (n *Node) measureContent(maxW, maxH int, mode measureMode) measurement {
	n.validate()
	if mode&leastHeight != 0 && !n.canCollapse() {
		mode &^= leastHeight
	}
	if mode&anyHeight != 0 && isOpen(n.look.box.y.size) {
		mode &^= anyHeight
	}
	look := n.look.id
	for _, entries := range [...][]measureEntry{n.entries[:n.count], n.spill} {
		for i := range entries {
			if e := &entries[i]; e.matches(look, maxW, maxH, mode) {
				return measurement{int(e.w), int(e.h), e.dependsH, e.widths()}
			}
		}
	}
	m := n.compute(maxW, maxH, mode)
	entry, ok := newMeasureEntry(look, maxW, maxH, m, mode)
	if !ok {
		m.widths = onlyWidth(maxW)
		return m
	}
	n.keepMeasure(entry)
	m.widths = entry.widths()
	return m
}

func (n *Node) keepMeasure(entry measureEntry) {
	at := n.count
	if int(at) < len(n.entries) {
		n.count++
	} else {
		at = n.next
		n.next = (n.next + 1) % uint8(len(n.entries))
		if n.spilled != n.tree.generation {
			n.spilled = n.tree.generation
			n.spill = n.spill[:0]
		}
		n.spill = append(n.spill, n.entries[at])
	}
	n.entries[at] = entry
}

// compute measures n. It is what measureContent remembers the results of.
func (n *Node) compute(maxW, maxH int, mode measureMode) measurement {
	b := &n.look.box
	vertical := n.axis(false, mode)
	if mode&leastHeight != 0 && n.collapses() {
		m := n.measureContent(maxW, maxH, mode&^leastHeight)
		h, _ := whole(vertical.size, maxH)
		m.h, m.dependsH = vertical.clamp(h, maxH), m.dependsH || vertical.isRelative()
		return m
	}
	extraW, extraH := b.insets()

	exact := mode&exactWidth != 0
	hasW, boundW := exact, maxW
	widths := onlyWidth(maxW)
	if !exact {
		if w, ok := whole(b.x.size, maxW); ok {
			hasW, boundW = true, b.x.clamp(w, maxW)
			if !b.x.isRelative() {
				widths = anyWidth
			}
		} else {
			boundW = b.x.clamp(maxW, maxW)
		}
	}
	boundH, hasH := whole(vertical.size, maxH)
	if !hasH {
		boundH = maxH
	}
	boundH = vertical.clamp(boundH, maxH)
	dependsH := vertical.isRelative()
	if hasW && hasH {
		return measurement{boundW, boundH, dependsH, widths}
	}

	innerW, innerH := max(0, boundW-extraW), max(0, boundH-extraH)
	var in measurement
	switch n.attrs.Kind {
	case Text:
		in = n.measureText(innerW, exact)
	case Drawing:
		in = n.measurePicture(innerW, hasW)
	case Box:
		n.offerAll(style.Size{W: innerW, H: innerH})
		if b.display == style.DisplayGrid {
			in = n.measureGrid(innerW, innerH, hasW, hasH, mode&leastHeight)
		} else {
			var stash sizeStash
			stash.withoutShares(n, !hasW, !hasH)
			in = n.measureFlex(innerW, innerH, extraW, hasW, mode&leastHeight)
			stash.restore()
		}
		if n.offers {
			in.widths, in.dependsH = onlyWidth(innerW), true
		}
		dependsH = dependsH || in.dependsH && (!hasH || dependsH)
	}

	m := measurement{in.w + extraW, in.h + extraH, dependsH, widths}
	if hasW {
		m.w = boundW
	} else if isOpen(b.x.size) && isOpen(b.x.min) && isOpen(b.x.max) && maxW >= extraW {
		m.widths = in.widths.shift(extraW).intersect(widthRange{extraW, math.MaxInt})
	}
	if hasH {
		m.h = boundH
	}
	return m
}

func (n *Node) measureText(width int, exact bool) (m measurement) {
	m.widths = onlyWidth(width)
	if exact && width <= 0 {
		// There is no column to show anything in, and wrapping at one would only add empty rows.
		m.h = 1
		return m
	}
	wrap := n.look.style.TextWrap
	room := max(1, width)
	m.w, m.h = n.textSize(room, wrap)
	switch {
	case wrap == style.WrapNone:
		m.widths = anyWidth
	case n.text.widest <= room:
		m.widths = widthRange{n.text.widest, math.MaxInt}
	}
	return m
}

// measurePicture returns the cells that a drawing likes to have in width columns, which are its own if fixed is true.
func (n *Node) measurePicture(width int, fixed bool) (m measurement) {
	m.widths = anyWidth
	pic := n.attrs.Drawing
	if pic == nil {
		return m
	}
	m.w, m.h = max(pic.Size.W, 0), max(pic.Size.H, 0)
	if m.w > width || fixed {
		m.w, m.widths = width, onlyWidth(width)
	} else {
		m.widths = widthRange{m.w, math.MaxInt}
	}
	if pic.Image != nil && pic.Size.W > 0 && pic.Size.H > 0 && m.w != pic.Size.W {
		m.h = max(1, pack.RoundDim(float64(pic.Size.H)*float64(m.w)/float64(pic.Size.W)))
	}
	return m
}

// leastWidth returns the fewest columns that n can have, with border and padding, without a break inside of a word.
// Text that is cut off instead of wrapped needs none, and neither does a box that clips its content.
func (n *Node) leastWidth() int {
	n.validate()
	if n.hasLeast {
		return n.least
	}
	b := &n.look.box
	least, _ := b.insets()
	switch {
	case n.attrs.Kind == Text:
		least += n.leastTextWidth(n.look.style.TextWrap)
	case n.attrs.Kind == Drawing || b.clips:
	default:
		// The narrowest that it can be is what its children are offered.
		n.offerAll(style.Size{H: math.MaxInt32})
		if b.display == style.DisplayGrid {
			least += n.leastGridWidth()
		} else {
			least += n.leastFlexWidth()
		}
	}
	if !n.roomy {
		n.least, n.hasLeast = least, true
	}
	return least
}

func (n *Node) leastFlexWidth() int {
	b := &n.look.box
	beside := b.row && !b.wrap
	sum, count := 0, 0
	for _, ch := range n.children {
		if !ch.flows() {
			continue
		}
		if w := ch.leastShare(); beside {
			sum += w
			count++
		} else {
			sum = max(sum, w)
		}
	}
	if count > 1 {
		columns, _ := gaps(n.look.style, 0, 0)
		sum += (count - 1) * columns
	}
	return sum
}

// leastShare returns the fewest columns that n takes up inside of its parent: its width if that is fixed, or else its
// least one, and the margins.
func (n *Node) leastShare() int {
	x := &n.look.box.x
	w, ok := fixedCells(x.size)
	if !ok {
		w = n.leastWidth()
	}
	free := x.indefinite()
	return free.clamp(w, 0) + x.margins()
}

// savedSizes are the sizes of a node that is measured as if it had others.
type savedSizes struct {
	node     *Node
	look     *look
	x, y     [3]style.Dimension
	basis    style.Dimension
	measures measures
}

// sizeStash has the sizes and the measurements of nodes that are measured as if they had other sizes, until restore
// gives them back.
type sizeStash struct{ saved *[]savedSizes }

var stashes = sync.Pool{New: func() any { return new([]savedSizes) }}

func (st *sizeStash) save(n *Node) {
	if st.saved == nil {
		st.saved = stashes.Get().(*[]savedSizes)
	}
	b := &n.look.box
	*st.saved = append(*st.saved, savedSizes{
		node: n, look: n.look, basis: b.basis, measures: n.measures,
		x: [3]style.Dimension{b.x.size, b.x.min, b.x.max},
		y: [3]style.Dimension{b.y.size, b.y.min, b.y.max},
	})
	n.measures = measures{}
}

func (st *sizeStash) restore() {
	if st.saved == nil {
		return
	}
	saved := *st.saved
	for i := len(saved) - 1; i >= 0; i-- {
		old := &saved[i]
		b := &old.look.box
		b.x.size, b.x.min, b.x.max = old.x[0], old.x[1], old.x[2]
		b.y.size, b.y.min, b.y.max = old.y[0], old.y[1], old.y[2]
		b.basis = old.basis
		old.node.measures = old.measures
	}
	clear(saved)
	*st.saved = saved[:0]
	stashes.Put(st.saved)
	st.saved = nil
}

// withoutShares has the children of n measured without the sizes that are a share of it, along each axis on which the
// size of n is not settled yet. The layout then takes them from the final size of n. Measuring them as a share of the
// space there is would come to another result.
func (st *sizeStash) withoutShares(n *Node, openW, openH bool) {
	if !openW && !openH {
		return
	}
	openMain := openH
	if n.look.box.row {
		openMain = openW
	}
	for _, ch := range n.children {
		st.withoutShare(ch, openW, openH, openMain)
	}
}

func (st *sizeStash) withoutShare(n *Node, w, h, basis bool) {
	b := &n.look.box
	w, h, basis = w && b.x.isRelative(), h && b.y.isRelative(), basis && isRelative(b.basis)
	if !w && !h && !basis {
		return
	}
	st.save(n)
	if w {
		b.x = b.x.indefinite()
	}
	if h {
		b.y = b.y.indefinite()
	}
	if basis {
		b.basis = indefinite(b.basis)
	}
}
