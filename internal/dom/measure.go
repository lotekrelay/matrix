package dom

import (
	"math"
	"sync"

	"github.com/lotekrelay/matrix/internal/pack"
	"github.com/lotekrelay/matrix/style"
)

// measureMode controls how a node's size is measured.
// Zero measures the node's preferred size within the available space.
type measureMode uint8

const (
	exactWidth  measureMode = 1 << iota // Treat maxW as the node's exact width.
	leastHeight                         // Treat clipping boxes without a fixed height as empty.
	anyHeight                           // Ignore the node's styled height.
)

// measures caches measurement results for a node until its inputs change.
type measures struct {
	measured bool // Cache fields below are valid.
	entries  [4]measureEntry
	count    uint8
	next     uint8
	spill    []measureEntry // Evicted entries retained for the current layout generation.
	spilled  uint64         // Layout generation that spill belongs to.
	collapse collapse
	least    int // Cached minimum width in columns when hasLeast is true.
	hasLeast bool
	offers   bool // A child's style depends on the container size offered by this node.
}

// collapse caches the result of canCollapse.
type collapse uint8

const (
	collapseUnknown collapse = iota
	collapseNever
	collapsePossible
)

// measureEntry caches a measured size valid for widths in [lo, hi] and, when
// dependsH is true, only for maxH.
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

// widthRange is the inclusive range of widths for which a measurement remains valid.
type widthRange struct{ lo, hi int }

var anyWidth = widthRange{math.MinInt, math.MaxInt}

func onlyWidth(w int) widthRange { return widthRange{w, w} }

func (r widthRange) intersect(o widthRange) widthRange {
	return widthRange{max(r.lo, o.lo), min(r.hi, o.hi)}
}

// side splits r at threshold t and returns the half containing w.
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

// measurement holds a node's measured size and its validity bounds.
type measurement struct {
	w, h     int
	dependsH bool       // Result depends on the available height.
	widths   widthRange // Available widths that produce the same size.
}

// validate resets n's measurement cache if it has been invalidated.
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

// gone reports whether n is excluded from layout.
func (n *Node) gone() bool { return n.hidden || n.look.box.display == style.DisplayNone }

// flows reports whether n participates in its parent's normal flow.
func (n *Node) flows() bool { return !n.look.box.absolute && !n.gone() }

// measure returns n's size within maxW by maxH cells, clamped to its min/max constraints.
func (n *Node) measure(maxW, maxH int, mode measureMode) measurement {
	m := n.measureContent(maxW, maxH, mode)
	m.w = n.look.box.x.clamp(m.w, maxW)
	m.h = n.clampHeight(m.h, maxH, mode)
	return m
}

// measureAt returns n's height at exact width w and whether it depends on maxH.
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

// axis returns n's horizontal or vertical axis adjusted for mode.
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

// collapses reports whether n is a clipping box without a fixed height.
func (n *Node) collapses() bool {
	if n.attrs.Kind != Box || !n.look.box.clips {
		return false
	}
	_, fixed := fixedCells(n.look.box.y.size)
	return !fixed
}

// canCollapse reports whether n's leastHeight measurement may be smaller than
// its normal height because n or a contributing descendant collapses.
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
			n.collapse = collapsePossible // A different container size could resolve to a collapsible style.
		}
	}
	return n.collapse == collapsePossible
}

// measureContent returns n's cached or computed measurement before applying n's min/max bounds.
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

// compute calculates n's uncached measurement for measureContent.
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
		// Zero width cannot display text, and wrapping at width 1 would invent extra rows.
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

// measurePicture returns a drawing's size within width columns, or at exact width when fixed is true.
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

// leastWidth returns n's minimum width in columns, including border and padding,
// without breaking inside words. Truncated text and clipping boxes contribute zero inner width.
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
		// Evaluate children's conditional styles at zero width (minimum container width).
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

// leastShare returns the minimum columns n occupies in its parent, using its
// fixed width or leastWidth clamped by min/max bounds plus margins.
func (n *Node) leastShare() int {
	x := &n.look.box.x
	w, ok := fixedCells(x.size)
	if !ok {
		w = n.leastWidth()
	}
	free := x.indefinite()
	return free.clamp(w, 0) + x.margins()
}

// savedSizes holds a node's original sizing fields and measurement cache while temporarily overridden.
type savedSizes struct {
	node     *Node
	look     *look
	x, y     [3]style.Dimension
	basis    style.Dimension
	measures measures
}

// sizeStash temporarily overrides node sizing fields during measurement and restores them via restore.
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

// withoutShares replaces percentage sizes on n's children with indefinite
// dimensions along each axis where n's size is not yet definite. Resolving
// percentages against the outer available space would skew intrinsic sizing;
// final layout resolves them against n's settled size.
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
