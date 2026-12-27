package matrix

import (
	"cmp"
	"math"
	"slices"
)

type trackSpan struct{ start, span int }

type gridPlacement struct {
	node     *HostNode
	col, row trackSpan
}

type occupancyGrid struct {
	cols int
	rows int
	runs [][]colRun
}

type colRun struct{ lo, hi int }

func newOccupancyGrid(cols, rows int) *occupancyGrid {
	g := &occupancyGrid{cols: max(1, cols), rows: max(0, rows)}
	if g.rows > 0 {
		g.runs = make([][]colRun, g.rows)
	}
	return g
}

func (g *occupancyGrid) ensure(minCols, minRows int) {
	if minCols > g.cols {
		g.cols = minCols
	}
	if minRows > len(g.runs) {
		g.runs = append(g.runs, make([][]colRun, minRows-len(g.runs))...)
	}
	if len(g.runs) > g.rows {
		g.rows = len(g.runs)
	}
}

func lastRunBefore(row []colRun, col int) int {
	lo, hi := 0, len(row)
	for lo < hi {
		mid := (lo + hi) / 2
		if row[mid].lo < col {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo - 1
}

func (g *occupancyGrid) blocker(col, row, colSpan, rowSpan int) (bc, br int, ok bool) {
	end := col + colSpan
	for r := min(row+rowSpan, len(g.runs)) - 1; r >= row; r-- {
		runs := g.runs[r]
		if i := lastRunBefore(runs, end); i >= 0 && runs[i].hi > col {
			return min(runs[i].hi, end) - 1, r, true
		}
	}
	return 0, 0, false
}

func (g *occupancyGrid) mark(col, row, colSpan, rowSpan int) {
	g.ensure(col+colSpan, row+rowSpan)
	lo, hi := col, col+colSpan
	for r := row; r < row+rowSpan; r++ {
		runs := g.runs[r]
		first := lastRunBefore(runs, lo)
		if first < 0 || runs[first].hi < lo {
			first++
		}
		last := first
		nlo, nhi := lo, hi
		for last < len(runs) && runs[last].lo <= hi {
			nlo, nhi = min(nlo, runs[last].lo), max(nhi, runs[last].hi)
			last++
		}
		if last == first {
			runs = append(runs, colRun{})
			copy(runs[first+1:], runs[first:])
		} else if last > first+1 {
			runs = append(runs[:first+1], runs[last:]...)
		}
		runs[first] = colRun{nlo, nhi}
		g.runs[r] = runs
	}
}

const maxGridTracks = 10000

func clampGridSpan(span int) int {
	return min(max(1, span), maxGridTracks)
}

func clampGridArea(start, span int) (int, int) {
	if start >= maxGridTracks {
		return maxGridTracks - 1, 1
	}
	return start, min(span, maxGridTracks-start)
}

func placeGridItems(parent *HostNode, flow []*HostNode, expCols, expRows int) (placements []gridPlacement, numCols, numRows int) {
	if len(flow) == 0 {
		return nil, expCols, expRows
	}

	flowCol := parent.style.GridAutoFlow.IsColumn()
	dense := parent.style.GridAutoFlow.IsDense()

	if expCols == 0 && !flowCol {
		expCols = 1
	}
	if expRows == 0 && flowCol {
		expRows = 1
	}

	occ := newOccupancyGrid(max(1, expCols), expRows)
	placements = make([]gridPlacement, len(flow))
	placed := make([]bool, len(flow))

	axisOf := func(n *HostNode) (majLine, minLine, majSpan, minSpan int) {
		cs, rs := clampGridSpan(n.style.ColSpan), clampGridSpan(n.style.RowSpan)
		if flowCol {
			return n.style.GridRow, n.style.GridColumn, rs, cs
		}
		return n.style.GridColumn, n.style.GridRow, cs, rs
	}
	blockerAxis := func(maj, minPos, majSpan, minSpan int) (int, int, bool) {
		if flowCol {
			bc, br, ok := occ.blocker(minPos, maj, minSpan, majSpan)
			return br, bc, ok
		}
		return occ.blocker(maj, minPos, majSpan, minSpan)
	}
	placeAxis := func(i, maj, minPos, majSpan, minSpan int) (int, int, int, int) {
		c, r, cs, rs := maj, minPos, majSpan, minSpan
		if flowCol {
			c, r, cs, rs = minPos, maj, minSpan, majSpan
		}
		c, cs = clampGridArea(c, cs)
		r, rs = clampGridArea(r, rs)
		occ.mark(c, r, cs, rs)
		placements[i] = gridPlacement{node: flow[i], col: trackSpan{c, cs}, row: trackSpan{r, rs}}
		placed[i] = true
		if flowCol {
			return r, c, rs, cs
		}
		return c, r, cs, rs
	}

	// Pass 1: items locked to both a column and a row.
	for i, ch := range flow {
		majLine, minLine, majSpan, minSpan := axisOf(ch)
		if majLine > 0 && minLine > 0 {
			placeAxis(i, majLine-1, minLine-1, majSpan, minSpan)
		}
	}

	// Pass 2: items locked to a minor-axis line only (row in row-flow, col in col-flow).
	// Without dense packing each goes past the ones this pass put on the same line.
	past := make(map[int]int)
	for i, ch := range flow {
		if placed[i] {
			continue
		}
		_, minLine, majSpan, minSpan := axisOf(ch)
		if minLine > 0 {
			minPos, minSpan := clampGridArea(minLine-1, minSpan)
			maj := past[minPos]
			for bMaj, _, ok := blockerAxis(maj, minPos, majSpan, minSpan); ok; bMaj, _, ok = blockerAxis(maj, minPos, majSpan, minSpan) {
				maj = bMaj + 1
			}
			maj, _, majSpan, _ = placeAxis(i, maj, minPos, majSpan, minSpan)
			if !dense {
				past[minPos] = maj + majSpan
			}
		}
	}

	// The implicit grid has room, from the first item on, for the item that reaches furthest
	// across the flow axis.
	furthest := 0
	for i, ch := range flow {
		if placed[i] {
			continue
		}
		majLine, _, majSpan, _ := axisOf(ch)
		start := 0
		if majLine > 0 {
			start, majSpan = clampGridArea(majLine-1, majSpan)
		}
		furthest = max(furthest, start+majSpan)
	}

	// Pass 3: major-axis locked and fully auto-placed items along the flow axis.
	cursorMin, cursorMaj := 0, 0
	advanceCursor := func(minPos, maj, majSpan, maxMaj int) {
		if dense {
			return
		}
		cursorMin, cursorMaj = minPos, maj+majSpan
		if cursorMaj >= maxMaj {
			cursorMin++
			cursorMaj = 0
		}
	}
	for i, ch := range flow {
		if placed[i] {
			continue
		}
		majLine, _, majSpan, minSpan := axisOf(ch)
		maxMaj := max(occ.cols, expCols, furthest)
		if flowCol {
			maxMaj = max(occ.rows, expRows, furthest)
		}
		if majLine > 0 {
			maj, majSpan := clampGridArea(majLine-1, majSpan)
			minPos := 0
			if !dense {
				minPos = cursorMin
				if maj < cursorMaj {
					minPos++
				}
			}
			for _, bMin, ok := blockerAxis(maj, minPos, majSpan, minSpan); ok; _, bMin, ok = blockerAxis(maj, minPos, majSpan, minSpan) {
				minPos = bMin + 1
			}
			maj, minPos, majSpan, _ = placeAxis(i, maj, minPos, majSpan, minSpan)
			advanceCursor(minPos, maj, majSpan, maxMaj)
			continue
		}

		minPos, maj := cursorMin, cursorMaj
		if dense {
			minPos, maj = 0, 0
		}
		for {
			if maj+majSpan <= maxMaj {
				bMaj, _, ok := blockerAxis(maj, minPos, majSpan, minSpan)
				if !ok {
					break
				}
				maj = bMaj
			}
			maj++
			if maj+majSpan > maxMaj {
				maj = 0
				minPos++
			}
		}
		maj, minPos, majSpan, _ = placeAxis(i, maj, minPos, majSpan, minSpan)
		advanceCursor(minPos, maj, majSpan, maxMaj)
	}

	numCols = max(occ.cols, expCols)
	numRows = max(occ.rows, expRows)
	return placements, numCols, numRows
}

// resolvedTrack is a [GridTrack] with its lengths in cells.
type resolvedTrack struct {
	base      int     // Size before any content counts.
	baseLimit int     // Most that the minimum of an item can make of base.
	limit     int     // Most that content and, unless autoMax, free space can make of the track.
	fr        float64 // Share of the free space, instead of limit.
	autoMin   bool    // The items' minimum sizes raise base.
	autoMax   bool    // The track is as large as its items like it to be.
	collapsed bool
}

// resolve measures t against avail. Percentages are auto unless avail is the definite size of the grid;
// percent rounds those of plain percentage tracks cumulatively, so that together they fill what they should.
func (t GridTrack) resolve(avail int, definite bool, percent *trackRounder) resolvedTrack {
	lo, hi := t.min, t.max
	if !definite {
		lo, hi = lo.indefiniteAuto(), hi.indefiniteAuto()
	}
	if lo.unit == unitPercent && lo == hi {
		lo = Cells(percent.take(lo.value))
		hi = lo
	}
	rt := resolvedTrack{fr: t.fr}
	least, most := lo.autoBounds(avail)
	base, fixed := lo.Resolve(avail)
	if !fixed {
		base = wholeCells(least)
	}
	rt.base, rt.baseLimit, rt.autoMin = base, wholeCells(most), !fixed
	limit, fixed := hi.Resolve(avail)
	switch {
	case t.fr > 0:
		limit = base
	case !fixed:
		_, most = hi.autoBounds(avail)
		limit, rt.autoMax = wholeCells(most), true
	}
	rt.limit = max(base, limit)
	return rt
}

type autoRepeatRange struct {
	start   int
	end     int
	autoFit bool
}

// repeatSize is the size t counts with when repeated tracks are fitted into the grid, its largest size if that
// is definite but no less than its smallest, and the least it takes of the grid. Both are 0 without a definite
// size.
func (t GridTrack) repeatSize(avail int, definite bool) (size, least int) {
	if !definite {
		t.min, t.max = t.min.indefiniteAuto(), t.max.indefiniteAuto()
	}
	least, hasMin := t.min.Resolve(avail)
	size, _ = t.max.Resolve(avail)
	size = max(size, least)
	if !hasMin {
		least = size
	}
	return size, least
}

func expandAutoRepeatTracks(templates []GridTrack, avail, gap int, definite bool) ([]GridTrack, autoRepeatRange) {
	repIdx := slices.IndexFunc(templates, func(t GridTrack) bool { return t.repeat != trackRepeatNone })
	if repIdx < 0 {
		return templates, autoRepeatRange{}
	}

	room := avail - (len(templates)-1)*gap
	most := room
	for i, t := range templates {
		if i != repIdx {
			size, least := t.repeatSize(avail, definite)
			room -= size
			most -= least
		}
	}
	room, most = max(0, room), max(0, most)
	t := templates[repIdx]
	rep := 1
	if size, _ := t.repeatSize(avail, definite); avail > 0 && size > 0 && size+gap > 0 {
		rep = min(maxGridTracks, max(1, (room+gap)/(size+gap)))
	}
	rng := autoRepeatRange{start: repIdx, end: repIdx + rep, autoFit: t.repeat == trackRepeatAutoFit}
	if v, ok := t.min.Resolve(avail); ok && definite && avail > 0 && rep == 1 && v > most {
		if t.max == t.min {
			t.max = Cells(most)
		}
		t.min = Cells(most)
	}

	out := slices.Concat(templates[:repIdx], Repeat(rep, t), templates[repIdx+1:])
	for i := range out {
		out[i].repeat = trackRepeatNone
	}
	return out, rng
}

func trackDefAt(templates []GridTrack, autoDef GridTrack, idx int) GridTrack {
	if idx < len(templates) {
		return templates[idx]
	}
	return autoDef
}

// trackNeed is the room an item takes across its tracks and the gaps between them: at least lo, ideally hi.
type trackNeed struct {
	trackSpan
	lo, hi int
	rank   int // Items of a lower rank are fitted first, those of one rank independently of each other.
}

// flexSpanRank is the rank of items across several tracks, a flexible one among them. The others rank by span.
const flexSpanRank = math.MaxInt

// gridAxis sizes the columns or the rows of a grid.
type gridAxis struct {
	columns  bool
	definite bool // avail is the size of the grid, not only the room it may take.
	scrolls  bool // Content-sized tracks overflow the grid rather than give way.
	avail    int
	gap      int
	tracks   []resolvedTrack
	gaps     int // Cells in the gaps between all tracks.
	repeat   autoRepeatRange
	needs    []trackNeed

	sizes, offsets []int
	total          int
}

func (a *gridAxis) of(pl *gridPlacement) trackSpan {
	if a.columns {
		return pl.col
	}
	return pl.row
}

// sharesAvail reports whether avail is a size to divide among the tracks.
func (a *gridAxis) sharesAvail() bool { return a.definite && a.avail > 0 }

func (a *gridAxis) setTracks(count int, defs []GridTrack, autoDef GridTrack, placements []gridPlacement) {
	a.tracks = make([]resolvedTrack, count)
	percent := makeTrackRounder(a.avail, 100)
	for i := range a.tracks {
		a.tracks[i] = trackDefAt(defs, autoDef, i).resolve(a.avail, a.definite, &percent)
	}
	active := count
	if a.repeat.autoFit {
		occupied := make([]bool, count)
		for i := range placements {
			area := a.of(&placements[i])
			for t := range area.span {
				occupied[area.start+t] = true
			}
		}
		for i := a.repeat.start; i < a.repeat.end; i++ {
			if !occupied[i] {
				a.tracks[i] = resolvedTrack{collapsed: true}
				active--
			}
		}
	}
	a.gaps = max(0, active-1) * a.gap
}

type gridLayout struct {
	placements []gridPlacement
	cols, rows gridAxis
	rowDefs    []GridTrack
	mode       measureMode
	dependsH   bool // The room for the height has a say in the sizes, though it is not definite.
}

// newGridLayout places the in-flow children of n, sizes the columns for a content box of w by h and resolves
// the row tracks, which sizeRows sizes. Repeated rows fill a definite height, else the maximum height of n,
// and occur once without one.
func newGridLayout(n *HostNode, flow []*HostNode, w, h int, definiteW, definiteH bool, mode measureMode) *gridLayout {
	s := &n.style
	g := &gridLayout{
		mode: mode,
		cols: gridAxis{columns: true, definite: definiteW, avail: w, gap: s.effectiveColGap()},
		rows: gridAxis{definite: definiteH, scrolls: s.Overflow == OverflowScroll, avail: h, gap: s.effectiveRowGap()},
	}
	fill := h
	if !definiteH {
		fill, _ = s.MaxHeight.isFixedCells()
		fill = max(0, fill-s.borderInsets().Vertical()-s.Padding.Vertical())
	}
	var colDefs []GridTrack
	colDefs, g.cols.repeat = expandAutoRepeatTracks(s.GridTemplateColumns, w, g.cols.gap, definiteW)
	g.rowDefs, g.rows.repeat = expandAutoRepeatTracks(s.GridTemplateRows, fill, g.rows.gap, definiteH)
	var numCols, numRows int
	g.placements, numCols, numRows = placeGridItems(n, flow, len(colDefs), len(g.rowDefs))
	g.cols.setTracks(numCols, colDefs, s.GridAutoColumns, g.placements)
	g.rows.setTracks(numRows, g.rowDefs, s.GridAutoRows, g.placements)

	g.dependsH = g.cols.addNeeds(g.placements, func(pl *gridPlacement, flex bool) (int, int, bool) {
		return g.cols.itemNeed(n, pl.node, w, h, flex, mode)
	})
	// Without a definite width the grid is as wide as its content, up to the
	// space available, instead of stretching fr columns to fill that space.
	g.cols.resolve(!definiteW)
	if !definiteW && w > 0 && g.cols.total > w {
		g.cols.resolve(false)
	}
	return g
}

func (g *gridLayout) sizeRows(n *HostNode, h int) {
	if g.rows.addNeeds(g.placements, func(pl *gridPlacement, flex bool) (int, int, bool) {
		return g.rows.itemNeed(n, pl.node, g.cols.extent(pl.col), h, flex, g.mode)
	}) {
		g.dependsH = true
	}
	g.rows.resolve(!g.rows.definite)
}

// layoutGrid sizes the grid of n for a content box of w by h. With a height that is just that of the content
// the rows stay as they were measured, except that percentages are then shares of it.
func layoutGrid(n *HostNode, flow []*HostNode, w, h int) *gridLayout {
	g := newGridLayout(n, flow, w, h, true, true, 0)
	g.sizeRows(n, h)
	isPercent := func(t GridTrack) bool { return t.min.dependsOnParent() || t.max.dependsOnParent() }
	percent := isPercent(n.style.GridAutoRows) || slices.ContainsFunc(g.rowDefs, isPercent)
	repeats := g.rows.repeat.end > 0
	if !n.style.Height.indefiniteAuto().IsAuto() || !repeats && (percent || g.rows.total == h) {
		return g
	}
	measured := newGridLayout(n, flow, w, h, true, false, 0)
	measured.sizeRows(n, h)
	if measured.rows.total != h {
		return g
	}
	if percent {
		measured.rows.definite = true
		measured.rows.setTracks(len(measured.rows.tracks), measured.rowDefs, n.style.GridAutoRows, measured.placements)
		measured.sizeRows(n, h)
	}
	return measured
}

// addNeeds measures the items that have a say in the size of a track.
func (a *gridAxis) addNeeds(placements []gridPlacement, measureItem func(pl *gridPlacement, flex bool) (lo, hi int, dependsH bool)) (dependsH bool) {
	a.needs = make([]trackNeed, 0, len(placements))
	for i := range placements {
		need := trackNeed{trackSpan: a.of(&placements[i])}
		flex, byContent := false, false
		for _, t := range a.tracks[need.start : need.start+need.span] {
			flex = flex || t.fr > 0
			byContent = byContent || t.autoMin || t.autoMax || t.fr > 0 && !a.sharesAvail()
		}
		if !byContent {
			continue
		}
		var d bool
		need.lo, need.hi, d = measureItem(&placements[i], flex)
		dependsH = dependsH || d
		need.rank = need.span
		switch {
		case flex && need.span > 1:
			need.rank = flexSpanRank
		case !flex && a.scrolls:
			need.lo = need.hi
		case !flex:
			need.lo = min(need.lo, need.hi)
		}
		a.needs = append(a.needs, need)
	}
	slices.SortStableFunc(a.needs, func(x, y trackNeed) int { return cmp.Compare(x.rank, y.rank) })
	return dependsH
}

// fitItems grows the tracks from their base until each item has the room it needs, as far as the limits
// allow. Items in fewer tracks come first; those of one rank each see the sizes the rank before left.
func (a *gridAxis) fitItems(room func(trackNeed) int, rule func(i int, flexSpan bool) (limit int, weight float64)) []int {
	sizes := make([]int, len(a.tracks))
	for i, t := range a.tracks {
		sizes[i] = t.base
	}
	next := slices.Clone(sizes)
	var area []int
	for i, need := range a.needs {
		if i > 0 && a.needs[i-1].rank != need.rank {
			copy(sizes, next)
		}
		area = append(area[:0], sizes[need.start:need.start+need.span]...)
		free := room(need) - (need.span-1)*a.gap
		for _, sz := range area {
			free -= sz
		}
		growTracks(area, free, func(j int) (int, float64) { return rule(need.start+j, need.rank == flexSpanRank) })
		for j, sz := range area {
			next[need.start+j] = max(next[need.start+j], sz)
		}
	}
	return next
}

// idealSizes gives every item in content-sized tracks the room it likes to have.
func (a *gridAxis) idealSizes() []int {
	return a.fitItems(func(n trackNeed) int { return n.hi }, func(i int, flexSpan bool) (int, float64) {
		if t := a.tracks[i]; !flexSpan && (t.autoMin || t.autoMax) {
			return t.limit, 1
		}
		return 0, 0
	})
}

// minSizes gives every item the room it cannot do without, up to the ideal sizes, if given, of the tracks
// that are not flexible. Items across flexible tracks make only those larger.
func (a *gridAxis) minSizes(ideal []int, flexSpans bool) []int {
	return a.fitItems(func(n trackNeed) int { return n.lo }, func(i int, flexSpan bool) (int, float64) {
		t := a.tracks[i]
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

// resolve sizes and positions the tracks. They share avail, content-sized tracks giving way when it is too
// little and filling it when it is more; or, with toContent, are as large as their items like.
func (a *gridAxis) resolve(toContent bool) {
	share := !toContent && a.avail > 0
	ideal := a.idealSizes()
	a.sizes = a.minSizes(ideal, share)
	grow := func(rule func(i int) (int, float64)) {
		free := math.MaxInt
		if share {
			free = a.avail - a.gaps
			for _, sz := range a.sizes {
				free -= sz
			}
		}
		growTracks(a.sizes, free, rule)
	}
	grow(func(i int) (int, float64) { return ideal[i], 1 })
	grow(func(i int) (int, float64) {
		if a.tracks[i].autoMax {
			return 0, 0
		}
		return a.tracks[i].limit, 1
	})
	if toContent {
		a.sizeFlexibleToContent()
	} else if share {
		a.expandFlexible()
		grow(func(i int) (int, float64) {
			if t := a.tracks[i]; !t.autoMax || t.limit < math.MaxInt {
				return 0, 0
			}
			return math.MaxInt, 1
		})
	}
	a.setOffsets()
}

// growTracks divides free among the tracks below their limit by weight, handing on what one has no room for.
func growTracks(sizes []int, free int, rule func(i int) (limit int, weight float64)) {
	for free > 0 {
		total := 0.0
		for i := range sizes {
			if limit, weight := rule(i); sizes[i] < limit {
				total += weight
			}
		}
		if total <= 0 {
			return
		}
		rounder := makeTrackRounder(free, total)
		for i := range sizes {
			if limit, weight := rule(i); sizes[i] < limit {
				add := min(rounder.take(weight), limit-sizes[i], free)
				sizes[i] += add
				free -= add
			}
		}
	}
}

func (a *gridAxis) sizeFlexibleToContent() {
	frac := 0.0
	for i, t := range a.tracks {
		if t.fr > 0 {
			frac = max(frac, float64(a.sizes[i])/max(t.fr, 1))
		}
	}
	for _, need := range a.needs {
		frac = max(frac, a.frSizeFor(need.trackSpan, need.hi-(need.span-1)*a.gap))
	}
	for i, t := range a.tracks {
		if t.fr > 0 {
			a.sizes[i] = max(a.sizes[i], int(math.Ceil(frac*t.fr-1e-9)))
		}
	}
}

func (a *gridAxis) frSizeFor(area trackSpan, space int) float64 {
	tracks, sizes := a.tracks[area.start:area.start+area.span], a.sizes[area.start:area.start+area.span]
	var inflexible []bool
	flexAt := func(i int) bool { return tracks[i].fr > 0 && (inflexible == nil || !inflexible[i]) }
	for {
		leftover, factors := float64(space), 0.0
		for i := range tracks {
			if flexAt(i) {
				factors += tracks[i].fr
			} else {
				leftover -= float64(sizes[i])
			}
		}
		if factors == 0 {
			return 0
		}
		fr := leftover / max(factors, 1)
		restart := false
		for i := range tracks {
			if flexAt(i) && fr*tracks[i].fr < float64(sizes[i]) {
				if inflexible == nil {
					inflexible = make([]bool, len(tracks))
				}
				inflexible[i] = true
				restart = true
			}
		}
		if !restart {
			return max(fr, 0)
		}
	}
}

// expandFlexible divides what the other tracks leave of avail among the flexible ones, each keeping at least
// the size it has.
func (a *gridAxis) expandFlexible() {
	leftover := a.avail - a.gaps
	frozen := make([]bool, len(a.tracks))
	for i, t := range a.tracks {
		if t.fr <= 0 {
			frozen[i] = true
			leftover -= a.sizes[i]
		}
	}
	for leftover > 0 {
		total := 0.0
		for i, t := range a.tracks {
			if !frozen[i] {
				total += t.fr
			}
		}
		if total <= 0 {
			return
		}
		rounder := makeTrackRounder(leftover, max(total, 1))
		violated := false
		for i, t := range a.tracks {
			if !frozen[i] && rounder.unit*t.fr < float64(a.sizes[i]) {
				frozen[i] = true
				leftover -= a.sizes[i]
				violated = true
			}
		}
		if !violated {
			for i, t := range a.tracks {
				if !frozen[i] {
					a.sizes[i] = rounder.take(t.fr)
				}
			}
			return
		}
	}
}

func (a *gridAxis) setOffsets() {
	a.offsets = make([]int, len(a.sizes))
	cursor := 0
	a.total = a.gaps
	for i, sz := range a.sizes {
		a.offsets[i] = cursor
		a.total += sz
		if !a.tracks[i].collapsed {
			cursor += sz + a.gap
		}
	}
}

// extent is the size of an item's area. The area has no collapsed tracks: those are the ones without an item.
func (a *gridAxis) extent(area trackSpan) int {
	last := area.start + area.span - 1
	return a.offsets[last] + a.sizes[last] - a.offsets[area.start]
}

func inFlowChildren(n *HostNode) []*HostNode {
	var flow []*HostNode
	for _, ch := range n.children {
		if ch.style.Position != PositionAbsolute {
			flow = append(flow, ch)
		}
	}
	return flow
}

func layoutGridChildren(parent *HostNode, childClip Rect, lp *layoutPass) {
	flow := inFlowChildren(parent)
	innerW, innerH := parent.contentRect.W, parent.contentRect.H
	g := layoutGrid(parent, flow, innerW, innerH)
	cols, rows := &g.cols, &g.rows

	for _, pl := range g.placements {
		ch := pl.node
		areaX := parent.contentRect.X + cols.offsets[pl.col.start] - parent.scrollX
		areaY := parent.contentRect.Y + rows.offsets[pl.row.start] - parent.scrollY
		areaW, areaH := cols.extent(pl.col), rows.extent(pl.row)

		availItemW := max(0, areaW-ch.style.Margin.Horizontal())
		availItemH := max(0, areaH-ch.style.Margin.Vertical())

		jAlign := ch.style.JustifySelf.OrDefault(parent.style.JustifyItems.OrDefault(AlignStretch))
		aAlign := ch.style.AlignSelf.OrDefault(parent.style.AlignItems.OrDefault(AlignStretch))

		var iw int
		if rw, ok := ch.style.Width.Resolve(availItemW); ok {
			iw = rw
		} else if jAlign == AlignStretch {
			iw = availItemW
		} else {
			iw, _ = measureIntrinsic(ch, availItemW, availItemH)
		}
		iw = ch.style.clampW(iw, availItemW)

		var ih int
		if rh, ok := ch.style.Height.Resolve(availItemH); ok {
			ih = rh
		} else if aAlign == AlignStretch {
			ih = availItemH
		} else {
			_, ih, _ = measureAtWidth(ch, iw, availItemH, 0)
		}
		ih = ch.style.clampH(ih, availItemH)

		ix := areaX + alignOffset(jAlign, areaW, iw, ch.style.Margin.Left, ch.style.Margin.Right)
		iy := areaY + alignOffset(aAlign, areaH, ih, ch.style.Margin.Top, ch.style.Margin.Bottom)

		layoutNode(ch, ix, iy, iw, ih, childClip, lp)
	}

	parent.contentW = cols.total
	parent.contentH = rows.total

	if len(flow) < len(parent.children) {
		layoutAbsoluteChildren(parent, childClip, lp)
	}
}

// itemNeed is the room ch takes along the axis, margins included: hi with its content laid out as it likes,
// lo at the least. An item with a minimum size of its own, or one that clips its content, has no automatic
// minimum. availW is the width of the grid or, along the rows, that of the item's area.
func (a *gridAxis) itemNeed(parent, ch *HostNode, availW, availH int, flex bool, mode measureMode) (lo, hi int, dependsH bool) {
	s := &ch.style
	axis := ch.axis(a.columns, mode).indefinite()
	if v, ok := axis.size.isFixedCells(); ok {
		v = axis.clamp(v, 0) + axis.margins()
		return v, v, false
	}
	innerW, innerH := max(0, availW-s.Margin.Horizontal()), max(0, availH-s.Margin.Vertical())
	autoMin := axis.min.IsAuto() && s.Overflow == OverflowVisible
	// While the columns are sized the rows have no height yet that a percentage could be a share of.
	var stash sizeStash
	stash.percentSizesAsAuto(ch, a.columns, true, false)
	if a.columns {
		if !flex || !a.sharesAvail() {
			hi, _, dependsH = measure(ch, innerW, innerH, mode)
		}
		if autoMin {
			lo = minContentWidth(ch)
		}
	} else {
		_, hi, dependsH = gridItemHeight(parent, ch, innerW, innerH, mode)
		if autoMin {
			lo = hi
			if flex || a.sharesAvail() {
				_, lo, _ = gridItemHeight(parent, ch, innerW, innerH, leastHeight)
			}
		}
	}
	stash.restore()
	return axis.clamp(lo, 0) + axis.margins(), axis.clamp(hi, 0) + axis.margins(), dependsH
}

func gridItemHeight(parent, ch *HostNode, cellW, maxH int, mode measureMode) (int, int, bool) {
	jAlign := ch.style.JustifySelf.OrDefault(parent.style.JustifyItems.OrDefault(AlignStretch))
	if jAlign == AlignStretch && ch.style.Width.IsAuto() {
		return measureAtWidth(ch, ch.style.clampW(cellW, cellW), maxH, mode)
	}
	w, h, d := measure(ch, cellW, maxH, mode)
	if w > cellW {
		return measureAtWidth(ch, w, maxH, mode)
	}
	return w, h, d
}

func measureGridIntrinsic(parent *HostNode, maxW, maxH int, definiteW, definiteH bool, mode measureMode) (int, int, bool) {
	g := newGridLayout(parent, inFlowChildren(parent), maxW, maxH, definiteW, definiteH, mode)
	if definiteH {
		return g.cols.total, maxH, g.dependsH
	}
	g.sizeRows(parent, maxH)
	return g.cols.total, g.rows.total, g.dependsH
}

// gridMinContentWidth is the sum of each column's narrowest width: fixed
// columns at their size, content-sized columns at their items' min-content.
func gridMinContentWidth(n *HostNode) int {
	s := &n.style
	placements, numCols, _ := placeGridItems(n, inFlowChildren(n), len(s.GridTemplateColumns), len(s.GridTemplateRows))
	cols := gridAxis{columns: true, definite: true, gap: s.effectiveColGap()}
	cols.setTracks(numCols, s.GridTemplateColumns, s.GridAutoColumns, placements)
	for i, def := range s.GridTemplateColumns {
		if def.repeat != trackRepeatNone {
			// Auto-fit/auto-fill collapses down to a single clamped column on narrow containers.
			cols.tracks[i] = resolvedTrack{}
		}
	}
	cols.addNeeds(placements, func(pl *gridPlacement, _ bool) (int, int, bool) {
		w := minContentContribution(pl.node)
		return w, w, false
	})
	cols.sizes = cols.minSizes(nil, true)
	cols.setOffsets()
	return cols.total
}
