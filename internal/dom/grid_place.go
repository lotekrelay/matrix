package dom

import (
	"slices"

	"github.com/lotekrelay/matrix/style"
)

// span is a contiguous range of grid tracks starting at start.
type span struct{ start, count int }

// gridItem pairs a grid child with its placed column and row spans.
type gridItem struct {
	node     *Node
	placed   bool
	col, row span
}

// occupancy tracks occupied grid cells as sorted half-open column intervals per row.
type occupancy struct {
	cols, rows int
	runs       [][]columnRun
}

type columnRun struct{ lo, hi int }

func (o *occupancy) reset(cols, rows int) {
	o.cols, o.rows = max(1, cols), max(0, rows)
	for i := range o.runs {
		o.runs[i] = o.runs[i][:0]
	}
	o.runs = o.runs[:0]
	o.ensure(o.cols, o.rows)
}

func (o *occupancy) ensure(cols, rows int) {
	o.cols, o.rows = max(o.cols, cols), max(o.rows, rows)
	for len(o.runs) < rows {
		if len(o.runs) < cap(o.runs) {
			o.runs = o.runs[:len(o.runs)+1] // Reuse previously allocated row slice capacity.
		} else {
			o.runs = append(o.runs, nil)
		}
	}
}

// lastRunBefore returns the index of the last run starting before col, or -1.
func lastRunBefore(row []columnRun, col int) int {
	i, _ := slices.BinarySearchFunc(row, col, func(r columnRun, col int) int { return r.lo - col })
	return i - 1
}

// blocker returns the last occupied cell (highest row, then highest column) intersecting the area.
func (o *occupancy) blocker(col, row, cols, rows int) (atCol, atRow int, ok bool) {
	end := col + cols
	for r := min(row+rows, len(o.runs)) - 1; r >= row; r-- {
		runs := o.runs[r]
		if i := lastRunBefore(runs, end); i >= 0 && runs[i].hi > col {
			return min(runs[i].hi, end) - 1, r, true
		}
	}
	return 0, 0, false
}

func (o *occupancy) mark(col, row, cols, rows int) {
	o.ensure(col+cols, row+rows)
	for r := row; r < row+rows; r++ {
		runs := o.runs[r]
		run := columnRun{col, col + cols}
		first := lastRunBefore(runs, run.lo)
		if first < 0 || runs[first].hi < run.lo {
			first++
		}
		last := first
		for ; last < len(runs) && runs[last].lo <= run.hi; last++ {
			run.lo, run.hi = min(run.lo, runs[last].lo), max(run.hi, runs[last].hi)
		}
		if last == first {
			runs = slices.Insert(runs, first, run)
		} else {
			runs[first] = run
			runs = slices.Delete(runs, first+1, last)
		}
		o.runs[r] = runs
	}
}

func clampSpan(count int) int { return min(max(1, count), maxTracks) }

func clampArea(start, count int) (int, int) {
	if start >= maxTracks {
		return maxTracks - 1, 1
	}
	return start, min(count, maxTracks-start)
}

// placer assigns grid areas to items in terms of a major auto-flow axis and a minor axis.
type placer struct {
	taken    occupancy
	byColumn bool // Major axis runs down columns rather than across rows.
	dense    bool
	past     map[int]int // Major-axis cursor per minor line for non-dense placement.
}

// lines returns n's 1-based major/minor start lines (0 for auto) and clamped track spans.
func (pl *placer) lines(n *Node) (major, minor, majorSpan, minorSpan int) {
	s := n.look.style
	cols, rows := clampSpan(s.ColumnSpan), clampSpan(s.RowSpan)
	if pl.byColumn {
		return s.GridRow, s.GridColumn, rows, cols
	}
	return s.GridColumn, s.GridRow, cols, rows
}

func (pl *placer) blocker(major, minor, majorSpan, minorSpan int) (atMajor, atMinor int, ok bool) {
	if pl.byColumn {
		col, row, ok := pl.taken.blocker(minor, major, minorSpan, majorSpan)
		return row, col, ok
	}
	return pl.taken.blocker(major, minor, majorSpan, minorSpan)
}

// put records the item's clamped grid area in taken and returns its major-axis span.
func (pl *placer) put(it *gridItem, major, minor, majorSpan, minorSpan int) (start, count int) {
	major, majorSpan = clampArea(major, majorSpan)
	minor, minorSpan = clampArea(minor, minorSpan)
	it.placed = true
	it.col, it.row = span{major, majorSpan}, span{minor, minorSpan}
	if pl.byColumn {
		it.col, it.row = it.row, it.col
	}
	pl.taken.mark(it.col.start, it.row.start, it.col.count, it.row.count)
	return major, majorSpan
}

// place assigns areas to all items in a cols-by-rows template grid and returns the final
// column and row counts including implicit tracks.
func (pl *placer) place(items []gridItem, s *style.Style, cols, rows int) (numCols, numRows int) {
	if len(items) == 0 {
		return cols, rows
	}
	pl.byColumn = s.GridAutoFlow == style.Column || s.GridAutoFlow == style.ColumnReverse
	pl.dense = s.GridDense == style.On
	if pl.byColumn {
		rows = max(rows, 1)
	} else {
		cols = max(cols, 1)
	}
	pl.taken.reset(cols, rows)

	// Place items with explicit column and row positions first.
	for i := range items {
		major, minor, majorSpan, minorSpan := pl.lines(items[i].node)
		if major > 0 && minor > 0 {
			pl.put(&items[i], major-1, minor-1, majorSpan, minorSpan)
		}
	}
	pl.placeOnLines(items)
	pl.flow(items, cols, rows)
	return max(pl.taken.cols, cols), max(pl.taken.rows, rows)
}

// placeOnLines places items with an explicit minor line only.
// In sparse mode, each item advances past earlier placements on the same line.
func (pl *placer) placeOnLines(items []gridItem) {
	clear(pl.past)
	for i := range items {
		it := &items[i]
		_, line, majorSpan, minorSpan := pl.lines(it.node)
		if it.placed || line <= 0 {
			continue
		}
		minor, minorSpan := clampArea(line-1, minorSpan)
		major := pl.past[minor]
		for {
			at, _, ok := pl.blocker(major, minor, majorSpan, minorSpan)
			if !ok {
				break
			}
			major = at + 1
		}
		major, majorSpan = pl.put(it, major, minor, majorSpan, minorSpan)
		if !pl.dense {
			if pl.past == nil {
				pl.past = make(map[int]int)
			}
			pl.past[minor] = major + majorSpan
		}
	}
}

// flow places remaining items sequentially along the major axis.
func (pl *placer) flow(items []gridItem, cols, rows int) {
	// Ensure the major-axis extent accommodates the widest unplaced item from the start.
	furthest := 0
	for i := range items {
		if items[i].placed {
			continue
		}
		line, _, count, _ := pl.lines(items[i].node)
		start := 0
		if line > 0 {
			start, count = clampArea(line-1, count)
		}
		furthest = max(furthest, start+count)
	}

	atMajor, atMinor := 0, 0
	for i := range items {
		it := &items[i]
		if it.placed {
			continue
		}
		line, _, majorSpan, minorSpan := pl.lines(it.node)
		end := max(pl.taken.cols, cols, furthest)
		if pl.byColumn {
			end = max(pl.taken.rows, rows, furthest)
		}
		major, minor := atMajor, atMinor
		if pl.dense {
			major, minor = 0, 0
		}
		if line > 0 {
			var from int
			from, majorSpan = clampArea(line-1, majorSpan)
			if from < major {
				minor++
			}
			major = from
			for {
				_, at, ok := pl.blocker(major, minor, majorSpan, minorSpan)
				if !ok {
					break
				}
				minor = at + 1
			}
		} else {
			major, minor = pl.nextFree(major, minor, majorSpan, minorSpan, end)
		}
		start, count := pl.put(it, major, minor, majorSpan, minorSpan)
		if pl.dense {
			continue
		}
		atMajor, atMinor = start+count, minor
		if atMajor >= end {
			atMajor, atMinor = 0, minor+1
		}
	}
}

// nextFree finds the first unoccupied area of size majorSpan-by-minorSpan starting at
// (major, minor), wrapping major lines at end.
func (pl *placer) nextFree(major, minor, majorSpan, minorSpan, end int) (atMajor, atMinor int) {
	for {
		if major+majorSpan <= end {
			at, _, ok := pl.blocker(major, minor, majorSpan, minorSpan)
			if !ok {
				return major, minor
			}
			major = at
		}
		major++
		if major+majorSpan > end {
			major = 0
			minor++
		}
	}
}
