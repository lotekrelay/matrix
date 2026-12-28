package dom

import (
	"cmp"
	"math"
	"slices"
	"sync"

	"github.com/lotekrelay/matrix/style"
)

// need is the space that an item takes across its tracks and the gaps between them: at least lo, and ideally hi.
type need struct {
	span
	lo, hi int
	rank   int // Items of a lower rank are fitted first, and those of one rank independently of each other.
}

// flexRank is the rank of items across several tracks one of which is flexible. The others rank by their span.
const flexRank = math.MaxInt

// gridAxis sizes the columns or the rows of a grid.
type gridAxis struct {
	columns  bool
	definite bool // avail is the size of the grid, not only the space that it may take.
	scrolls  bool // Tracks sized by their content go over the end of the grid rather than give way.
	avail    int
	gap      int
	gaps     int // Cells in all the gaps together.

	defs   []track // The tracks of the template.
	auto   track   // Those after it.
	repeat repeated
	tracks []sizedTrack
	needs  []need

	sizes, offsets []int
	total          int

	ideal, before, after, area []int // Scratch space.
	flags, filled              []bool
}

// grid is a grid while it is being laid out.
type grid struct {
	node       *Node
	mode       measureMode
	items      []gridItem
	placer     placer
	cols, rows gridAxis
	dependsH   bool // The space for the height has a say in the sizes, though it is not definite.
}

var grids = sync.Pool{New: func() any { return new(grid) }}

// newGrid takes up the children of n that take up space, in a grid to give back with release.
func newGrid(n *Node) *grid {
	g := grids.Get().(*grid)
	g.node = n
	for _, ch := range n.children {
		if ch.flows() {
			g.items = append(g.items, gridItem{node: ch})
		}
	}
	return g
}

func (g *grid) release() {
	clear(g.items)
	g.node, g.items = nil, g.items[:0]
	grids.Put(g)
}

// resize returns s with n elements that are zero.
func resize[T any](s []T, n int) []T {
	s = slices.Grow(s[:0], n)[:n]
	clear(s)
	return s
}

// setUp places the items, sizes the columns for a content box of w by h, and settles the tracks of the rows, which
// sizeRows then sizes. Rows that repeat fill a definite height, or else the maximum height of the grid, and are there
// once if it has neither.
func (g *grid) setUp(w, h int, definiteW, definiteH bool, mode measureMode) {
	n := g.node
	s, b := n.look.style, &n.look.box
	columnGap, rowGap := gaps(s, w, h)
	g.mode = mode
	g.cols.start(true, definiteW, w, columnGap)
	g.rows.start(false, definiteH, h, rowGap)
	g.rows.scrolls = b.scrolls
	fill := h
	if !definiteH {
		_, insets := b.insets()
		most, _ := fixedCells(b.y.max)
		fill = max(0, most-insets)
	}
	g.cols.defs, g.cols.repeat = appendTracks(g.cols.defs[:0], s.GridTemplateColumns, w, columnGap, definiteW)
	g.rows.defs, g.rows.repeat = appendTracks(g.rows.defs[:0], s.GridTemplateRows, fill, rowGap, definiteH)
	g.cols.auto, g.rows.auto = newTrack(s.GridAutoColumns), newTrack(s.GridAutoRows)
	for i := range g.items {
		g.items[i].placed = false
	}
	cols, rows := g.placer.place(g.items, s, len(g.cols.defs), len(g.rows.defs))
	g.cols.setTracks(cols, g.items)
	g.rows.setTracks(rows, g.items)

	g.dependsH = g.cols.addNeeds(g.items, func(it *gridItem, flex bool) (int, int, bool) {
		return g.cols.itemNeed(n, it.node, w, h, flex, mode)
	})
	stretch := stretchesTracks(s)
	// Without a definite width the grid is as wide as its content, up to the space there is, and flexible columns do
	// not fill that.
	g.cols.resolve(!definiteW, stretch)
	if !definiteW && w > 0 && g.cols.total > w {
		g.cols.resolve(false, stretch)
	}
}

// stretchesTracks reports whether columns that are sized by their content take the space that is left over. With any
// other alignment it stays free.
func stretchesTracks(s *style.Style) bool {
	return s.JustifyContent == style.AlignAuto || s.JustifyContent == style.Stretch
}

func (g *grid) sizeRows(h int) {
	n := g.node
	if g.rows.addNeeds(g.items, func(it *gridItem, flex bool) (int, int, bool) {
		return g.rows.itemNeed(n, it.node, g.cols.extent(it.col), h, flex, g.mode)
	}) {
		g.dependsH = true
	}
	g.rows.resolve(!g.rows.definite, true)
}

// layOut sizes the grid for a content box of w by h. If the height is only that of the content, the rows stay as they
// were measured, except that percentages are a share of it now.
func (g *grid) layOut(w, h int) {
	n := g.node
	g.setUp(w, h, true, true, 0)
	g.sizeRows(h)
	shares := g.rows.auto.isRelative() || slices.ContainsFunc(g.rows.defs, func(t track) bool { return t.isRelative() })
	repeats := g.rows.repeat.end > 0
	if !isOpen(indefinite(n.look.box.y.size)) || !repeats && (shares || g.rows.total == h) {
		return
	}
	g.setUp(w, h, true, false, 0)
	g.sizeRows(h)
	switch {
	case g.rows.total != h:
		g.setUp(w, h, true, true, 0)
		g.sizeRows(h)
	case shares:
		g.rows.definite = true
		g.rows.setTracks(len(g.rows.tracks), g.items)
		g.sizeRows(h)
	}
}

// start readies a for another grid, whose memory it uses again.
func (a *gridAxis) start(columns, definite bool, avail, gap int) {
	a.columns, a.definite, a.scrolls, a.avail, a.gap = columns, definite, false, avail, gap
}

func (a *gridAxis) of(it *gridItem) span {
	if a.columns {
		return it.col
	}
	return it.row
}

// sharesAvail reports whether avail is a size to divide among the tracks.
func (a *gridAxis) sharesAvail() bool { return a.definite && a.avail > 0 }

func (a *gridAxis) setTracks(count int, items []gridItem) {
	a.tracks = resize(a.tracks, count)
	shares := rounder{unit: 1}
	for i := range a.tracks {
		def := a.auto
		if i < len(a.defs) {
			def = a.defs[i]
		}
		a.tracks[i] = def.size(a.avail, a.definite, &shares)
	}
	active := count
	if a.repeat.fit {
		occupied := resize(a.flags, count)
		a.flags = occupied
		for i := range items {
			area := a.of(&items[i])
			for t := range area.count {
				occupied[area.start+t] = true
			}
		}
		for i := a.repeat.start; i < a.repeat.end; i++ {
			if !occupied[i] {
				a.tracks[i] = sizedTrack{collapsed: true}
				active--
			}
		}
	}
	a.gaps = max(0, active-1) * a.gap
}

// addNeeds measures the items that have a say in the size of a track.
func (a *gridAxis) addNeeds(
	items []gridItem, measure func(it *gridItem, flex bool) (lo, hi int, dependsH bool),
) (dependsH bool) {
	a.needs = a.needs[:0]
	for i := range items {
		nd := need{span: a.of(&items[i])}
		flex, byContent := false, false
		for _, t := range a.tracks[nd.start : nd.start+nd.count] {
			flex = flex || t.fr > 0
			byContent = byContent || t.autoMin || t.autoMax || t.fr > 0 && !a.sharesAvail()
		}
		if !byContent {
			continue
		}
		var d bool
		nd.lo, nd.hi, d = measure(&items[i], flex)
		dependsH = dependsH || d
		nd.rank = nd.count
		switch {
		case flex && nd.count > 1:
			nd.rank = flexRank
		case !flex && a.scrolls:
			nd.lo = nd.hi
		case !flex:
			nd.lo = min(nd.lo, nd.hi)
		}
		a.needs = append(a.needs, nd)
	}
	slices.SortStableFunc(a.needs, func(x, y need) int { return cmp.Compare(x.rank, y.rank) })
	return dependsH
}

// fitItems returns dst with the tracks grown from their base until each item has the space it needs, as far as the
// limits allow. Items in fewer tracks come first. Those of one rank each see the sizes that the rank before has left.
func (a *gridAxis) fitItems(
	dst []int, space func(need) int, rule func(i int, flexSpan bool) (limit int, weight float64),
) []int {
	next := resize(dst, len(a.tracks))
	for i, t := range a.tracks {
		next[i] = t.base
	}
	sizes := append(a.before[:0], next...)
	area := a.area
	a.filled = resize(a.filled, len(a.tracks))
	first := 0 // The first item of the current rank.
	for i, nd := range a.needs {
		if a.needs[first].rank != nd.rank {
			copy(sizes, next)
			for _, lower := range a.needs[first:i] {
				for t := range lower.count {
					a.filled[lower.start+t] = true
				}
			}
			first = i
		}
		area = append(area[:0], sizes[nd.start:nd.start+nd.count]...)
		free := space(nd) - (nd.count-1)*a.gap
		for _, size := range area {
			free -= size
		}
		grow := func(j int) (int, float64) { return rule(nd.start+j, nd.rank == flexRank) }
		if nd.count > 1 && nd.rank != flexRank && a.hasEmpty(nd.span, grow) {
			// Tracks that nothing else is in take all of it. The others have the size that suits what is in them.
			growTracks(area, free, func(j int) (int, float64) {
				if a.filled[nd.start+j] {
					return 0, 0
				}
				return grow(j)
			})
		} else {
			growTracks(area, free, grow)
		}
		for j, size := range area {
			next[nd.start+j] = max(next[nd.start+j], size)
		}
	}
	a.before, a.area = sizes, area
	return next
}

// hasEmpty reports whether area has a track that can grow and that no item has had a say in so far.
func (a *gridAxis) hasEmpty(area span, grow func(j int) (limit int, weight float64)) bool {
	for j := range area.count {
		if limit, weight := grow(j); !a.filled[area.start+j] && weight > 0 && limit == math.MaxInt {
			return true
		}
	}
	return false
}

// idealSizes returns the sizes at which every item in tracks that are sized by content has the space that it likes.
func (a *gridAxis) idealSizes() []int {
	a.ideal = a.fitItems(a.ideal, func(nd need) int { return nd.hi }, func(i int, flexSpan bool) (int, float64) {
		if t := &a.tracks[i]; !flexSpan && (t.autoMin || t.autoMax) {
			return t.limit, 1
		}
		return 0, 0
	})
	return a.ideal
}

// minSizes returns the sizes at which every item has the space that it cannot do without, up to the ideal sizes, if
// they are given, of the tracks that are not flexible. Items across flexible tracks only make those larger.
func (a *gridAxis) minSizes(ideal []int, flexSpans bool) []int {
	return a.fitItems(a.after, func(nd need) int { return nd.lo }, func(i int, flexSpan bool) (int, float64) {
		t := &a.tracks[i]
		switch {
		case !t.autoMin || flexSpan && !flexSpans:
			return 0, 0
		case flexSpan:
			return t.baseLimit, t.fr
		case t.fr > 0 || ideal == nil:
			return t.baseLimit, 1
		}
		return min(t.baseLimit, ideal[i]), 1
	})
}

// resolve sizes the tracks and gives them their places. They share the space there is: those that are sized by content
// give way if it is too little, and fill it, if stretch is true, when it is more. With toContent they are as large as
// their items like instead.
func (a *gridAxis) resolve(toContent, stretch bool) {
	share := !toContent && a.avail > 0
	ideal := a.idealSizes()
	a.after = a.minSizes(ideal, share)
	a.sizes = append(a.sizes[:0], a.after...)
	free := func() int {
		if !share {
			return math.MaxInt
		}
		left := a.avail - a.gaps
		for _, size := range a.sizes {
			left -= size
		}
		return left
	}
	growTracks(a.sizes, free(), func(i int) (int, float64) { return ideal[i], 1 })
	growTracks(a.sizes, free(), func(i int) (int, float64) {
		if a.tracks[i].autoMax {
			return 0, 0
		}
		return a.tracks[i].limit, 1
	})
	switch {
	case toContent:
		a.fitFlexible()
	case share:
		a.expandFlexible()
		if !stretch {
			break
		}
		growTracks(a.sizes, free(), func(i int) (int, float64) {
			if t := &a.tracks[i]; !t.autoMax || t.limit < math.MaxInt {
				return 0, 0
			}
			return math.MaxInt, 1
		})
	}
	a.setOffsets()
}

// fitFlexible makes the flexible tracks as large as their items like, in proportion to each other.
func (a *gridAxis) fitFlexible() {
	unit := 0.0
	for i := range a.tracks {
		if fr := a.tracks[i].fr; fr > 0 {
			unit = max(unit, float64(a.sizes[i])/max(fr, 1))
		}
	}
	for _, nd := range a.needs {
		unit = max(unit, a.unitFor(nd.span, nd.hi-(nd.count-1)*a.gap))
	}
	for i := range a.tracks {
		if fr := a.tracks[i].fr; fr > 0 {
			a.sizes[i] = max(a.sizes[i], int(math.Ceil(unit*fr-1e-9)))
		}
	}
}

// unitFor returns the cells that a weight of 1 has to come to for the tracks of area to have the given space.
func (a *gridAxis) unitFor(area span, space int) float64 {
	tracks, sizes := a.tracks[area.start:area.start+area.count], a.sizes[area.start:area.start+area.count]
	frozen := resize(a.flags, len(tracks)) // These are larger by themselves than their weight would make them.
	a.flags = frozen
	for {
		left, weights := float64(space), 0.0
		for i := range tracks {
			if tracks[i].fr > 0 && !frozen[i] {
				weights += tracks[i].fr
			} else {
				left -= float64(sizes[i])
			}
		}
		if weights == 0 {
			return 0
		}
		unit := left / max(weights, 1)
		again := false
		for i := range tracks {
			if tracks[i].fr > 0 && !frozen[i] && unit*tracks[i].fr < float64(sizes[i]) {
				frozen[i], again = true, true
			}
		}
		if !again {
			return max(unit, 0)
		}
	}
}

// expandFlexible divides what the other tracks leave of the space among the flexible ones. Each keeps at least the size
// that it has.
func (a *gridAxis) expandFlexible() {
	left := a.avail - a.gaps
	frozen := resize(a.flags, len(a.tracks))
	a.flags = frozen
	for i := range a.tracks {
		if a.tracks[i].fr <= 0 {
			frozen[i] = true
			left -= a.sizes[i]
		}
	}
	for left > 0 {
		total := 0.0
		for i := range a.tracks {
			if !frozen[i] {
				total += a.tracks[i].fr
			}
		}
		if total <= 0 {
			return
		}
		round := roundCellsIn(left, max(total, 1))
		again := false
		for i := range a.tracks {
			if !frozen[i] && round.unit*a.tracks[i].fr < float64(a.sizes[i]) {
				frozen[i], again = true, true
				left -= a.sizes[i]
			}
		}
		if again {
			continue
		}
		for i := range a.tracks {
			if !frozen[i] {
				a.sizes[i] = round.take(a.tracks[i].fr)
			}
		}
		return
	}
}

func (a *gridAxis) setOffsets() {
	a.offsets = resize(a.offsets, len(a.sizes))
	at := 0
	a.total = a.gaps
	for i, size := range a.sizes {
		a.offsets[i] = at
		a.total += size
		if !a.tracks[i].collapsed {
			at += size + a.gap
		}
	}
}

// justify moves the tracks apart, or away from the start, by the space that they leave.
func (a *gridAxis) justify(justify style.Align) {
	free := a.avail - a.total
	if free <= 0 {
		return
	}
	count, k := 0, 0
	for i := range a.tracks {
		if !a.tracks[i].collapsed {
			count++
		}
	}
	for i := range a.tracks {
		a.offsets[i] += justifyOffset(justify, free, k, count)
		if !a.tracks[i].collapsed {
			k++
		}
	}
}

// extent returns the size of the area of an item. There are no collapsed tracks in it, since those have no item.
func (a *gridAxis) extent(area span) int {
	last := area.start + area.count - 1
	return a.offsets[last] + a.sizes[last] - a.offsets[area.start]
}

// justifyOf returns where a child goes inside the column that it has in a grid.
func justifyOf(parent, ch *Node) style.Align {
	return resolveAlign(ch.look.style.JustifySelf, parent.look.style.JustifyItems)
}

// itemNeed returns the space that ch takes along the axis with its margins: hi with its content laid out as it likes,
// and lo at the least. An item with a minimum of its own, or one that clips its content, has no automatic minimum.
// availW is the width of the grid or, along the rows, that of the area of the item.
func (a *gridAxis) itemNeed(
	parent, ch *Node, availW, availH int, flex bool, mode measureMode,
) (lo, hi int, dependsH bool) {
	own := ch.axis(a.columns, mode)
	along := own.indefinite()
	if v, ok := fixedCells(along.size); ok {
		v = along.clamp(v, 0) + along.margins()
		return v, v, false
	}
	b := &ch.look.box
	innerW, innerH := max(0, availW-b.x.margins()), max(0, availH-b.y.margins())
	automatic := isOpen(along.min) && !b.clips
	// While the columns are sized, the rows have no height yet that a percentage could be a share of.
	var stash sizeStash
	stash.withoutShare(ch, a.columns, true, false)
	if a.columns {
		if !flex || !a.sharesAvail() {
			m := ch.measure(innerW, innerH, mode)
			hi, dependsH = m.w, m.dependsH
		}
		if automatic {
			lo = ch.leastWidth()
		}
	} else {
		hi, dependsH = itemHeight(parent, ch, innerW, innerH, mode)
		if automatic {
			lo = hi
			if flex || a.sharesAvail() {
				var d bool
				lo, d = itemHeight(parent, ch, innerW, innerH, leastHeight)
				dependsH = dependsH || d
			}
		}
	}
	stash.restore()
	return along.clamp(lo, 0) + along.margins(), along.clamp(hi, 0) + along.margins(), dependsH
}

// itemHeight returns the height that ch has in an area that is width cells wide without its margins.
func itemHeight(parent, ch *Node, width, maxH int, mode measureMode) (h int, dependsH bool) {
	x := &ch.look.box.x
	if own, ok := whole(x.size, width); ok {
		return ch.measureAt(x.clamp(own, width), maxH, mode)
	}
	if justifyOf(parent, ch) == style.Stretch {
		return ch.measureAt(x.clamp(width, width), maxH, mode)
	}
	m := ch.measure(width, maxH, mode)
	if m.w > width {
		return ch.measureAt(m.w, maxH, mode)
	}
	return m.h, m.dependsH
}

// measureGrid measures the children of n in a grid inside a content box of maxW by maxH, each of which is its size if
// it is definite.
func (n *Node) measureGrid(maxW, maxH int, definiteW, definiteH bool, mode measureMode) measurement {
	g := newGrid(n)
	defer g.release()
	g.setUp(maxW, maxH, definiteW, definiteH, mode)
	m := measurement{w: g.cols.total, h: maxH, widths: onlyWidth(maxW)}
	if !definiteH {
		g.sizeRows(maxH)
		m.h = g.rows.total
	}
	m.dependsH = g.dependsH
	return m
}

// leastGridWidth returns the fewest columns of cells that n needs inside its padding: for each column of the grid its
// size if that is fixed, and otherwise the least width of its items.
func (n *Node) leastGridWidth() int {
	g := newGrid(n)
	defer g.release()
	s, a := n.look.style, &g.cols
	columnGap, _ := gaps(s, 0, 0)
	a.start(true, true, 0, columnGap)
	a.defs = a.defs[:0]
	for _, d := range s.GridTemplateColumns {
		t := newTrack(d)
		if t.repeat != repeatNone {
			t = track{min: style.Zero, max: style.Zero} // In a grid that is narrow it is one that gives way.
		}
		a.defs = append(a.defs, t)
	}
	a.auto, a.repeat = newTrack(s.GridAutoColumns), repeated{}
	cols, _ := g.placer.place(g.items, s, len(a.defs), len(s.GridTemplateRows))
	a.setTracks(cols, g.items)
	a.addNeeds(g.items, func(it *gridItem, _ bool) (int, int, bool) {
		w := it.node.leastShare()
		return w, w, false
	})
	a.after = a.minSizes(nil, true)
	a.sizes = append(a.sizes[:0], a.after...)
	a.setOffsets()
	return a.total
}

// placeGrid places the children of n in a grid, and returns the extent of all its tracks.
func (p *pass) placeGrid(n *Node, clip style.Rect) (extent style.Size) {
	g := newGrid(n)
	defer g.release()
	g.layOut(n.content.W, n.content.H)
	if justify := n.look.style.JustifyContent; !stretchesTracks(n.look.style) {
		g.cols.justify(justify)
	}
	for i := range g.items {
		it := &g.items[i]
		ch := it.node
		b := &ch.look.box
		area := style.Rect{
			Point: style.Point{X: g.cols.offsets[it.col.start], Y: g.rows.offsets[it.row.start]},
			Size:  style.Size{W: g.cols.extent(it.col), H: g.rows.extent(it.row)},
		}
		availW, availH := max(0, area.W-b.x.margins()), max(0, area.H-b.y.margins())
		across, down := justifyOf(n, ch), alignOf(n, ch)
		var room style.Size
		var in measurement
		byContent := false

		w, ok := whole(b.x.size, availW)
		switch {
		case ok:
		case across == style.Stretch:
			w = availW
		default:
			if in = ch.measure(availW, availH, 0); in.w <= availW {
				byContent, room.W = true, b.x.clamp(availW, availW)
			}
			w = in.w
		}
		w = b.x.clamp(w, availW)

		h, ok := whole(b.y.size, availH)
		switch {
		case ok:
		case down == style.Stretch:
			h = availH
		case byContent:
			h, room.H = in.h, b.y.clamp(availH, availH)
		default:
			h, _ = ch.measureAt(w, availH, 0)
			room.H = b.y.clamp(availH, availH)
		}
		h = b.y.clamp(h, availH)

		at := style.Rect{
			Point: style.Point{
				X: area.X + alignOffset(across, area.W, w, b.x.before, b.x.after),
				Y: area.Y + alignOffset(down, area.H, h, b.y.before, b.y.after),
			},
			Size: style.Size{W: w, H: h},
		}
		p.put(n, ch, at, roomFor(n, at.Size, room), clip)
	}
	extent = style.Size{W: g.cols.total, H: g.rows.total}
	if len(g.items) > 0 && len(g.cols.offsets) > 0 && !stretchesTracks(n.look.style) {
		last := len(g.cols.offsets) - 1
		extent.W = max(extent.W, g.cols.offsets[last]+g.cols.sizes[last])
	}
	return extent
}

// roomFor returns the most that a box of the given size could have had, if room is what there was in the directions in
// which it is as large as its content.
func roomFor(n *Node, size, room style.Size) style.Size {
	if n.tree.roomy == 0 {
		return size
	}
	return style.Size{W: max(size.W, room.W), H: max(size.H, room.H)}
}
