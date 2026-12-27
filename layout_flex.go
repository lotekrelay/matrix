package matrix

import (
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

func (r *reconciler) computeLayout(root *HostNode, width, height int) {
	if root == nil || width <= 0 || height <= 0 {
		return
	}
	lp := layoutPass{gen: layoutGen.Add(1), pending: root.pendingOnLayout[:0]}
	root.pendingOnLayout = nil
	viewport := Rect{X: 0, Y: 0, W: width, H: height}
	layoutNode(root, 0, 0, root.style.clampW(width, width), root.style.clampH(height, height), viewport, &lp)
	if len(lp.pending) > 0 {
		r.RunWithUrgentLane(func() {
			for i, n := range lp.pending {
				lp.pending[i] = nil
				n.fireLayoutObservers()
			}
		})
	}
	root.pendingOnLayout = lp.pending[:0]
}

var layoutGen atomic.Uint64

type layoutPass struct {
	gen     uint64
	pending []*HostNode
}

func (lp *layoutPass) notify(n *HostNode) {
	if lp != nil && n.hasLayoutListeners() && n.layoutGen != lp.gen {
		n.layoutGen = lp.gen
		lp.pending = append(lp.pending, n)
	}
}

func layoutNode(n *HostNode, x, y, availW, availH int, parentClip Rect, lp *layoutPass) {
	x += n.style.TranslateX
	y += n.style.TranslateY
	if !n.dirty &&
		n.lastAvailW == availW && n.lastAvailH == availH &&
		n.lastX == x && n.lastY == y &&
		n.rect.X-n.stickyOffX == x && n.rect.Y-n.stickyOffY == y &&
		n.lastClip == parentClip &&
		n.lastScrollX == n.scrollX && n.lastScrollY == n.scrollY {
		return
	}

	w := max(0, availW)
	h := max(0, availH)

	n.rect = Rect{X: x, Y: y, W: w, H: h}
	n.clipRect = n.rect.Intersect(parentClip)
	n.paintPending = true
	unshiftStickyChildren(n, lp)

	border := n.style.borderInsetsAt(w, h)
	pad := n.style.Padding
	// Insets wider than the box leave an empty content box at its far edge
	// rather than outside it.
	innerX := x + min(border.Left+pad.Left, w)
	innerY := y + min(border.Top+pad.Top, h)
	innerW := max(0, w-border.Horizontal()-pad.Horizontal())
	innerH := max(0, h-border.Vertical()-pad.Vertical())
	n.contentRect = Rect{X: innerX, Y: innerY, W: innerW, H: innerH}

	isScrollport := clipsChildren(n)
	childClip := parentClip
	if isScrollport {
		childClip = n.contentRect.Intersect(parentClip)
	}

	if n.wasScrollport && !isScrollport {
		resetStickyOffsets(n, lp)
	}
	n.wasScrollport = isScrollport

	if n.kind == kindBox && len(n.children) > 0 {
		if n.style.Display == DisplayGrid {
			layoutGridChildren(n, childClip, lp)
		} else {
			layoutChildren(n, childClip, lp)
		}
		if isScrollport {
			addDescendantOverflow(n)
			applyStickyOffsets(n, lp)
		}
	} else {
		n.contentW = innerW
		n.contentH = innerH
	}

	updateChildOverflow(n)

	n.dirty = false
	n.lastAvailW = availW
	n.lastAvailH = availH
	n.lastX = x
	n.lastY = y
	n.lastClip = parentClip
	n.lastScrollX = n.scrollX
	n.lastScrollY = n.scrollY

	lp.notify(n)
}

// addDescendantOverflow grows a scrollport's content size to cover in-flow
// descendants that overflow its children, so they can be scrolled into view.
func addDescendantOverflow(n *HostNode) {
	originX := n.contentRect.X - n.scrollX
	originY := n.contentRect.Y - n.scrollY
	for _, ch := range n.children {
		if ch.style.Position == PositionAbsolute || !ch.childOverflow {
			continue
		}
		ext := flowExtent(ch, 0, 0)
		n.contentW = max(n.contentW, ext.Right()-originX)
		n.contentH = max(n.contentH, ext.Bottom()-originY)
	}
}

// flowExtent bounds n and the in-flow descendants it does not clip, at their
// positions before sticky offsets.
func flowExtent(n *HostNode, offX, offY int) Rect {
	offX, offY = offX+n.stickyOffX, offY+n.stickyOffY
	r := n.rect
	r.X -= offX
	r.Y -= offY
	if !n.childOverflow || clipsChildren(n) {
		return r
	}
	for _, ch := range n.children {
		if ch.style.Position != PositionAbsolute {
			r = r.Union(flowExtent(ch, offX, offY))
		}
	}
	return r
}

// boxAxis is what a style says about the width or the height of its box.
type boxAxis struct {
	size, min, max Dimension
	m0, m1         int // Margins before and after the box.
	start, end     OptInt
}

func (s *Style) axis(horizontal bool) boxAxis {
	if horizontal {
		return boxAxis{s.Width, s.MinWidth, s.MaxWidth, s.Margin.Left, s.Margin.Right, s.Left, s.Right}
	}
	return boxAxis{s.Height, s.MinHeight, s.MaxHeight, s.Margin.Top, s.Margin.Bottom, s.Top, s.Bottom}
}

func (a *boxAxis) margins() int { return a.m0 + a.m1 }

func (a *boxAxis) dependsOnParent() bool {
	return a.size.dependsOnParent() || a.min.dependsOnParent() || a.max.dependsOnParent()
}

// indefinite is a without the percentages, for a parent whose size is not known.
func (a boxAxis) indefinite() boxAxis {
	a.size, a.min, a.max = a.size.indefiniteAuto(), a.min.indefiniteAuto(), a.max.indefiniteAuto()
	return a
}

// bounds is the range the size is kept in. The minimum wins over the maximum, and both over the bounds of
// a clamp() around [Auto].
func (a *boxAxis) bounds(avail int) (lo, hi float64) {
	lo, hi = a.size.autoBounds(avail)
	least, _ := a.min.exact(avail)
	most, ok := a.max.exact(avail)
	if !ok {
		most = math.Inf(1)
	}
	return clamp(lo, least, most), clamp(hi, least, most)
}

func (a *boxAxis) clamp(v, avail int) int {
	lo, hi := a.bounds(avail)
	return wholeCells(clamp(float64(v), lo, hi))
}

func (s *Style) clampW(v, avail int) int {
	a := s.axis(true)
	return a.clamp(v, avail)
}

func (s *Style) clampH(v, avail int) int {
	a := s.axis(false)
	return a.clamp(v, avail)
}

// clampIndefiniteW is clampW for a parent whose width is not known.
func (s *Style) clampIndefiniteW(v int) int {
	a := s.axis(true).indefinite()
	return a.clamp(v, 0)
}

// flexFlow is a flex container with the room it has along and across its main axis.
type flexFlow struct {
	parent                *HostNode
	row, wrap             bool
	mainAvail, crossAvail int
	mainGap, crossGap     int
	mode                  measureMode // How its content is measured: as usual or for its least height.
}

func newFlexFlow(n *HostNode, w, h int, mode measureMode) flexFlow {
	s := &n.style
	f := flexFlow{parent: n, mode: mode, row: s.FlexDirection.IsRow(), wrap: s.FlexWrap == Wrap,
		mainAvail: h, crossAvail: w, mainGap: s.effectiveRowGap(), crossGap: s.effectiveColGap()}
	if f.row {
		f.mainAvail, f.crossAvail, f.mainGap, f.crossGap = w, h, f.crossGap, f.mainGap
	}
	return f
}

// flexItem holds its main sizes unrounded: the items of a line are rounded together, so that percentages
// which add up to the whole line fill it.
type flexItem struct {
	node      *HostNode
	flexBase  float64
	hypMain   float64
	target    float64
	violation float64
	minMain   float64
	maxMain   float64
	mainSize  int
	crossSize int
	frozen    bool
	grow      float64
	shrink    float64
	marginM0  int
	marginM1  int
	marginC0  int
	marginC1  int
	fixedCros bool
}

func (it *flexItem) marginM() int { return it.marginM0 + it.marginM1 }
func (it *flexItem) marginC() int { return it.marginC0 + it.marginC1 }

func isStretched(parent, ch *HostNode) bool {
	align := ch.style.AlignSelf.OrDefault(parent.style.AlignItems.OrDefault(AlignStretch))
	return align == AlignStretch
}

// itemMode is how to measure ch as part of the container. A column's items that do not shrink are never
// less than their usual size.
func (f *flexFlow) itemMode(ch *HostNode) measureMode {
	if !f.row && ch.style.effectiveShrink() == 0 {
		return 0
	}
	return f.mode
}

func (f *flexFlow) item(ch *HostNode) flexItem {
	s := &ch.style
	mode := f.itemMode(ch)
	main, cross := ch.axis(f.row, mode), s.axis(!f.row)
	it := flexItem{
		node: ch, grow: s.FlexGrow, shrink: s.effectiveShrink(),
		marginM0: main.m0, marginM1: main.m1, marginC0: cross.m0, marginC1: cross.m1,
	}
	it.minMain, it.maxMain = main.bounds(f.mainAvail)
	basis, hasBasis := s.FlexBasis.exact(f.mainAvail)
	if hasBasis {
		it.flexBase = basis
	} else if size, ok := main.size.exact(f.mainAvail); ok {
		it.flexBase = size
	} else if f.row {
		w, _, _ := measureContent(ch, max(0, f.mainAvail-it.marginM()), max(0, f.crossAvail-it.marginC()), 0)
		it.flexBase = float64(w)
	} else {
		_, h, _ := f.columnItemSize(ch, mode)
		it.flexBase = float64(h)
	}
	// A column item without a basis is at least as high as its automatic minimum, which counts only once
	// the item shrinks.
	if f.row || hasBasis {
		it.minMain = f.itemMin(ch)
	}
	it.hypMain = clamp(it.flexBase, it.minMain, it.maxMain)
	return it
}

// itemMin is the least room an item takes along the main axis: its minimum size when set (including explicit
// Cells(0) to opt out of automatic sizing), otherwise its automatic minimum (CSS min-width and min-height:
// auto), so shrinking neither breaks a word in two nor cuts off lines. Clipping items keep no automatic minimum.
func (f *flexFlow) itemMin(ch *HostNode) float64 {
	main := ch.axis(f.row, f.itemMode(ch))
	lo, hi := main.bounds(f.mainAvail)
	if _, ok := main.min.exact(f.mainAvail); ok || ch.style.Overflow != OverflowVisible {
		return lo
	}
	if size, ok := main.size.exact(f.mainAvail); ok {
		hi = min(hi, size)
	}
	if hi <= lo {
		return lo
	}
	if f.row {
		return clamp(float64(minContentWidth(ch)), lo, hi)
	}
	_, h, _ := f.columnItemSize(ch, leastHeight|anyHeight)
	return clamp(float64(h), lo, hi)
}

// minContentWidth is the narrowest border-box width at which n's text needs no
// break inside a word. Text that clips or truncates rather than wrapping, and
// boxes that clip their content, set no minimum beyond their insets.
func minContentWidth(n *HostNode) int {
	s := &n.style
	border := s.borderInsets()
	w := border.Horizontal() + s.Padding.Horizontal()
	switch n.kind {
	case kindText:
		if s.TextWrap == WrapWord || s.TextWrap == WrapChar {
			text, chars := n.displayText(), s.TextWrap == WrapChar
			if !n.minWordKnown || n.minWordChars != chars || n.minWordText != text {
				n.minWordText, n.minWordChars, n.minWordKnown = text, chars, true
				n.minWordWidth = widestUnbreakable(text, chars)
			}
			w += n.minWordWidth
		}
	case kindBox:
		if s.Overflow != OverflowVisible {
			break
		}
		if s.Display == DisplayGrid {
			w += gridMinContentWidth(n)
			break
		}
		row := s.FlexDirection.IsRow() && s.FlexWrap != Wrap
		sum, count := 0, 0
		for _, ch := range n.children {
			if ch.style.Position == PositionAbsolute {
				continue
			}
			c := minContentContribution(ch)
			if row {
				sum += c
				count++
			} else {
				sum = max(sum, c)
			}
		}
		if count > 1 {
			sum += (count - 1) * s.effectiveColGap()
		}
		w += sum
	}
	return w
}

// minContentContribution is the room ch needs inside its parent at min-content:
// a fixed width as given, otherwise its min-content width, plus margins.
func minContentContribution(ch *HostNode) int {
	w := 0
	if fw, ok := ch.style.Width.isFixedCells(); ok {
		w = fw
	} else {
		w = minContentWidth(ch)
	}
	return ch.style.clampIndefiniteW(w) + ch.style.Margin.Horizontal()
}

// widestUnbreakable is the widest unbreakable segment (or, for character
// wrapping, the widest grapheme) in text, matching WrapText's UAX #14 breaks.
func widestUnbreakable(text string, chars bool) int {
	widest, run := 0, 0
	var scan breakScan
	for state := -1; text != ""; {
		var tok textTok
		tok, text, state = nextTok(text, state)
		if scan.next(tok.r, tok.space) || tok.space || chars {
			run = 0
		}
		if chars || !tok.space {
			run += tok.w
		}
		widest = max(widest, run)
	}
	return widest
}

// columnItemSize is the width of a column's item and the height of its content at that width.
func (f *flexFlow) columnItemSize(ch *HostNode, mode measureMode) (w, h int, dependsH bool) {
	m := &ch.style.Margin
	return fitWidth(ch, f.crossAvail, max(0, f.crossAvail-m.Horizontal()), max(0, f.mainAvail-m.Vertical()), !f.wrap && isStretched(f.parent, ch), mode)
}

// fitWidth is the width of n in a box parentW wide, availW of it for n, and the height of its content at
// that width. Without a width of its own n takes that of its content, or fills availW.
func fitWidth(n *HostNode, parentW, availW, availH int, fill bool, mode measureMode) (w, h int, dependsH bool) {
	w, ok := n.style.Width.Resolve(parentW)
	if !ok && fill {
		w, ok = availW, true
	}
	if !ok {
		w, h, dependsH = measureContent(n, availW, availH, mode)
	}
	if w = n.style.clampW(w, parentW); ok || w > availW {
		_, h, dependsH, _ = cachedMeasure(n, w, availH, mode|exactWidth)
	}
	return w, h, dependsH
}

// resolveLengths sizes the items of a line for avail cells, with those of the gaps between them.
func (f *flexFlow) resolveLengths(items []flexItem, avail int) {
	outer := (len(items) - 1) * f.mainGap
	sumHyp := 0.0
	for i := range items {
		outer += items[i].marginM()
		sumHyp += items[i].hypMain
	}
	rounder := trackRounder{unit: 1}
	free := float64(avail-outer) - sumHyp
	if free == 0 || (free < 0 && f.parent.style.Overflow == OverflowScroll) {
		for i := range items {
			items[i].mainSize = rounder.take(items[i].hypMain)
		}
		return
	}
	growing := free > 0

	initialFree := float64(avail - outer)
	for i := range items {
		it := &items[i]
		factor := it.shrink
		if growing {
			factor = it.grow
		} else if !f.row && factor > 0 {
			it.minMain = f.itemMin(it.node)
		}
		it.frozen = factor <= 0 || (growing && it.flexBase > it.hypMain) || (!growing && it.flexBase < it.hypMain)
		if it.frozen {
			it.target = it.hypMain
		} else {
			it.target = it.flexBase
		}
		initialFree -= it.target
	}

	const eps = 1e-9
	for range len(items) + 1 {
		remaining := float64(avail - outer)
		sumFactor, sumScaled := 0.0, 0.0
		unfrozen := 0
		for i := range items {
			it := &items[i]
			if it.frozen {
				remaining -= it.target
				continue
			}
			unfrozen++
			remaining -= it.flexBase
			if growing {
				sumFactor += it.grow
			} else {
				sumFactor += it.shrink
				sumScaled += it.shrink * it.flexBase
			}
		}
		if unfrozen == 0 {
			break
		}
		if sumFactor < 1 {
			if v := initialFree * sumFactor; math.Abs(v) < math.Abs(remaining) {
				remaining = v
			}
		}
		totalViolation := 0.0
		for i := range items {
			it := &items[i]
			if it.frozen {
				continue
			}
			t := it.flexBase
			switch {
			case growing:
				t += remaining * it.grow / sumFactor
			case sumScaled > 0:
				t += remaining * it.shrink * it.flexBase / sumScaled
			}
			c := clamp(t, it.minMain, it.maxMain)
			it.target = c
			it.violation = c - t
			totalViolation += c - t
		}
		for i := range items {
			it := &items[i]
			if it.frozen {
				continue
			}
			switch {
			case math.Abs(totalViolation) <= eps:
				it.frozen = true
			case totalViolation > 0 && it.violation > eps:
				it.frozen = true
			case totalViolation < 0 && it.violation < -eps:
				it.frozen = true
			}
		}
	}

	for i := range items {
		items[i].mainSize = rounder.take(items[i].target)
	}
}

func alignOffset(align AlignItems, container, item, m0, m1 int) int {
	switch align {
	case AlignCenter:
		return m0 + (container-item-m0-m1)/2
	case AlignEnd:
		return container - item - m1
	default:
		return m0
	}
}

// exceeds reports whether size is more than avail once rounded.
func exceeds(size float64, avail int) bool {
	return math.Round(size+1e-9) > float64(avail)
}

// nextLine sizes the items that go on the next line, avail cells long, and returns them and the rest.
func (f *flexFlow) nextLine(items []flexItem, avail int) (line, rest []flexItem) {
	end := len(items)
	if f.wrap && avail > 0 {
		size := 0.0
		for i := range items {
			if size += items[i].hypMain + float64(items[i].marginM()); i > 0 && exceeds(size, avail) {
				end = i
				break
			}
			size += float64(f.mainGap)
		}
	}
	f.resolveLengths(items[:end], avail)
	return items[:end], items[end:]
}

var flexItemPool = sync.Pool{New: func() any { return new([]flexItem) }}

// items returns the in-flow children in a pooled slice for putFlexItems.
func (f *flexFlow) items() *[]flexItem {
	items := flexItemPool.Get().(*[]flexItem)
	for _, ch := range f.parent.children {
		if ch.style.Position != PositionAbsolute {
			*items = append(*items, f.item(ch))
		}
	}
	return items
}

func putFlexItems(items *[]flexItem) {
	clear(*items)
	*items = (*items)[:0]
	flexItemPool.Put(items)
}

func justifyOffset(j JustifyContent, rem, k, count int) int {
	switch j {
	case JustifyCenter:
		return rem / 2
	case JustifyEnd:
		return rem
	case JustifySpaceBetween:
		if count > 1 {
			return rem * k / (count - 1)
		}
	case JustifySpaceAround:
		return rem * (2*k + 1) / (2 * count)
	case JustifySpaceEvenly:
		return rem * (k + 1) / (count + 1)
	}
	return 0
}

func layoutChildren(parent *HostNode, childClip Rect, lp *layoutPass) {
	f := newFlexFlow(parent, parent.contentRect.W, parent.contentRect.H, 0)
	items := f.items()
	defer putFlexItems(items)

	isRev := parent.style.FlexDirection.IsReverse()
	justify := parent.style.JustifyContent
	if isRev {
		switch justify {
		case JustifyStart:
			justify = JustifyEnd
		case JustifyEnd:
			justify = JustifyStart
		}
	}

	contentMain, contentCross, crossCursor := 0, 0, 0
	for rest := *items; len(rest) > 0; {
		var line []flexItem
		line, rest = f.nextLine(rest, f.mainAvail)
		single := len(line) == len(*items)

		sumMain := (len(line) - 1) * f.mainGap
		lineCross := 0
		for i := range line {
			it := &line[i]
			sumMain += it.mainSize + it.marginM()
			cross := it.node.style.axis(!f.row)
			availC := max(0, f.crossAvail-it.marginC())
			it.crossSize, it.fixedCros = cross.size.Resolve(f.crossAvail)
			switch {
			case it.fixedCros:
			case single && isStretched(parent, it.node):
				it.crossSize, it.fixedCros = availC, true
			case f.row:
				it.crossSize, _, _ = flexedItemSize(it, max(0, f.mainAvail-it.marginM()), availC, 0)
			default:
				it.crossSize, _ = measureIntrinsic(it.node, availC, it.mainSize)
			}
			it.crossSize = cross.clamp(it.crossSize, f.crossAvail)
			lineCross = max(lineCross, it.crossSize+it.marginC())
		}
		contentMain = max(contentMain, sumMain)
		contentCross = max(contentCross, crossCursor+lineCross)
		if single {
			// A single line is as tall as its container, even when an item
			// overflows it; the overflow still counts toward the content size.
			lineCross = f.crossAvail
			contentCross = max(contentCross, lineCross)
		}

		mainCursor, rem := 0, f.mainAvail-sumMain
		if rem < 0 {
			// Overflow goes past the end of the line, which is on the left or at the top in reverse, unless
			// it is to be scrolled into view: scrolling starts at the left and the top.
			if isRev && parent.style.Overflow != OverflowScroll {
				mainCursor = rem
			}
			rem = 0
		}
		for k := range line {
			it := &line[k]
			if isRev {
				it = &line[len(line)-1-k]
			}
			ch := it.node
			align := ch.style.AlignSelf.OrDefault(parent.style.AlignItems.OrDefault(AlignStretch))
			if align == AlignStretch && !it.fixedCros {
				cross := ch.style.axis(!f.row)
				it.crossSize = cross.clamp(max(0, lineCross-it.marginC()), f.crossAvail)
			}
			r := Rect{
				X: mainCursor + justifyOffset(justify, rem, k, len(line)) + it.marginM0,
				Y: crossCursor + alignOffset(align, lineCross, it.crossSize, it.marginC0, it.marginC1),
				W: it.mainSize, H: it.crossSize,
			}
			if !f.row {
				r = Rect{X: r.Y, Y: r.X, W: r.H, H: r.W}
			}
			layoutNode(ch, parent.contentRect.X+r.X-parent.scrollX, parent.contentRect.Y+r.Y-parent.scrollY, r.W, r.H, childClip, lp)

			mainCursor += it.marginM() + it.mainSize + f.mainGap
		}
		crossCursor += lineCross + f.crossGap
	}

	parent.contentW, parent.contentH = contentMain, contentCross
	if !f.row {
		parent.contentW, parent.contentH = contentCross, contentMain
	}
	if len(*items) < len(parent.children) {
		layoutAbsoluteChildren(parent, childClip, lp)
	}
}

// absoluteSize is the size a gives an absolute child of a box size cells long: its own, or the one between
// its two offsets.
func (a *boxAxis) absoluteSize(size int) (int, bool) {
	if v, ok := a.size.Resolve(size); ok {
		return a.clamp(v, size), true
	}
	if a.start.Set && a.end.Set {
		return a.clamp(max(0, size-a.start.Val-a.end.Val-a.margins()), size), true
	}
	return 0, false
}

// absoluteOffset is where a puts an absolute child size cells long in a box boxSize cells long.
func (a *boxAxis) absoluteOffset(size, boxSize int) int {
	if !a.start.Set && a.end.Set {
		return boxSize - size - a.end.Val - a.m1
	}
	return a.start.or(0) + a.m0
}

func layoutAbsoluteChildren(parent *HostNode, childClip Rect, lp *layoutPass) {
	box := parent.rect
	for _, abs := range parent.children {
		if abs.style.Position != PositionAbsolute {
			continue
		}
		ax, ay := abs.style.axis(true), abs.style.axis(false)
		w, hasW := ax.absoluteSize(box.W)
		h, hasH := ay.absoluteSize(box.H)
		if !hasW || !hasH {
			availW := max(0, box.W-ax.margins())
			if hasW {
				availW = w
			}
			var content int
			w, content, _ = fitWidth(abs, box.W, availW, max(0, box.H-ay.margins()), hasW, 0)
			if !hasH {
				h = ay.clamp(content, box.H)
			}
		}
		layoutNode(abs, box.X+ax.absoluteOffset(w, box.W), box.Y+ay.absoluteOffset(h, box.H), w, h, childClip, lp)
	}
}

func measureIntrinsic(n *HostNode, maxW, maxH int) (int, int) {
	w, h, _ := measure(n, maxW, maxH, 0)
	return w, h
}

// measureMode says what a measurement is to find out. Without a flag that is the size n likes to have in
// maxW by maxH cells.
type measureMode uint8

const (
	exactWidth  measureMode = 1 << iota // maxW is the width of n.
	leastHeight                         // Boxes that clip their content and have no height of their own count as empty.
	anyHeight                           // The height n's own style gives it does not count.
)

func measure(n *HostNode, maxW, maxH int, mode measureMode) (int, int, bool) {
	w, h, d, _ := measureR(n, maxW, maxH, mode)
	return w, h, d
}

func measureR(n *HostNode, maxW, maxH int, mode measureMode) (int, int, bool, widthRange) {
	w, h, d, r := cachedMeasure(n, maxW, maxH, mode)
	return n.style.clampW(w, maxW), n.clampMeasured(h, maxH, mode), d, r
}

func measureContent(n *HostNode, maxW, maxH int, mode measureMode) (int, int, bool) {
	w, h, d, _ := cachedMeasure(n, maxW, maxH, mode)
	return w, h, d
}

func measureAtWidth(n *HostNode, w, maxH int, mode measureMode) (int, int, bool) {
	_, h, d, _ := cachedMeasure(n, w, maxH, mode|exactWidth)
	return w, n.clampMeasured(h, maxH, mode), d
}

func (n *HostNode) clampMeasured(h, maxH int, mode measureMode) int {
	if mode == 0 {
		return n.style.clampH(h, maxH)
	}
	vertical := n.axis(false, mode)
	return vertical.clamp(h, maxH)
}

// axis is that of the style as measurements in mode see it.
func (n *HostNode) axis(horizontal bool, mode measureMode) boxAxis {
	a := n.style.axis(horizontal)
	switch {
	case horizontal || mode == 0:
	case mode&anyHeight != 0:
		a.size = Auto()
	case mode&leastHeight != 0 && n.collapses():
		lo, hi := a.size.indefiniteAuto().autoBounds(0)
		insets := n.style.borderInsets().Vertical() + n.style.Padding.Vertical()
		a.size = Cells(wholeCells(clamp(float64(insets), lo, hi)))
	}
	return a
}

// collapses reports whether n is a box that clips its content and has no height of its own.
func (n *HostNode) collapses() bool {
	if n.kind != kindBox || n.style.Overflow == OverflowVisible {
		return false
	}
	_, fixed := n.style.Height.indefiniteAuto().isFixedCells()
	return !fixed
}

// canCollapse reports whether the least height of n may be less than its usual one, because a box in it
// that counts for its height collapses.
func (n *HostNode) canCollapse() bool {
	if n.kind != kindBox || n.style.Overflow != OverflowVisible {
		return n.collapses()
	}
	n.validateMeasures()
	if n.collapse == collapseUnknown {
		n.collapse = collapseNever
		column := n.style.Display == DisplayFlex && !n.style.FlexDirection.IsRow()
		for _, ch := range n.children {
			if ch.style.Position != PositionAbsolute && !(column && ch.style.effectiveShrink() == 0) && ch.canCollapse() {
				n.collapse = collapsePossible
				break
			}
		}
	}
	return n.collapse == collapsePossible
}

type widthRange struct{ lo, hi int }

var anyWidth = widthRange{math.MinInt, math.MaxInt}

func onlyWidth(w int) widthRange { return widthRange{w, w} }

func (r widthRange) intersect(o widthRange) widthRange {
	return widthRange{max(r.lo, o.lo), min(r.hi, o.hi)}
}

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

// validateMeasures drops the measurements of n if it has changed since.
func (n *HostNode) validateMeasures() {
	if !n.intrinsicValid {
		n.measureN, n.measureNext, n.collapse = 0, 0, collapseUnknown
		n.measureSpill = n.measureSpill[:0]
		n.intrinsicValid = true
	}
}

func cachedMeasure(n *HostNode, maxW, maxH int, mode measureMode) (int, int, bool, widthRange) {
	n.validateMeasures()
	if mode&leastHeight != 0 && !n.canCollapse() {
		mode &^= leastHeight
	}
	if mode&anyHeight != 0 && n.style.Height.IsAuto() {
		mode &^= anyHeight
	}
	for i := range n.measureN {
		if e := &n.measureCache[i]; e.matches(maxW, maxH, mode) {
			return int(e.w), int(e.h), e.dependsH, e.widths()
		}
	}
	for i := range n.measureSpill {
		if e := &n.measureSpill[i]; e.matches(maxW, maxH, mode) {
			return int(e.w), int(e.h), e.dependsH, e.widths()
		}
	}
	w, h, dependsH, rng := computeMeasure(n, maxW, maxH, mode)
	entry, ok := newMeasureEntry(maxW, maxH, w, h, mode, dependsH, rng)
	if !ok {
		return w, h, dependsH, onlyWidth(maxW)
	}
	slot := n.measureN
	if slot < measureCacheSize {
		n.measureN++
	} else {
		slot = n.measureNext
		n.measureNext = (n.measureNext + 1) % measureCacheSize
		if gen := layoutGen.Load(); n.measureSpillGen != gen {
			n.measureSpillGen = gen
			n.measureSpill = n.measureSpill[:0]
		}
		n.measureSpill = append(n.measureSpill, n.measureCache[slot])
	}
	n.measureCache[slot] = entry
	return w, h, dependsH, entry.widths()
}

func newMeasureEntry(maxW, maxH, w, h int, mode measureMode, dependsH bool, rng widthRange) (measureEntry, bool) {
	fits := func(v int) bool { return v > math.MinInt32 && v < math.MaxInt32 }
	if !fits(maxW) || !fits(maxH) || !fits(w) || !fits(h) {
		return measureEntry{}, false
	}
	lo, hi := int32(math.MinInt32), int32(math.MaxInt32)
	if rng.lo != math.MinInt {
		lo = int32(min(max(rng.lo, math.MinInt32+1), maxW))
	}
	if rng.hi != math.MaxInt {
		hi = int32(max(min(rng.hi, math.MaxInt32-1), maxW))
	}
	return measureEntry{lo: lo, hi: hi, maxH: int32(maxH), w: int32(w), h: int32(h), mode: mode, dependsH: dependsH}, true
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

func (e *measureEntry) matches(maxW, maxH int, mode measureMode) bool {
	return e.mode == mode && int(e.lo) <= maxW && maxW <= int(e.hi) &&
		maxW > math.MinInt32 && maxW < math.MaxInt32 && (!e.dependsH || int(e.maxH) == maxH)
}

func computeMeasure(n *HostNode, maxW, maxH int, mode measureMode) (int, int, bool, widthRange) {
	s := &n.style
	vertical := n.axis(false, mode)
	if mode&leastHeight != 0 && n.collapses() {
		w, _, dependsH, rng := cachedMeasure(n, maxW, maxH, mode&^leastHeight)
		h, _ := vertical.size.Resolve(maxH)
		return w, vertical.clamp(h, maxH), dependsH || vertical.dependsOnParent(), rng
	}
	exactW := mode&exactWidth != 0
	border := s.borderInsets()
	if mode&anyHeight != 0 && s.Morph {
		w, fixed := s.Width.isFixedCells()
		border = s.morphEdges(w, fixed, 0, false)
	}
	extraW := border.Horizontal() + s.Padding.Horizontal()
	extraH := border.Vertical() + s.Padding.Vertical()

	hasW := exactW
	boundW := maxW
	rng := onlyWidth(maxW)
	if !exactW {
		if rw, ok := s.Width.Resolve(maxW); ok {
			boundW = s.clampW(rw, maxW)
			hasW = true
			if _, fixed := s.Width.isFixedCells(); fixed && !s.MinWidth.dependsOnParent() && !s.MaxWidth.dependsOnParent() {
				rng = anyWidth
			}
		} else {
			boundW = s.clampW(maxW, maxW)
		}
	}
	boundH, hasH := vertical.size.Resolve(maxH)
	if !hasH {
		boundH = maxH
	}
	boundH = vertical.clamp(boundH, maxH)
	dependsH := vertical.dependsOnParent()
	if hasW && hasH {
		return boundW, boundH, dependsH, rng
	}
	innerDependsH := !hasH || dependsH
	innerMaxW := max(0, boundW-extraW)
	innerMaxH := max(0, boundH-extraH)

	cr := onlyWidth(innerMaxW)
	var w, h int
	switch n.kind {
	case kindText:
		if exactW && innerMaxW <= 0 {
			// No column is left to paint into: wrapping at width 1 would only
			// add blank rows.
			w, h = extraW, 1+extraH
			break
		}
		availTextW := max(1, innerMaxW)
		if len(n.spans) > 0 {
			if n.singleLineSpans {
				w, h, cr = n.spanWidth+extraW, 1+extraH, anyWidth
				if s.TextWrap == WrapTruncate {
					if n.spanWidth <= availTextW {
						cr = widthRange{n.spanWidth, math.MaxInt}
					} else {
						w, cr = availTextW+extraW, onlyWidth(innerMaxW)
					}
				}
				break
			}
			lines := wrapSpans(n.spans, s.Direction, availTextW, s.TextWrap, true)
			maxLineW := 0
			for _, ln := range lines {
				if ln.width > maxLineW {
					maxLineW = ln.width
				}
			}
			w = maxLineW + extraW
			h = max(1, len(lines)) + extraH
			if s.TextWrap == WrapNone {
				cr = anyWidth
			}
			break
		}
		text := n.displayText()
		if !strings.ContainsRune(text, '\n') {
			tw := StringWidth(text)
			if s.TextWrap == WrapNone || s.TextWrap == WrapTruncate || tw <= availTextW {
				switch {
				case s.TextWrap == WrapNone:
					cr = anyWidth
				case tw <= availTextW:
					cr = widthRange{tw, math.MaxInt}
				default:
					tw = availTextW
				}
				w = tw + extraW
				h = 1 + extraH
				break
			}
		}
		lines := WrapText(text, availTextW, s.TextWrap)
		maxLineW := 0
		for _, line := range lines {
			if lw := StringWidth(line); lw > maxLineW {
				maxLineW = lw
			}
		}
		w = maxLineW + extraW
		h = max(1, len(lines)) + extraH
		if s.TextWrap == WrapNone {
			cr = anyWidth
		} else if rawW := widestLine(text); rawW <= availTextW {
			cr = widthRange{rawW, math.MaxInt}
		}

	case kindPixels:
		w = extraW
		h = extraH
		cr = anyWidth

	case kindBox:
		var cw, ch int
		var contentDependsH bool
		if s.Display == DisplayGrid {
			cw, ch, contentDependsH = measureGridIntrinsic(n, innerMaxW, innerMaxH, hasW, hasH, mode&leastHeight)
		} else {
			var stash sizeStash
			stash.percentsAsAuto(n, !hasW, !hasH)
			cw, ch, contentDependsH, cr = measureFlexContent(n, innerMaxW, innerMaxH, extraW, hasW, mode&leastHeight)
			stash.restore()
		}
		w = cw + extraW
		h = ch + extraH
		dependsH = dependsH || (contentDependsH && innerDependsH)
	}

	if hasW {
		w = boundW
	} else if s.Width.IsAuto() && s.MinWidth.IsAuto() && s.MaxWidth.IsAuto() && maxW >= extraW {
		rng = cr.shift(extraW).intersect(widthRange{extraW, math.MaxInt})
	}
	if hasH {
		h = boundH
	}
	return w, h, dependsH, rng
}

type savedSizes struct {
	node                                  *HostNode
	width, minW, maxW, height, minH, maxH Dimension
	basis                                 Dimension
	cache                                 measureCacheState
}

// sizeStash holds the sizes and measure caches of nodes that are measured as if they had other sizes.
type sizeStash struct{ saved *[]savedSizes }

var sizeStashPool = sync.Pool{New: func() any { return new([]savedSizes) }}

// save keeps the sizes and measurements of n until restore and leaves it without measurements.
func (st *sizeStash) save(n *HostNode) {
	if st.saved == nil {
		st.saved = sizeStashPool.Get().(*[]savedSizes)
	}
	s := &n.style
	*st.saved = append(*st.saved, savedSizes{n, s.Width, s.MinWidth, s.MaxWidth, s.Height, s.MinHeight, s.MaxHeight, s.FlexBasis, n.measureCacheState})
	n.measureCacheState = measureCacheState{}
}

func (st *sizeStash) restore() {
	if st.saved == nil {
		return
	}
	for _, old := range slices.Backward(*st.saved) {
		s := &old.node.style
		s.Width, s.MinWidth, s.MaxWidth, s.Height, s.MinHeight, s.MaxHeight, s.FlexBasis = old.width, old.minW, old.maxW, old.height, old.minH, old.maxH, old.basis
		old.node.measureCacheState = old.cache
	}
	clear(*st.saved)
	*st.saved = (*st.saved)[:0]
	sizeStashPool.Put(st.saved)
	st.saved = nil
}

// percentsAsAuto makes the percentage sizes of n's children auto along each axis where n's own size is not
// yet definite. Layout later resolves them against n's final size; measuring them against the space merely
// available made the two passes disagree.
func (st *sizeStash) percentsAsAuto(n *HostNode, indefW, indefH bool) {
	if !indefW && !indefH {
		return
	}
	indefMain := indefH
	if n.style.FlexDirection.IsRow() {
		indefMain = indefW
	}
	for _, ch := range n.children {
		st.percentSizesAsAuto(ch, indefW, indefH, indefMain)
	}
}

func (st *sizeStash) percentSizesAsAuto(n *HostNode, w, h, basis bool) {
	saved := false
	replace := func(on bool, dims ...*Dimension) {
		for _, d := range dims {
			if !on || !d.dependsOnParent() {
				continue
			}
			if !saved {
				st.save(n)
				saved = true
			}
			*d = d.indefiniteAuto()
		}
	}
	s := &n.style
	replace(w, &s.Width, &s.MinWidth, &s.MaxWidth)
	replace(h, &s.Height, &s.MinHeight, &s.MaxHeight)
	replace(basis, &s.FlexBasis)
}

func widestLine(s string) int {
	widest := 0
	for {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			return max(widest, StringWidth(s))
		}
		widest = max(widest, StringWidth(s[:i]))
		s = s[i+1:]
	}
}

func measureFlexContent(n *HostNode, innerMaxW, innerMaxH, extraW int, definiteW bool, mode measureMode) (int, int, bool, widthRange) {
	f := newFlexFlow(n, innerMaxW, innerMaxH, mode)
	isRow, wrap := f.row, f.wrap

	cr := anyWidth
	if wrap {
		cr = onlyWidth(innerMaxW)
	}
	dependsH := false
	count := 0
	sumMain := 0
	sumHyp := 0.0
	maxCross := 0
	anyGrow := false
	anyFlexBase := false
	lineMain, lineHyp, lineCross, lineCount := 0, 0.0, 0, 0
	widestLineW, stackedCross := 0, 0
	for _, ch := range n.children {
		if ch.style.Position == PositionAbsolute {
			continue
		}
		mH := ch.style.Margin.Horizontal()
		mV := ch.style.Margin.Vertical()
		availW := max(0, innerMaxW-mH)
		availH := max(0, innerMaxH-mV)
		mode := f.itemMode(ch)
		if innerMaxW-mH < 0 {
			cr = onlyWidth(innerMaxW)
		}

		var cw, chH int
		var d bool
		var r widthRange
		if rw, ok := ch.style.Width.Resolve(innerMaxW); ok {
			cw, chH, d = measureAtWidth(ch, ch.style.clampW(rw, innerMaxW), availH, mode)
			if horizontal := ch.style.axis(true); horizontal.dependsOnParent() {
				cr = onlyWidth(innerMaxW)
			}
		} else if !isRow && definiteW && !wrap && isStretched(n, ch) {
			cw, chH, d = measureAtWidth(ch, ch.style.clampW(availW, innerMaxW), availH, mode)
		} else {
			cw, chH, d, r = measureR(ch, availW, availH, mode)
			cr = cr.intersect(r.shift(mH))
			if !isRow && (wrap || !isStretched(n, ch)) {
				if cw > availW {
					natH := chH
					var d2 bool
					_, chH, d2 = measureAtWidth(ch, cw, availH, mode)
					d = d || d2
					if chH != natH {
						cr = cr.side(innerMaxW, cw+mH)
					}
				} else {
					cr = cr.side(innerMaxW, cw+mH)
				}
			}
		}
		hyp := 0.0
		if isRow || wrap {
			it := f.item(ch)
			hyp = it.hypMain
			// Fractions of a cell depend on the other items.
			anyFlexBase = anyFlexBase || hyp != math.Trunc(hyp)
			// Layout never makes a row item narrower than its automatic minimum,
			// so measure it at that width when the space available is smaller.
			if floor := wholeCells(it.minMain); isRow && cw < floor {
				var d2 bool
				cw, chH, d2 = measureAtWidth(ch, floor, availH, mode)
				d = d || d2
				cr = onlyWidth(innerMaxW)
			}
		}
		if _, ok := ch.style.FlexBasis.exact(f.mainAvail); ok {
			anyFlexBase = true
			if ch.style.FlexBasis.dependsOnParent() {
				if isRow {
					cr = onlyWidth(innerMaxW)
				} else {
					d = true
				}
			}
		}
		dependsH = dependsH || d
		anyGrow = anyGrow || ch.style.FlexGrow > 0

		outerMain, outerCross, outerHyp := cw+mH, chH+mV, hyp+float64(mH)
		if !isRow {
			outerMain, outerCross, outerHyp = chH+mV, cw+mH, hyp+float64(mV)
		}
		if whole := wholeCells(outerHyp); wrap && (whole > outerMain || ch.style.FlexGrow <= 0) {
			outerMain = whole
		}
		count++
		sumMain += outerMain
		sumHyp += outerHyp
		maxCross = max(maxCross, outerCross)

		if wrap {
			if lineCount > 0 && exceeds(lineHyp+float64(f.mainGap)+outerHyp, f.mainAvail) {
				widestLineW = max(widestLineW, lineMain)
				stackedCross += lineCross + f.crossGap
				lineMain, lineHyp, lineCross, lineCount = 0, 0, 0, 0
			}
			if lineCount > 0 {
				lineMain += f.mainGap
				lineHyp += float64(f.mainGap)
			}
			lineMain += outerMain
			lineHyp += outerHyp
			lineCross = max(lineCross, outerCross)
			lineCount++
		}
	}
	if count == 0 {
		return 0, 0, false, anyWidth
	}
	if cr.lo > innerMaxW || cr.hi < innerMaxW {
		cr = onlyWidth(innerMaxW)
	}

	if wrap && !isRow {
		dependsH = true
	}
	if !isRow && !wrap {
		lineW := innerMaxW
		if !definiteW {
			lineW = max(0, n.style.clampIndefiniteW(maxCross+extraW)-extraW)
			d, varies := false, false
			if sumMain, d, varies = f.stretchColumnItems(lineW, sumMain); varies {
				cr = cr.side(innerMaxW, lineW)
			}
			dependsH = dependsH || d
		}
		if anyFlexBase {
			d := false
			sumMain, d = f.basisMain(lineW)
			dependsH = dependsH || d
		}
	} else if anyFlexBase && !wrap && !definiteW {
		d := false
		sumMain, d = f.basisMain(innerMaxH)
		dependsH = dependsH || d
	}
	gaps := (count - 1) * f.mainGap
	var mainSize, crossSize int
	switch {
	case wrap && f.mainAvail > 0:
		mainSize = max(widestLineW, lineMain)
		crossSize = stackedCross + lineCross
		lineW := innerMaxW
		if isRow && !definiteW {
			lineW = max(0, n.style.clampIndefiniteW(mainSize+extraW)-extraW)
		}
		if isRow && lineW <= innerMaxW && (anyGrow || anyFlexBase || widestLineW > lineW || lineMain > lineW) {
			var flexedDependsH bool
			var r widthRange
			crossSize, flexedDependsH, r = f.shrunkRowHeight(lineW)
			dependsH = dependsH || flexedDependsH
			cr = cr.intersect(r)
		}
	case isRow:
		mainSize = sumMain + gaps
		crossSize = maxCross
		lineW := innerMaxW
		if !definiteW {
			lineW = max(0, n.style.clampIndefiniteW(mainSize+extraW)-extraW)
		}
		free := float64(lineW-gaps) - sumHyp
		if anyFlexBase || free < 0 && n.style.Overflow != OverflowScroll || free > 0 && anyGrow {
			cr = cr.side(innerMaxW, lineW)
			if lineW <= innerMaxW {
				var flexedDependsH bool
				var r widthRange
				crossSize, flexedDependsH, r = f.shrunkRowHeight(lineW)
				dependsH = dependsH || flexedDependsH
				cr = cr.intersect(r)
			}
		}
	default:
		mainSize = sumMain + gaps
		crossSize = maxCross
	}
	if isRow {
		return mainSize, crossSize, dependsH, cr
	}
	return crossSize, mainSize, dependsH, cr
}

// basisMain is the main size, without the gaps, of a line of items of which some have a flex basis. In it
// each item has room for its content if growing or shrinking from the basis can get it there. The container
// has crossAvail cells across the line.
func (f flexFlow) basisMain(crossAvail int) (size int, dependsH bool) {
	f.crossAvail = crossAvail
	pooled := f.items()
	defer putFlexItems(pooled)
	items := *pooled
	// What an item takes of the free space per unit of its factor.
	share, sumGrow := math.Inf(-1), 0.0
	for i := range items {
		it := &items[i]
		mode := f.itemMode(it.node)
		main := it.node.axis(f.row, mode)
		content, ok := main.size.exact(f.mainAvail)
		if !ok {
			var cells int
			var d bool
			if f.row {
				cells, _, d = measureContent(it.node, max(0, f.mainAvail-it.marginM()), max(0, crossAvail-it.marginC()), 0)
			} else {
				_, cells, d = f.columnItemSize(it.node, mode)
			}
			content = float64(cells)
			dependsH = dependsH || d
		}
		dependsH = dependsH || !f.row && (main.dependsOnParent() || it.node.style.FlexBasis.dependsOnParent())
		need := 0.0
		switch diff := clamp(content, it.minMain, it.maxMain) - it.flexBase; {
		case diff > 0 && it.grow >= 1:
			need = diff / it.grow
		case diff > 0:
			need = diff * it.grow
		case diff < 0:
			need = diff / (it.shrink * it.flexBase)
		}
		share = max(share, need)
		sumGrow += it.grow
	}
	if share > 0 && sumGrow < 1 {
		share /= sumGrow
	}
	rounder := trackRounder{unit: 1}
	laid := 0
	for i := range items {
		it := &items[i]
		length := it.flexBase
		if share > 0 {
			length += it.grow * share
		} else if it.shrink > 0 {
			length += it.shrink * it.flexBase * share
		}
		size += rounder.take(clamp(length, it.minMain, it.maxMain)) + it.marginM()
	}
	// Items whose factors do not add up to 1 do not shrink that far.
	f.resolveLengths(items, size+(len(items)-1)*f.mainGap)
	for i := range items {
		laid += items[i].mainSize + items[i].marginM()
	}
	if laid > size {
		size = 0
		rounder = trackRounder{unit: 1}
		for i := range items {
			size += rounder.take(items[i].hypMain) + items[i].marginM()
		}
	}
	return size, dependsH
}

func (f *flexFlow) stretchColumnItems(lineW, sumMain int) (int, bool, bool) {
	n, innerMaxW, innerMaxH := f.parent, f.crossAvail, f.mainAvail
	fits := lineW <= innerMaxW
	dependsH := false
	sum := sumMain
	for _, ch := range n.children {
		if ch.style.Position == PositionAbsolute || !ch.style.Width.IsAuto() || !isStretched(n, ch) {
			continue
		}
		mH, mV := ch.style.Margin.Horizontal(), ch.style.Margin.Vertical()
		availW, availH := max(0, innerMaxW-mH), max(0, innerMaxH-mV)
		sw := ch.style.clampW(max(0, lineW-mH), innerMaxW)
		mode := f.itemMode(ch)
		cw, chH, _ := measure(ch, availW, availH, mode)
		if sw == cw && (cw <= availW || !fits) {
			continue
		}
		if !fits {
			return sumMain, false, true
		}
		_, h, d := measureAtWidth(ch, sw, availH, mode)
		sum += h - chH
		dependsH = dependsH || d
	}
	return sum, dependsH, sum != sumMain
}

// shrunkRowHeight is the height of a row whose lines are lineW cells long.
func (f *flexFlow) shrunkRowHeight(lineW int) (int, bool, widthRange) {
	items := f.items()
	defer putFlexItems(items)
	total := -f.crossGap
	dependsH := false
	rng := anyWidth
	for rest := *items; len(rest) > 0; {
		var line []flexItem
		line, rest = f.nextLine(rest, lineW)
		lineCross := 0
		for i := range line {
			it := &line[i]
			h, d, r := flexedItemSize(it, max(0, f.mainAvail-it.marginM()), max(0, f.crossAvail-it.marginC()), f.itemMode(it.node))
			lineCross = max(lineCross, h+it.marginC())
			dependsH = dependsH || d
			rng = rng.intersect(r.shift(it.marginM()))
		}
		total += lineCross + f.crossGap
	}
	if rng.lo > f.mainAvail || rng.hi < f.mainAvail {
		rng = onlyWidth(f.mainAvail)
	}
	return total, dependsH, rng
}

// flexedItemSize measures an item at its flexed main size and returns its cross size.
func flexedItemSize(it *flexItem, availM, availC int, mode measureMode) (int, bool, widthRange) {
	ch := it.node
	rng := anyWidth
	if float64(it.mainSize) == it.hypMain && ch.style.Width.IsAuto() && ch.style.FlexBasis.IsAuto() {
		rng = rng.side(availM, it.mainSize)
		if it.mainSize <= availM {
			w, h, d, r := measureR(ch, availM, availC, mode)
			if rng = rng.intersect(r); w == it.mainSize {
				return h, d, rng
			}
		}
	}
	_, h, d := measureAtWidth(ch, it.mainSize, availC, mode)
	return h, d, rng
}
