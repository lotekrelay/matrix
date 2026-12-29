package dom

import (
	"math"
	"sync"

	"github.com/lotekrelay/matrix/style"
)

// flow holds flex container parameters oriented along the main and cross axes.
type flow struct {
	node        *Node
	row, wrap   bool
	main, cross int // Content box size in cells.

	// Available space for content-sized items. Exceeds the content box when the container
	// shrinks to fit content, keeping item sizing consistent with the measurement pass.
	mainRoom, crossRoom int

	mainGap, crossGap int
	mode              measureMode // Measurement flags (normal or minimum height).
	dependsH          bool        // True if any item's measurement depends on available height.
}

func newFlow(n *Node, w, h int, room style.Size, mode measureMode) flow {
	b := &n.look.box
	columns, rows := gaps(n.look.style, w, h)
	f := flow{
		node: n, mode: mode, row: b.row, wrap: b.wrap,
		main: h, cross: w, mainRoom: room.H, crossRoom: room.W, mainGap: rows, crossGap: columns,
	}
	if f.row {
		f.main, f.cross, f.mainRoom, f.crossRoom, f.mainGap, f.crossGap = w, h, room.W, room.H, columns, rows
	}
	return f
}

// flexItem tracks one in-flow child during flex layout. Main-axis sizes stay unrounded
// until line resolution so fractional percentages sum accurately across the line.
type flexItem struct {
	node      *Node
	base      float64 // Unclamped flex base size.
	hyp       float64 // Hypothetical main size (base clamped to [minMain, maxMain]).
	target    float64
	violation float64
	minMain   float64
	maxMain   float64
	main      int
	cross     int
	frozen    bool
	settled   bool // Cross size comes from explicit style or container stretch, not content.
	byContent bool // Main size came from content measurement.
	grow      float64
	shrink    float64
	before    int // Leading and trailing main-axis margins.
	after     int
	above     int // Leading and trailing cross-axis margins.
	below     int
}

func (it *flexItem) margins() int      { return it.before + it.after }
func (it *flexItem) crossMargins() int { return it.above + it.below }

// alignOf resolves ch's cross-axis (flex) or block-axis (grid) alignment within parent.
func alignOf(parent, ch *Node) style.Align {
	return resolveAlign(ch.look.style.AlignSelf, parent.look.style.AlignItems)
}

// resolveAlign returns own if set, otherwise container, defaulting to [style.Stretch].
func resolveAlign(own, container style.Align) style.Align {
	switch {
	case own != style.AlignAuto:
		return own
	case container != style.AlignAuto:
		return container
	}
	return style.Stretch
}

func isStretched(parent, ch *Node) bool { return alignOf(parent, ch) == style.Stretch }

// itemMode returns the measurement mode for ch. Non-shrinking column items always use mode 0.
func (f *flow) itemMode(ch *Node) measureMode {
	if !f.row && !ch.look.box.shrinks {
		return 0
	}
	return f.mode
}

func (f *flow) item(ch *Node) flexItem {
	b := &ch.look.box
	mode := f.itemMode(ch)
	main, cross := ch.axis(f.row, mode), b.axis(!f.row)
	it := flexItem{
		node: ch, grow: b.grow, shrink: b.shrink(),
		before: main.before, after: main.after, above: cross.before, below: cross.after,
	}
	it.minMain, it.maxMain = main.bounds(f.main)
	basis, hasBasis := exact(b.basis, f.main)
	if hasBasis {
		it.base = basis
	} else if size, ok := exact(main.size, f.main); ok {
		it.base = size
	} else {
		it.byContent = true
		if f.row {
			m := ch.measureContent(max(0, f.mainRoom-it.margins()), max(0, f.crossRoom-it.crossMargins()), 0)
			it.base = float64(m.w)
			f.dependsH = f.dependsH || m.dependsH
		} else {
			_, m := f.columnItemSize(ch, mode)
			it.base = float64(m.h)
		}
	}
	// A column item without an explicit flex basis already uses its content height; compute
	// its automatic minimum only if it shrinks.
	if f.row || hasBasis {
		it.minMain = f.itemMin(ch)
	}
	it.hyp = within(it.base, it.minMain, it.maxMain)
	return it
}

// itemMin returns ch's minimum main-axis size: its explicit min bound if set (including
// [style.Zero]), or its automatic content minimum so shrinking does not break words or clip
// lines. Clipping containers have no automatic minimum.
func (f *flow) itemMin(ch *Node) float64 {
	main := ch.axis(f.row, f.itemMode(ch))
	lo, hi := main.bounds(f.main)
	if _, ok := exact(main.min, f.main); ok || ch.look.box.clips {
		return lo
	}
	if size, ok := exact(main.size, f.main); ok {
		hi = min(hi, size)
	}
	if hi <= lo {
		return lo
	}
	if f.row {
		return within(float64(ch.leastWidth()), lo, hi)
	}
	_, m := f.columnItemSize(ch, leastHeight|anyHeight)
	return within(float64(m.h), lo, hi)
}

// columnItemSize returns ch's resolved width in a column flex container and its content measurement at that width.
func (f *flow) columnItemSize(ch *Node, mode measureMode) (w int, m measurement) {
	b := &ch.look.box
	fill := !f.wrap && isStretched(f.node, ch)
	avail, room := max(0, f.cross-b.x.margins()), max(0, f.crossRoom-b.x.margins())
	w, m = ch.fitWidth(f.cross, avail, room, max(0, f.mainRoom-b.y.margins()), fill, mode)
	f.dependsH = f.dependsH || m.dependsH
	return w, m
}

// fitWidth resolves n's width within a container of parentW cells (avail after margins)
// and returns its content measurement at that width. If n has no explicit width, it fills
// avail when fill is true or measures its content within room.
func (n *Node) fitWidth(parentW, avail, room, availH int, fill bool, mode measureMode) (w int, m measurement) {
	x := &n.look.box.x
	w, ok := whole(x.size, parentW)
	if !ok && fill {
		w, ok = avail, true
	}
	if !ok {
		m = n.measureContent(room, availH, mode)
		w = m.w
	}
	if w = x.clamp(w, parentW); ok || w > room {
		m = n.measureContent(w, availH, mode|exactWidth)
	}
	return w, m
}

// resolveLengths distributes avail cells (minus gaps and margins) among items on one flex line.
func (f *flow) resolveLengths(items []flexItem, avail int) {
	outer := (len(items) - 1) * f.mainGap
	sum := 0.0
	for i := range items {
		outer += items[i].margins()
		sum += items[i].hyp
	}
	round := rounder{unit: 1}
	free := float64(avail-outer) - sum
	if free == 0 || free < 0 && f.node.look.box.scrolls {
		for i := range items {
			items[i].main = round.take(items[i].hyp)
		}
		return
	}
	growing := free > 0

	initial := float64(avail - outer)
	for i := range items {
		it := &items[i]
		factor := it.shrink
		if growing {
			factor = it.grow
		} else if !f.row && factor > 0 {
			it.minMain = f.itemMin(it.node)
		}
		it.frozen = factor <= 0 || growing && it.base > it.hyp || !growing && it.base < it.hyp
		it.target = it.base
		if it.frozen {
			it.target = it.hyp
		}
		initial -= it.target
	}
	for range len(items) + 1 {
		if !distribute(items, float64(avail-outer), initial, growing) {
			break
		}
	}
	for i := range items {
		items[i].main = round.take(items[i].target)
	}
}

// distribute runs one iteration of CSS flex space distribution across unfrozen items,
// freezing items that hit min/max bounds. It returns false when all items are frozen.
func distribute(items []flexItem, avail, initial float64, growing bool) (more bool) {
	const eps = 1e-9
	remaining, factors, scaled := avail, 0.0, 0.0
	for i := range items {
		it := &items[i]
		if it.frozen {
			remaining -= it.target
			continue
		}
		more = true
		remaining -= it.base
		if growing {
			factors += it.grow
		} else {
			factors += it.shrink
			scaled += it.shrink * it.base
		}
	}
	if !more {
		return false
	}
	if factors < 1 {
		if part := initial * factors; math.Abs(part) < math.Abs(remaining) {
			remaining = part
		}
	}
	total := 0.0
	for i := range items {
		it := &items[i]
		if it.frozen {
			continue
		}
		length := it.base
		switch {
		case growing:
			length += remaining * it.grow / factors
		case scaled > 0:
			length += remaining * it.shrink * it.base / scaled
		}
		it.target = within(length, it.minMain, it.maxMain)
		it.violation = it.target - length
		total += it.violation
	}
	for i := range items {
		it := &items[i]
		it.frozen = it.frozen || math.Abs(total) <= eps ||
			total > 0 && it.violation > eps || total < 0 && it.violation < -eps
	}
	return true
}

// alignOffset returns the leading offset in cells for an item aligned within container.
func alignOffset(align style.Align, container, item, before, after int) int {
	switch align {
	case style.Center:
		return before + (container-item-before-after)/2
	case style.End:
		return container - item - after
	}
	return before
}

// justifyOffset returns the cumulative free space placed before item k of count.
func justifyOffset(justify style.Align, free, k, count int) int {
	switch justify {
	case style.Center:
		return free / 2
	case style.End:
		return free
	case style.SpaceBetween:
		if count > 1 {
			return free * k / (count - 1)
		}
	case style.SpaceAround:
		return free * (2*k + 1) / (2 * count)
	case style.SpaceEvenly:
		return free * (k + 1) / (count + 1)
	}
	return 0
}

// exceeds reports whether rounded length exceeds avail.
func exceeds(length float64, avail int) bool {
	return math.Round(length+1e-9) > float64(avail)
}

// nextLine packs and resolves flex sizes for the next line fitting in avail cells, returning
// the line and the remaining items.
func (f *flow) nextLine(items []flexItem, avail int) (line, rest []flexItem) {
	end := len(items)
	if f.wrap && avail > 0 {
		length := 0.0
		for i := range items {
			if length += items[i].hyp + float64(items[i].margins()); i > 0 && exceeds(length, avail) {
				end = i
				break
			}
			length += float64(f.mainGap)
		}
	}
	f.resolveLengths(items[:end], avail)
	return items[:end], items[end:]
}

var flexItems = sync.Pool{New: func() any { return new([]flexItem) }}

// items collects in-flow children into a pooled slice; callers must return it via putItems.
func (f *flow) items() *[]flexItem {
	items := flexItems.Get().(*[]flexItem)
	for _, ch := range f.node.children {
		if ch.flows() {
			*items = append(*items, f.item(ch))
		}
	}
	return items
}

func putItems(items *[]flexItem) {
	clear(*items)
	*items = (*items)[:0]
	flexItems.Put(items)
}

// placeFlex positions n's flex children and returns their total content extent.
func (p *pass) placeFlex(n *Node, clip style.Rect, room style.Size) (extent style.Size) {
	f := newFlow(n, n.content.W, n.content.H, room, 0)
	items := f.items()
	defer putItems(items)

	b := &n.look.box
	justify := n.look.style.JustifyContent
	if b.reverse {
		switch justify {
		case style.AlignAuto, style.Start, style.Stretch:
			justify = style.End
		case style.End:
			justify = style.Start
		}
	}

	contentMain, contentCross, crossAt := 0, 0, 0
	for rest := *items; len(rest) > 0; {
		var line []flexItem
		line, rest = f.nextLine(rest, f.main)
		single := len(line) == len(*items)

		sum := (len(line) - 1) * f.mainGap
		lineCross := 0
		for i := range line {
			it := &line[i]
			sum += it.main + it.margins()
			f.sizeAcross(it, single && !f.wrap)
			lineCross = max(lineCross, it.cross+it.crossMargins())
		}
		contentMain = max(contentMain, sum)
		contentCross = max(contentCross, crossAt+lineCross)
		if single {
			// A single non-wrapping line matches the container's cross size even when an item overflows;
			// overflowing items still expand contentCross for scrolling.
			if !f.wrap || lineCross < f.cross {
				lineCross = f.cross
			}
			contentCross = max(contentCross, lineCross)
		}

		mainAt, free := 0, f.main-sum
		if free < 0 {
			// Reversed lines overflow past the start edge unless scrollable, where scrolling anchors at 0.
			if b.reverse && !b.scrolls {
				mainAt = free
			}
			free = 0
		}
		along := justify
		if b.reverse && justify == style.SpaceBetween && len(line) == 1 {
			along = style.End // A single SpaceBetween item aligns to the main start (the end edge when reversed).
		}
		for k := range line {
			it := &line[k]
			if b.reverse {
				it = &line[len(line)-1-k]
			}
			align := alignOf(n, it.node)
			if align == style.Stretch && !it.settled {
				it.settled = true
				it.cross = it.node.look.box.axis(!f.row).clamp(max(0, lineCross-it.crossMargins()), f.cross)
			}
			at := style.Rect{
				Point: style.Point{
					X: mainAt + justifyOffset(along, free, k, len(line)) + it.before,
					Y: crossAt + alignOffset(align, lineCross, it.cross, it.above, it.below),
				},
				Size: style.Size{W: it.main, H: it.cross},
			}
			if !f.row {
				at.X, at.Y, at.W, at.H = at.Y, at.X, at.H, at.W
			}
			p.put(n, it.node, at, f.itemRoom(it), clip)
			mainAt += it.margins() + it.main + f.mainGap
		}
		crossAt += lineCross + f.crossGap
	}
	if f.row {
		return style.Size{W: contentMain, H: contentCross}
	}
	return style.Size{W: contentCross, H: contentMain}
}

// sizeAcross computes an item's cross-axis size. When fill is true, stretched items expand to the container cross size.
func (f *flow) sizeAcross(it *flexItem, fill bool) {
	cross := it.node.look.box.axis(!f.row)
	avail := max(0, f.cross-it.crossMargins())
	room := max(0, f.crossRoom-it.crossMargins())
	it.cross, it.settled = whole(cross.size, f.cross)
	switch {
	case it.settled:
	case fill && isStretched(f.node, it.node):
		it.cross, it.settled = avail, true
	case f.row:
		it.cross, _, _ = it.heightWhenFlexed(max(0, f.mainRoom-it.margins()), room, 0)
	default:
		it.cross = it.node.measure(room, f.roomAlong(it), 0).w
	}
	it.cross = cross.clamp(it.cross, f.cross)
}

// roomAlong returns the maximum main-axis space available to an unflexed content-sized item.
func (f *flow) roomAlong(it *flexItem) int {
	if f.node.tree.roomy == 0 || !it.byContent || float64(it.main) != it.hyp {
		return it.main
	}
	return max(it.main, it.node.look.box.axis(f.row).clamp(max(0, f.mainRoom-it.margins()), f.main))
}

// itemRoom returns the maximum offered size for an item's box.
func (f *flow) itemRoom(it *flexItem) style.Size {
	main, cross := f.roomAlong(it), it.cross
	if f.node.tree.roomy > 0 && !it.settled {
		b := it.node.look.box.axis(!f.row)
		cross = max(cross, b.clamp(max(0, f.crossRoom-it.crossMargins()), f.cross))
	}
	if f.row {
		return style.Size{W: main, H: cross}
	}
	return style.Size{W: cross, H: main}
}

// heightWhenFlexed returns a row item's height at its resolved main width.
func (it *flexItem) heightWhenFlexed(availW, availH int, mode measureMode) (h int, dependsH bool, widths widthRange) {
	ch := it.node
	b := &ch.look.box
	widths = anyWidth
	if float64(it.main) == it.hyp && isOpen(b.x.size) && isOpen(b.basis) {
		widths = widths.side(availW, it.main)
		if it.main <= availW {
			m := ch.measure(availW, availH, mode)
			if widths = widths.intersect(m.widths); m.w == it.main {
				return m.h, m.dependsH, widths
			}
		}
	}
	h, dependsH = ch.measureAt(it.main, availH, mode)
	return h, dependsH, widths
}

// measureFlex measures n's flex children within a content box of maxW by maxH cells.
// When definite is true, maxW is the exact content width; extraW is n's horizontal border and padding.
func (n *Node) measureFlex(maxW, maxH, extraW int, definite bool, mode measureMode) measurement {
	f := newFlow(n, maxW, maxH, style.Size{W: maxW, H: maxH}, mode)
	m := flexMeasure{flow: &f, maxW: maxW, maxH: maxH, definite: definite, widths: anyWidth}
	if f.wrap {
		m.widths = onlyWidth(maxW)
	}
	for _, ch := range n.children {
		if ch.flows() {
			m.add(ch)
		}
	}
	if m.count == 0 {
		return measurement{widths: anyWidth}
	}
	if !m.widths.has(maxW) {
		m.widths = onlyWidth(maxW)
	}
	return m.total(extraW)
}

// flexMeasure accumulates intrinsic size measurements for a flex container.
type flexMeasure struct {
	*flow
	maxW, maxH int
	definite   bool
	widths     widthRange
	dependsH   bool

	count    int
	sumMain  int
	sumHyp   float64
	maxCross int
	grows    bool
	hasBasis bool // True if any item has an explicit flex basis or fractional hypothetical size.

	line struct { // Current wrapped line being accumulated.
		main, cross, count int
		hyp                float64
	}
	widest, stacked int // Longest completed line and cumulative cross size of prior lines.
}

func (m *flexMeasure) add(ch *Node) {
	f, b := m.flow, &ch.look.box
	mH, mV := b.x.margins(), b.y.margins()
	mode := f.itemMode(ch)
	w, h := m.measureItem(ch, mode)
	hyp := 0.0
	if f.row || f.wrap {
		it := f.item(ch)
		hyp = it.hyp
		m.hasBasis = m.hasBasis || hyp != math.Trunc(hyp)
		// Row items never shrink below their automatic minimum width, so re-measure height at that width.
		if least := roundCells(it.minMain); f.row && w < least {
			var d bool
			w = least
			h, d = ch.measureAt(least, max(0, m.maxH-mV), mode)
			m.dependsH = m.dependsH || d
			m.widths = onlyWidth(m.maxW)
		}
	}
	if _, ok := exact(b.basis, f.main); ok {
		m.hasBasis = true
		if isRelative(b.basis) {
			if f.row {
				m.widths = onlyWidth(m.maxW)
			} else {
				m.dependsH = true
			}
		}
	}
	m.grows = m.grows || b.grow > 0

	outerMain, outerCross, outerHyp := w+mH, h+mV, hyp+float64(mH)
	if !f.row {
		outerMain, outerCross, outerHyp = h+mV, w+mH, hyp+float64(mV)
	}
	if whole := roundCells(max(outerHyp, 0)); f.wrap && (whole > outerMain || b.grow <= 0) {
		outerMain = whole
	}
	m.count++
	m.sumMain += outerMain
	m.sumHyp += outerHyp
	m.maxCross = max(m.maxCross, outerCross)
	if f.wrap {
		m.addToLine(outerMain, outerCross, outerHyp)
	}
}

// measureItem returns ch's unflexed width and height.
func (m *flexMeasure) measureItem(ch *Node, mode measureMode) (w, h int) {
	f, x := m.flow, &ch.look.box.x
	mH := x.margins()
	availW, availH := max(0, m.maxW-mH), max(0, m.maxH-ch.look.box.y.margins())
	if m.maxW < mH {
		m.widths = onlyWidth(m.maxW)
	}
	stretched := isStretched(f.node, ch)
	var d bool
	if own, ok := whole(x.size, m.maxW); ok {
		w = x.clamp(own, m.maxW)
		h, d = ch.measureAt(w, availH, mode)
		if x.isRelative() {
			m.widths = onlyWidth(m.maxW)
		}
	} else if !f.row && m.definite && !f.wrap && stretched {
		w = x.clamp(availW, m.maxW)
		h, d = ch.measureAt(w, availH, mode)
	} else {
		in := ch.measure(availW, availH, mode)
		w, h, d = in.w, in.h, in.dependsH
		m.widths = m.widths.intersect(in.widths.shift(mH))
		if !f.row && (f.wrap || !stretched) {
			if w > availW {
				natural := h
				var d2 bool
				h, d2 = ch.measureAt(w, availH, mode)
				d = d || d2
				if h != natural {
					m.widths = m.widths.side(m.maxW, w+mH)
				}
			} else {
				m.widths = m.widths.side(m.maxW, w+mH)
			}
		}
	}
	m.dependsH = m.dependsH || d
	return w, h
}

func (m *flexMeasure) addToLine(main, cross int, hyp float64) {
	gap := m.mainGap
	if m.line.count > 0 && exceeds(m.line.hyp+float64(gap)+hyp, m.main) {
		m.widest = max(m.widest, m.line.main)
		m.stacked += m.line.cross + m.crossGap
		m.line.main, m.line.cross, m.line.count, m.line.hyp = 0, 0, 0, 0
	}
	if m.line.count > 0 {
		m.line.main += gap
		m.line.hyp += float64(gap)
	}
	m.line.main += main
	m.line.hyp += hyp
	m.line.cross = max(m.line.cross, cross)
	m.line.count++
}

// lineWidth returns the clamped content box width for content of width w.
func (m *flexMeasure) lineWidth(w, extraW int) int {
	if m.definite {
		return m.maxW
	}
	x := m.node.look.box.x.indefinite()
	return max(0, x.clamp(w+extraW, 0)-extraW)
}

// total finalizes the combined measurement of all accumulated flex items.
func (m *flexMeasure) total(extraW int) measurement {
	f := m.flow
	depends := func(d bool) { m.dependsH = m.dependsH || d }
	depends(f.wrap && !f.row)
	if !f.row && !f.wrap {
		width := m.lineWidth(m.maxCross, extraW)
		if !m.definite {
			sum, d := f.stretchColumn(width, m.sumMain)
			if sum != m.sumMain || width > m.maxW {
				m.widths = m.widths.side(m.maxW, width)
			}
			m.sumMain = sum
			depends(d)
		}
		if m.hasBasis {
			m.widths = onlyWidth(m.maxW)
			sum, d := f.basisLength(width)
			m.sumMain = sum
			depends(d)
		}
	} else if m.hasBasis && !f.wrap && !m.definite {
		sum, d := f.basisLength(m.maxH)
		m.sumMain = sum
		depends(d)
	}

	gaps := (m.count - 1) * f.mainGap
	main, cross := m.sumMain+gaps, m.maxCross
	flexed := func(width int) {
		h, d, widths := f.flexedHeight(width)
		cross = h
		depends(d)
		m.widths = m.widths.intersect(widths)
	}
	switch {
	case f.wrap && f.main > 0:
		longest := max(m.widest, m.line.main)
		main, cross = longest, m.stacked+m.line.cross
		if width := m.lineWidth(main, extraW); f.row && width <= m.maxW && (m.grows || m.hasBasis || longest > width) {
			flexed(width)
		}
	case f.row:
		width := m.lineWidth(main, extraW)
		free := float64(width-gaps) - m.sumHyp
		if m.hasBasis || free < 0 && !f.node.look.box.scrolls || free > 0 && m.grows {
			m.widths = m.widths.side(m.maxW, width)
			if width <= m.maxW {
				flexed(width)
			}
		}
	}
	if !f.row {
		main, cross = cross, main
	}
	return measurement{main, cross, m.dependsH || f.dependsH, m.widths}
}

// stretchColumn returns the adjusted height of a column after stretching auto-width items to width.
func (f *flow) stretchColumn(width, sum int) (length int, dependsH bool) {
	if width > f.cross {
		return sum, false
	}
	length = sum
	for _, ch := range f.node.children {
		if !ch.flows() || !isOpen(ch.look.box.x.size) || !isStretched(f.node, ch) {
			continue
		}
		b := &ch.look.box
		availW, availH := max(0, f.cross-b.x.margins()), max(0, f.main-b.y.margins())
		mode := f.itemMode(ch)
		was := ch.measure(availW, availH, mode)
		w := b.x.clamp(max(0, width-b.x.margins()), f.cross)
		if w == was.w && was.w <= availW {
			continue
		}
		h, d := ch.measureAt(w, availH, mode)
		length += h - was.h
		dependsH = dependsH || d
	}
	return length, dependsH
}

// basisLength computes the gap-excluded main length of a line containing flex-basis items
// so each item can grow or shrink from its basis to fit its content given cross cells across.
func (f flow) basisLength(cross int) (length int, dependsH bool) {
	f.cross, f.crossRoom = cross, cross
	defer func() { dependsH = dependsH || f.dependsH }()
	pooled := f.items()
	defer putItems(pooled)
	items := *pooled
	// Largest required free-space delta per unit flex factor.
	share, grow := math.Inf(-1), 0.0
	for i := range items {
		it := &items[i]
		mode := f.itemMode(it.node)
		main := it.node.axis(f.row, mode)
		content, ok := exact(main.size, f.main)
		if !ok {
			var m measurement
			if f.row {
				m = it.node.measureContent(max(0, f.main-it.margins()), max(0, cross-it.crossMargins()), 0)
				content = float64(m.w)
			} else {
				_, m = f.columnItemSize(it.node, mode)
				content = float64(m.h)
			}
			dependsH = dependsH || m.dependsH
		}
		dependsH = dependsH || !f.row && (main.isRelative() || isRelative(it.node.look.box.basis))
		need := 0.0
		switch diff := within(content, it.minMain, it.maxMain) - it.base; {
		case diff > 0 && it.grow >= 1:
			need = diff / it.grow
		case diff > 0:
			need = diff * it.grow
		case diff < 0 && it.shrink == 0:
			need = math.Inf(-1)
		case diff < 0:
			need = diff / (it.shrink * it.base)
		}
		share = max(share, need)
		grow += it.grow
	}
	if share > 0 && grow < 1 {
		share /= grow
	}
	round := rounder{unit: 1}
	for i := range items {
		it := &items[i]
		main := it.base
		if share > 0 {
			main += it.grow * share
		} else if it.shrink > 0 {
			main += it.shrink * it.base * share
		}
		length += round.take(within(main, it.minMain, it.maxMain)) + it.margins()
	}
	// When total flex factors are below 1, items may not shrink to the computed length; fall back to hypothetical sizes.
	f.resolveLengths(items, length+(len(items)-1)*f.mainGap)
	laid := 0
	for i := range items {
		laid += items[i].main + items[i].margins()
	}
	if laid > length {
		length = 0
		round = rounder{unit: 1}
		for i := range items {
			length += round.take(items[i].hyp) + items[i].margins()
		}
	}
	return length, dependsH
}

// flexedHeight returns the total height of a row container after flexing its lines to width cells.
func (f *flow) flexedHeight(width int) (h int, dependsH bool, widths widthRange) {
	items := f.items()
	defer putItems(items)
	dependsH = f.dependsH
	h = -f.crossGap
	widths = anyWidth
	for rest := *items; len(rest) > 0; {
		var line []flexItem
		line, rest = f.nextLine(rest, width)
		lineCross := 0
		for i := range line {
			it := &line[i]
			availW, availH := max(0, f.main-it.margins()), max(0, f.cross-it.crossMargins())
			itemH, d, r := it.heightWhenFlexed(availW, availH, f.itemMode(it.node))
			lineCross = max(lineCross, itemH+it.crossMargins())
			dependsH = dependsH || d
			widths = widths.intersect(r.shift(it.margins()))
		}
		h += lineCross + f.crossGap
	}
	if !widths.has(f.main) {
		widths = onlyWidth(f.main)
	}
	return h, dependsH, widths
}
