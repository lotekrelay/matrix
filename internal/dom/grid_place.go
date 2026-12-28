package dom

import (
	"slices"

	"github.com/lotekrelay/matrix/style"
)

// span is a number of tracks from start on.
type span struct{ start, count int }

// gridItem is a child of a grid and the area that it has.
type gridItem struct {
	node     *Node
	placed   bool
	col, row span
}

// occupancy is which cells of a grid are taken, as runs of columns for each row.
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
			o.runs = o.runs[:len(o.runs)+1] // With what it has had before, to use that again.
		} else {
			o.runs = append(o.runs, nil)
		}
	}
}

// lastRunBefore returns the index of the last run that starts before col, or -1.
func lastRunBefore(row []columnRun, col int) int {
	i, _ := slices.BinarySearchFunc(row, col, func(r columnRun, col int) int { return r.lo - col })
	return i - 1
}

// blocker returns a cell in the given area that is taken: of the last row that has one the last.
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

// placer places the children of a grid. It thinks in the axis along which children without a place fill the grid, the
// major one, and the other one, the minor one.
type placer struct {
	taken    occupancy
	byColumn bool // The major axis goes down the columns.
	dense    bool
	past     map[int]int // For a line of the minor axis, where the last item that only that line was given for ends.
}

// lines returns the lines that n is to start in, from 1, or 0 for any, and how many tracks it covers.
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

// put gives it an area and returns where that is on the major axis.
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

// place gives every item an area in a grid with a template of cols by rows, and returns how many columns and rows there
// are with those that it takes beyond the template.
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

	// First the items that have both a column and a row.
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

// placeOnLines places the items that only have a line of the minor axis. Unless the grid is dense, each goes past the
// ones that this has put on the same line.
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

// flow places the items that are left along the major axis, one after the other.
func (pl *placer) flow(items []gridItem, cols, rows int) {
	// The grid has space from the first item on for the one that reaches the furthest.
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

// nextFree returns the first free place for an area from the given one on, on lines that are end tracks long.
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
