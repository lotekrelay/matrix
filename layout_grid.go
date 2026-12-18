package matrix

import (
	"math"
	"slices"
)

type gridPlacement struct {
	node    *HostNode
	col     int
	row     int
	colSpan int
	rowSpan int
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
		placements[i] = gridPlacement{node: flow[i], col: c, row: r, colSpan: cs, rowSpan: rs}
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
	for i, ch := range flow {
		if placed[i] {
			continue
		}
		_, minLine, majSpan, minSpan := axisOf(ch)
		if minLine > 0 {
			minPos, minSpan := clampGridArea(minLine-1, minSpan)
			maj := 0
			for bMaj, _, ok := blockerAxis(maj, minPos, majSpan, minSpan); ok; bMaj, _, ok = blockerAxis(maj, minPos, majSpan, minSpan) {
				maj = bMaj + 1
			}
			placeAxis(i, maj, minPos, majSpan, minSpan)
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

type resolvedTrack struct {
	base      int
	maxLimit  int
	frWeight  float64
	intrinsic bool
	autoMax   bool
	collapsed bool
}

type autoRepeatRange struct {
	start   int
	end     int
	autoFit bool
}

func trackAutoRepeatMin(t GridTrack, avail int, definite bool) (int, bool) {
	switch t.kind {
	case trackKindCells:
		return resolveTrackLen(trackKindCells, t.value, avail), true
	case trackKindPct:
		if !definite {
			return 0, false
		}
		return resolveTrackLen(trackKindPct, t.value, avail), true
	case trackKindMinMax:
		switch t.minKind {
		case trackKindCells:
			return resolveTrackLen(trackKindCells, t.minVal, avail), true
		case trackKindPct:
			if definite {
				return resolveTrackLen(trackKindPct, t.minVal, avail), true
			}
		}
		switch t.maxKind {
		case trackKindCells:
			return resolveTrackLen(trackKindCells, t.maxVal, avail), true
		case trackKindPct:
			if definite {
				return resolveTrackLen(trackKindPct, t.maxVal, avail), true
			}
		}
	}
	return 0, false
}

func clampAutoRepeatTrack(t GridTrack, limit int) GridTrack {
	switch t.kind {
	case trackKindCells, trackKindPct:
		t.kind = trackKindCells
		t.value = float64(limit)
	case trackKindMinMax:
		if t.minKind == trackKindCells || t.minKind == trackKindPct {
			t.minKind = trackKindCells
			t.minVal = float64(limit)
		}
	}
	return t
}

func expandAutoRepeatTracks(templates []GridTrack, avail, gap int, definite bool) ([]GridTrack, autoRepeatRange) {
	repIdx := -1
	for i, t := range templates {
		if t.repeat != trackRepeatNone {
			repIdx = i
			break
		}
	}
	if repIdx < 0 {
		return templates, autoRepeatRange{}
	}

	fixedSum := 0
	otherCount := 0
	for i, t := range templates {
		if i == repIdx {
			continue
		}
		otherCount++
		if sz, ok := trackAutoRepeatMin(t, avail, definite); ok {
			fixedSum += sz
		}
	}

	rem := max(0, avail-fixedSum-otherCount*gap)
	t := templates[repIdx]
	unitMin, hasMin := trackAutoRepeatMin(t, avail, definite)

	rep := 1
	if avail > 0 && hasMin && unitMin > 0 && unitMin+gap > 0 {
		rep = min(maxGridTracks, max(1, (rem+gap)/(unitMin+gap)))
	}

	baseTrack := t
	baseTrack.repeat = trackRepeatNone
	if definite && avail > 0 && rep == 1 && hasMin && unitMin > rem {
		baseTrack = clampAutoRepeatTrack(baseTrack, rem)
	}

	out := make([]GridTrack, 0, len(templates)-1+rep)
	out = append(out, templates[:repIdx]...)
	for range rep {
		out = append(out, baseTrack)
	}
	for i := repIdx + 1; i < len(templates); i++ {
		tr := templates[i]
		tr.repeat = trackRepeatNone
		out = append(out, tr)
	}
	return out, autoRepeatRange{
		start:   repIdx,
		end:     repIdx + rep,
		autoFit: t.repeat == trackRepeatAutoFit,
	}
}

func collapseEmptyAutoFitTracks(tracks []resolvedTrack, rng autoRepeatRange, placements []gridPlacement, isCol bool) {
	if !rng.autoFit || rng.end <= rng.start {
		return
	}
	limit := min(rng.end, len(tracks))
	if limit <= rng.start {
		return
	}
	occupied := make([]bool, limit-rng.start)
	for _, pl := range placements {
		lo, hi := pl.row, pl.row+pl.rowSpan
		if isCol {
			lo, hi = pl.col, pl.col+pl.colSpan
		}
		for i := max(lo, rng.start); i < min(hi, limit); i++ {
			occupied[i-rng.start] = true
		}
	}
	for i := rng.start; i < limit; i++ {
		if !occupied[i-rng.start] {
			tracks[i] = resolvedTrack{maxLimit: 0, collapsed: true}
		}
	}
}

func activeGapCount(tracks []resolvedTrack, start, span int) int {
	active := 0
	end := min(len(tracks), start+span)
	for i := start; i < end; i++ {
		if !tracks[i].collapsed {
			active++
		}
	}
	return max(0, active-1)
}

func trackDefAt(templates []GridTrack, autoDef GridTrack, idx int) GridTrack {
	if idx < len(templates) {
		return templates[idx]
	}
	return autoDef
}

func resolveTrackLen(kind trackKind, val float64, avail int) int {
	switch kind {
	case trackKindCells:
		return max(0, int(math.Round(val)))
	case trackKindPct:
		if avail <= 0 {
			return 0
		}
		return max(0, int((val*float64(avail))/100.0))
	default:
		return 0
	}
}

func initTracks(count int, templates []GridTrack, autoDef GridTrack, avail int, definite bool) []resolvedTrack {
	tracks := make([]resolvedTrack, count)
	for i := 0; i < count; i++ {
		def := trackDefAt(templates, autoDef, i)
		rt := resolvedTrack{maxLimit: -1}
		kind := def.kind
		if !definite && kind == trackKindPct {
			kind = trackKindAuto
		}
		switch kind {
		case trackKindCells, trackKindPct:
			sz := resolveTrackLen(kind, def.value, avail)
			rt.base, rt.maxLimit = sz, sz
		case trackKindFr:
			rt.frWeight = def.value
		case trackKindMinMax:
			minKind := def.minKind
			maxKind := def.maxKind
			if !definite {
				if minKind == trackKindPct {
					minKind = trackKindAuto
				}
				if maxKind == trackKindPct {
					maxKind = trackKindAuto
				}
			}
			switch minKind {
			case trackKindCells, trackKindPct:
				rt.base = resolveTrackLen(minKind, def.minVal, avail)
			case trackKindAuto:
				rt.intrinsic = true
			}
			switch maxKind {
			case trackKindCells, trackKindPct:
				rt.maxLimit = max(rt.base, resolveTrackLen(maxKind, def.maxVal, avail))
			case trackKindFr:
				rt.frWeight = def.maxVal
			case trackKindAuto:
				rt.intrinsic = true
				rt.autoMax = true
			}
		default:
			rt.intrinsic = true
			rt.autoMax = true
		}
		tracks[i] = rt
	}
	return tracks
}

type trackContrib struct {
	start int
	span  int
	need  int
}

func resolveTracks(
	tracks []resolvedTrack,
	gap int,
	avail int,
	definiteAvail bool,
	stretch bool,
	spanContributions []trackContrib,
) []int {
	n := len(tracks)
	if n == 0 {
		return nil
	}

	for _, sc := range spanContributions {
		if sc.span != 1 || sc.start < 0 || sc.start >= n {
			continue
		}
		rt := &tracks[sc.start]
		if !rt.intrinsic {
			continue
		}
		need := sc.need
		if rt.maxLimit >= 0 && need > rt.maxLimit {
			need = rt.maxLimit
		}
		if need > rt.base {
			rt.base = need
		}
	}

	for _, sc := range spanContributions {
		if sc.span <= 1 || sc.start < 0 || sc.start+sc.span > n {
			continue
		}
		curSum := activeGapCount(tracks, sc.start, sc.span) * gap
		spansFlex := false
		for i := sc.start; i < sc.start+sc.span; i++ {
			if tracks[i].collapsed {
				continue
			}
			curSum += tracks[i].base
			if tracks[i].frWeight > 0 {
				spansFlex = true
			}
		}
		if spansFlex {
			continue
		}
		extra := sc.need - curSum
		for extra > 0 {
			growable := 0
			for i := sc.start; i < sc.start+sc.span; i++ {
				if !tracks[i].collapsed && tracks[i].intrinsic && (tracks[i].maxLimit < 0 || tracks[i].base < tracks[i].maxLimit) {
					growable++
				}
			}
			if growable == 0 {
				break
			}
			per := max(1, extra/growable)
			for i := sc.start; i < sc.start+sc.span && extra > 0; i++ {
				if tracks[i].collapsed || !tracks[i].intrinsic {
					continue
				}
				if tracks[i].maxLimit >= 0 && tracks[i].base >= tracks[i].maxLimit {
					continue
				}
				add := min(per, extra)
				if tracks[i].maxLimit >= 0 {
					add = min(add, tracks[i].maxLimit-tracks[i].base)
				}
				tracks[i].base += add
				extra -= add
			}
		}
	}

	sizes := make([]int, n)
	for i := range tracks {
		if !tracks[i].collapsed {
			sizes[i] = tracks[i].base
		}
	}

	free := math.MaxInt
	if definiteAvail {
		free = avail - activeGapCount(tracks, 0, n)*gap
		for _, sz := range sizes {
			free -= sz
		}
	}
	growTracks(sizes, free, func(i int) int {
		if tracks[i].collapsed || tracks[i].frWeight > 0 || tracks[i].maxLimit < 0 {
			return sizes[i]
		}
		return tracks[i].maxLimit
	})

	if !definiteAvail || avail <= 0 {
		return sizes
	}

	expandFlexibleTracks(tracks, sizes, gap, avail)

	if stretch {
		free = avail - activeGapCount(tracks, 0, n)*gap
		for _, sz := range sizes {
			free -= sz
		}
		growTracks(sizes, free, func(i int) int {
			if !tracks[i].collapsed && tracks[i].autoMax && tracks[i].frWeight <= 0 {
				return math.MaxInt
			}
			return sizes[i]
		})
	}
	return sizes
}

func growTracks(sizes []int, free int, limit func(i int) int) {
	for free > 0 {
		growable := 0
		for i := range sizes {
			if sizes[i] < limit(i) {
				growable++
			}
		}
		if growable == 0 {
			return
		}
		per := max(1, free/growable)
		for i := range sizes {
			if free == 0 {
				return
			}
			if lim := limit(i); sizes[i] < lim {
				add := min(per, lim-sizes[i], free)
				sizes[i] += add
				free -= add
			}
		}
	}
}

func sizeFlexibleTracksToContent(tracks []resolvedTrack, sizes []int, gap int, contribs []trackContrib) {
	frac, flexible := 0.0, false
	for i, rt := range tracks {
		if rt.frWeight > 0 {
			flexible = true
			frac = max(frac, float64(sizes[i])/max(rt.frWeight, 1))
		}
	}
	if !flexible {
		return
	}
	for _, sc := range contribs {
		if sc.start >= 0 && sc.span >= 1 && sc.start+sc.span <= len(tracks) {
			frac = max(frac, frSizeForSpan(tracks, sizes, sc.start, sc.span, sc.need-activeGapCount(tracks, sc.start, sc.span)*gap))
		}
	}
	for i, rt := range tracks {
		if rt.frWeight > 0 {
			sizes[i] = max(sizes[i], int(math.Ceil(frac*rt.frWeight-1e-9)))
		}
	}
}

func frSizeForSpan(tracks []resolvedTrack, sizes []int, start, span, space int) float64 {
	var inflexible []bool
	flexAt := func(i int) bool { return tracks[i].frWeight > 0 && (inflexible == nil || !inflexible[i-start]) }
	for {
		leftover, factors := float64(space), 0.0
		for i := start; i < start+span; i++ {
			if flexAt(i) {
				factors += tracks[i].frWeight
			} else {
				leftover -= float64(sizes[i])
			}
		}
		if factors == 0 {
			return 0
		}
		fr := leftover / max(factors, 1)
		restart := false
		for i := start; i < start+span; i++ {
			if flexAt(i) && fr*tracks[i].frWeight < float64(sizes[i]) {
				if inflexible == nil {
					inflexible = make([]bool, span)
				}
				inflexible[i-start] = true
				restart = true
			}
		}
		if !restart {
			return max(fr, 0)
		}
	}
}

func expandFlexibleTracks(tracks []resolvedTrack, sizes []int, gap, avail int) {
	n := len(tracks)
	totalGaps := activeGapCount(tracks, 0, n) * gap
	frozen := make([]bool, n)
	nonFlexSum := 0
	flexCount := 0
	for i, rt := range tracks {
		if rt.collapsed || rt.frWeight <= 0 {
			frozen[i] = true
			nonFlexSum += sizes[i]
		} else {
			flexCount++
		}
	}
	if flexCount == 0 {
		return
	}

	leftoverSpace := avail - totalGaps - nonFlexSum
	if leftoverSpace <= 0 {
		return
	}

	for {
		totalFr := 0.0
		for i, rt := range tracks {
			if !frozen[i] {
				totalFr += rt.frWeight
			}
		}
		if totalFr <= 0 {
			break
		}
		div := totalFr
		if div < 1.0 {
			div = 1.0
		}
		unit := float64(leftoverSpace) / div

		violated := false
		for i, rt := range tracks {
			if frozen[i] {
				continue
			}
			share := unit * rt.frWeight
			if share < float64(rt.base) {
				frozen[i] = true
				sizes[i] = rt.base
				leftoverSpace -= rt.base
				violated = true
			}
		}
		if !violated {
			distributed := 0
			for i, rt := range tracks {
				if frozen[i] {
					continue
				}
				alloc := int(math.Floor(unit * rt.frWeight))
				if alloc < rt.base {
					alloc = rt.base
				}
				sizes[i] = alloc
				distributed += alloc
			}
			if totalFr >= 1.0 {
				rem := leftoverSpace - distributed
				for i := range tracks {
					if rem <= 0 {
						break
					}
					if !frozen[i] {
						sizes[i]++
						rem--
					}
				}
			}
			break
		}
		if leftoverSpace <= 0 {
			break
		}
	}
}

func trackOffsets(sizes []int, tracks []resolvedTrack, gap int) ([]int, int) {
	if len(sizes) == 0 {
		return nil, 0
	}
	offs := make([]int, len(sizes))
	cursor := 0
	seenActive := false
	for i, sz := range sizes {
		if i < len(tracks) && tracks[i].collapsed {
			offs[i] = cursor
			continue
		}
		if seenActive {
			cursor += gap
		}
		offs[i] = cursor
		cursor += sz
		seenActive = true
	}
	return offs, cursor
}

func spanExtent(sizes []int, tracks []resolvedTrack, start, span, gap int) int {
	total := 0
	seenActive := false
	end := min(len(sizes), start+span)
	for i := start; i < end; i++ {
		if i < len(tracks) && tracks[i].collapsed {
			continue
		}
		if seenActive {
			total += gap
		}
		total += sizes[i]
		seenActive = true
	}
	return total
}

func layoutGridChildren(parent *HostNode, childClip Rect, lp *layoutPass) {
	var flow []*HostNode
	hasAbs := false
	for _, ch := range parent.children {
		if ch.style.Position == PositionAbsolute {
			hasAbs = true
		} else {
			flow = append(flow, ch)
		}
	}

	innerW := parent.contentRect.W
	innerH := parent.contentRect.H
	colGap := parent.style.effectiveColGap()
	rowGap := parent.style.effectiveRowGap()

	colDefs, colAutoRng := expandAutoRepeatTracks(parent.style.GridTemplateColumns, innerW, colGap, true)
	rowDefs, rowAutoRng := expandAutoRepeatTracks(parent.style.GridTemplateRows, innerH, rowGap, true)
	placements, numCols, numRows := placeGridItems(parent, flow, len(colDefs), len(rowDefs))

	colTracks := initTracks(numCols, colDefs, parent.style.GridAutoColumns, innerW, true)
	collapseEmptyAutoFitTracks(colTracks, colAutoRng, placements, true)
	floorFrColumns(colDefs, parent.style.GridAutoColumns, colTracks, placements, innerW)
	colContribs := make([]trackContrib, 0, len(placements))
	for _, pl := range placements {
		ch := pl.node
		needIntrinsic := false
		spansFlex := false
		for c := pl.col; c < pl.col+pl.colSpan && c < numCols; c++ {
			if colTracks[c].intrinsic {
				needIntrinsic = true
			}
			if pl.colSpan > 1 && colTracks[c].frWeight > 0 {
				spansFlex = true
			}
		}
		if !needIntrinsic || spansFlex {
			continue
		}
		cw, _ := gridItemContribW(ch, innerW, innerH)
		colContribs = append(colContribs, trackContrib{start: pl.col, span: pl.colSpan, need: cw})
	}
	colSizes := resolveTracks(colTracks, colGap, innerW, innerW > 0, true, colContribs)
	colOffsets, totalW := trackOffsets(colSizes, colTracks, colGap)

	rowTracks := initTracks(numRows, rowDefs, parent.style.GridAutoRows, innerH, true)
	collapseEmptyAutoFitTracks(rowTracks, rowAutoRng, placements, false)
	rowContribs := make([]trackContrib, 0, len(placements))
	for _, pl := range placements {
		ch := pl.node
		needIntrinsic := false
		spansFlex := false
		for r := pl.row; r < pl.row+pl.rowSpan && r < numRows; r++ {
			if rowTracks[r].intrinsic {
				needIntrinsic = true
			}
			if pl.rowSpan > 1 && rowTracks[r].frWeight > 0 {
				spansFlex = true
			}
		}
		if !needIntrinsic || spansFlex {
			continue
		}
		cellW := max(0, spanExtent(colSizes, colTracks, pl.col, pl.colSpan, colGap)-ch.style.Margin.Horizontal())
		chH, _ := gridItemContribH(parent, ch, cellW, innerH)
		rowContribs = append(rowContribs, trackContrib{start: pl.row, span: pl.rowSpan, need: chH})
	}
	rowSizes := resolveTracks(rowTracks, rowGap, innerH, innerH > 0, true, rowContribs)
	rowOffsets, totalH := trackOffsets(rowSizes, rowTracks, rowGap)

	for _, pl := range placements {
		ch := pl.node
		areaX := parent.contentRect.X + colOffsets[pl.col] - parent.scrollX
		areaY := parent.contentRect.Y + rowOffsets[pl.row] - parent.scrollY
		areaW := spanExtent(colSizes, colTracks, pl.col, pl.colSpan, colGap)
		areaH := spanExtent(rowSizes, rowTracks, pl.row, pl.rowSpan, rowGap)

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
		iw = clampDim(iw, ch.style.Width, ch.style.MinWidth, ch.style.MaxWidth, availItemW)

		var ih int
		if rh, ok := ch.style.Height.Resolve(availItemH); ok {
			ih = rh
		} else if aAlign == AlignStretch {
			ih = availItemH
		} else {
			_, ih, _ = measureAtWidth(ch, iw, availItemH)
		}
		ih = clampDim(ih, ch.style.Height, ch.style.MinHeight, ch.style.MaxHeight, availItemH)

		ix := areaX + alignOffset(jAlign, areaW, iw, ch.style.Margin.Left, ch.style.Margin.Right)
		iy := areaY + alignOffset(aAlign, areaH, ih, ch.style.Margin.Top, ch.style.Margin.Bottom)

		layoutNode(ch, ix, iy, iw, ih, childClip, lp)
	}

	parent.contentW = totalW
	parent.contentH = totalH

	if hasAbs {
		layoutAbsoluteChildren(parent, childClip, lp)
	}
}

func gridItemContribW(ch *HostNode, availW, availH int) (int, bool) {
	var cw int
	dependsH := false
	measureIt := func() {
		cw, _, dependsH = measure(ch, max(0, availW-ch.style.Margin.Horizontal()), max(0, availH-ch.style.Margin.Vertical()))
	}
	if fw, ok := ch.style.Width.isFixedCells(); ok {
		cw = fw
	} else if ch.style.Width.dependsOnParent() || ch.style.MinWidth.dependsOnParent() || ch.style.MaxWidth.dependsOnParent() {
		measureWithAuto(ch, true, false, measureIt)
	} else {
		measureIt()
	}
	return clampDim(cw, ch.style.Width.indefiniteAuto(), ch.style.MinWidth.indefiniteAuto(), ch.style.MaxWidth.indefiniteAuto(), availW) + ch.style.Margin.Horizontal(), dependsH
}

func gridItemContribH(parent, ch *HostNode, cellW, availH int) (int, bool) {
	var chH int
	dependsH := false
	measureIt := func() {
		_, chH, dependsH = gridItemHeight(parent, ch, cellW, max(0, availH-ch.style.Margin.Vertical()))
	}
	if fh, ok := ch.style.Height.isFixedCells(); ok {
		chH = fh
	} else if ch.style.Height.dependsOnParent() || ch.style.MinHeight.dependsOnParent() || ch.style.MaxHeight.dependsOnParent() {
		measureWithAuto(ch, false, true, measureIt)
	} else {
		measureIt()
	}
	return clampDim(chH, ch.style.Height.indefiniteAuto(), ch.style.MinHeight.indefiniteAuto(), ch.style.MaxHeight.indefiniteAuto(), availH) + ch.style.Margin.Vertical(), dependsH
}

func measureWithAuto(n *HostNode, autoW, autoH bool, fn func()) {
	savedW, savedH := n.style.Width, n.style.Height
	savedMinW, savedMaxW := n.style.MinWidth, n.style.MaxWidth
	savedMinH, savedMaxH := n.style.MinHeight, n.style.MaxHeight
	savedCache := n.measureCacheState
	if autoW {
		n.style.Width = n.style.Width.indefiniteAuto()
		n.style.MinWidth = n.style.MinWidth.indefiniteAuto()
		n.style.MaxWidth = n.style.MaxWidth.indefiniteAuto()
	}
	if autoH {
		n.style.Height = n.style.Height.indefiniteAuto()
		n.style.MinHeight = n.style.MinHeight.indefiniteAuto()
		n.style.MaxHeight = n.style.MaxHeight.indefiniteAuto()
	}
	n.measureCacheState = measureCacheState{}

	fn()

	n.style.Width, n.style.Height = savedW, savedH
	n.style.MinWidth, n.style.MaxWidth = savedMinW, savedMaxW
	n.style.MinHeight, n.style.MaxHeight = savedMinH, savedMaxH
	n.measureCacheState = savedCache
}

func gridItemHeight(parent, ch *HostNode, cellW, maxH int) (int, int, bool) {
	jAlign := ch.style.JustifySelf.OrDefault(parent.style.JustifyItems.OrDefault(AlignStretch))
	if jAlign == AlignStretch && ch.style.Width.IsAuto() {
		return measureAtWidth(ch, clampDim(cellW, ch.style.Width, ch.style.MinWidth, ch.style.MaxWidth, cellW), maxH)
	}
	w, h, d := measure(ch, cellW, maxH)
	if w > cellW {
		return measureAtWidth(ch, w, maxH)
	}
	return w, h, d
}

func measureGridIntrinsic(parent *HostNode, maxW, maxH int, definiteW, definiteH bool) (int, int, bool) {
	var flow []*HostNode
	for _, ch := range parent.children {
		if ch.style.Position != PositionAbsolute {
			flow = append(flow, ch)
		}
	}

	colGap := parent.style.effectiveColGap()
	rowGap := parent.style.effectiveRowGap()
	colDefs, colAutoRng := expandAutoRepeatTracks(parent.style.GridTemplateColumns, maxW, colGap, definiteW)
	rowDefs, rowAutoRng := expandAutoRepeatTracks(parent.style.GridTemplateRows, maxH, rowGap, definiteH)
	placements, numCols, numRows := placeGridItems(parent, flow, len(colDefs), len(rowDefs))
	dependsH := definiteH && tracksReadAvail(parent.style.GridTemplateRows, parent.style.GridAutoRows, numRows)

	colTracks := initTracks(numCols, colDefs, parent.style.GridAutoColumns, maxW, definiteW)
	collapseEmptyAutoFitTracks(colTracks, colAutoRng, placements, true)
	floorFrColumns(colDefs, parent.style.GridAutoColumns, colTracks, placements, maxW)
	colContribs := make([]trackContrib, 0, len(placements))
	for _, pl := range placements {
		ch := pl.node
		cw, chDependsH := gridItemContribW(ch, maxW, maxH)
		dependsH = dependsH || chDependsH
		colContribs = append(colContribs, trackContrib{start: pl.col, span: pl.colSpan, need: cw})
	}
	// Without a definite width the grid is as wide as its content, up to the
	// space available, instead of stretching fr columns to fill that space.
	var colSizes []int
	if !definiteW && maxW > 0 {
		contentTracks := slices.Clone(colTracks)
		colSizes = resolveTracks(contentTracks, colGap, maxW, false, false, colContribs)
		sizeFlexibleTracksToContent(contentTracks, colSizes, colGap, colContribs)
		if _, w := trackOffsets(colSizes, contentTracks, colGap); w > maxW {
			colSizes = nil
		}
	}
	if colSizes == nil {
		colSizes = resolveTracks(colTracks, colGap, maxW, maxW > 0, false, colContribs)
		if maxW <= 0 {
			sizeFlexibleTracksToContent(colTracks, colSizes, colGap, colContribs)
		}
	}
	_, totalW := trackOffsets(colSizes, colTracks, colGap)

	rowTracks := initTracks(numRows, rowDefs, parent.style.GridAutoRows, maxH, definiteH)
	collapseEmptyAutoFitTracks(rowTracks, rowAutoRng, placements, false)
	rowContribs := make([]trackContrib, 0, len(placements))
	for _, pl := range placements {
		ch := pl.node
		cellW := max(0, spanExtent(colSizes, colTracks, pl.col, pl.colSpan, colGap)-ch.style.Margin.Horizontal())
		chH, chDependsH := gridItemContribH(parent, ch, cellW, maxH)
		dependsH = dependsH || chDependsH
		rowContribs = append(rowContribs, trackContrib{start: pl.row, span: pl.rowSpan, need: chH})
	}
	rowSizes := resolveTracks(rowTracks, rowGap, maxH, false, false, rowContribs)
	sizeFlexibleTracksToContent(rowTracks, rowSizes, rowGap, rowContribs)
	_, totalH := trackOffsets(rowSizes, rowTracks, rowGap)
	return totalW, totalH, dependsH
}

// floorFrColumns gives each plain fr column the automatic minimum of its
// single-column items (CSS 1fr is minmax(auto, 1fr)), so a long word widens
// its column instead of breaking.
func floorFrColumns(templates []GridTrack, autoDef GridTrack, tracks []resolvedTrack, placements []gridPlacement, avail int) {
	for _, pl := range placements {
		if pl.colSpan != 1 || pl.col >= len(tracks) || tracks[pl.col].collapsed {
			continue
		}
		if trackDefAt(templates, autoDef, pl.col).kind != trackKindFr {
			continue
		}
		ch := pl.node
		need := rowItemMinWidth(ch, avail) + ch.style.Margin.Horizontal()
		tracks[pl.col].base = max(tracks[pl.col].base, need)
	}
}

// gridMinContentWidth is the sum of each column's narrowest width: fixed
// columns at their size, content-sized columns at their items' min-content.
func gridMinContentWidth(n *HostNode) int {
	var flow []*HostNode
	for _, ch := range n.children {
		if ch.style.Position != PositionAbsolute {
			flow = append(flow, ch)
		}
	}
	placements, numCols, _ := placeGridItems(n, flow, len(n.style.GridTemplateColumns), len(n.style.GridTemplateRows))
	if numCols == 0 {
		return 0
	}
	cols := make([]int, numCols)
	byContent := make([]bool, numCols)
	for i := range cols {
		def := trackDefAt(n.style.GridTemplateColumns, n.style.GridAutoColumns, i)
		if def.repeat != trackRepeatNone {
			// Auto-fit/auto-fill collapses down to a single clamped column on narrow containers.
			continue
		}
		switch def.kind {
		case trackKindCells:
			cols[i] = max(0, int(math.Round(def.value)))
		case trackKindMinMax:
			if def.minKind == trackKindCells {
				cols[i] = max(0, int(math.Round(def.minVal)))
			}
			byContent[i] = def.minKind == trackKindAuto
		case trackKindAuto, trackKindFr:
			byContent[i] = true
		}
	}
	for _, pl := range placements {
		if pl.colSpan == 1 && pl.col < numCols && byContent[pl.col] {
			cols[pl.col] = max(cols[pl.col], minContentContribution(pl.node))
		}
	}
	sum := (numCols - 1) * n.style.effectiveColGap()
	for _, c := range cols {
		sum += c
	}
	return sum
}

func tracksReadAvail(templates []GridTrack, autoDef GridTrack, count int) bool {
	reads := func(t GridTrack) bool {
		return t.repeat != trackRepeatNone ||
			t.kind == trackKindPct ||
			(t.kind == trackKindMinMax && (t.minKind == trackKindPct || t.maxKind == trackKindPct))
	}
	for i := 0; i < count && i < len(templates); i++ {
		if reads(templates[i]) {
			return true
		}
	}
	return count > len(templates) && reads(autoDef)
}
