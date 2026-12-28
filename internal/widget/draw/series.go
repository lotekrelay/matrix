package draw

import (
	"math"
	"math/bits"
	"slices"
)

// blockSize is how many values are looked at one by one before the index is of use.
const blockSize = 64

// series is the values of a [Plot], with an index of the extremes in any range of them, and what was made of them last.
type series struct {
	values []float64
	lo, hi float64 // The range of all finite values, which is empty if there are none.

	tree []extremes // A binary tree over blocks of values. The root is at 1, and the children of i at 2i and 2i+1.
	base int        // Where the leaves begin, or 0 without a tree.

	columns []column // The line in the last grid of dots that it was drawn in,
	height  int      // and how many rows that has.
}

// extremes is where the first, the last, the least and the greatest finite value of a range are, and how many finite
// ones there are. Without any, nothing else counts.
type extremes struct {
	first, last, least, greatest int
	count                        int
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// newSeries returns a series of a copy of values, since whoever has them may go on changing them.
func newSeries(values []float64) *series {
	s := &series{values: slices.Clone(values), lo: math.Inf(1), hi: math.Inf(-1)}
	if len(values) > blockSize {
		blocks := (len(values)-1)/blockSize + 1
		s.base = 1 << bits.Len(uint(blocks-1))
		s.tree = make([]extremes, 2*s.base)
		for i := range blocks {
			s.tree[s.base+i] = s.scan(i*blockSize, min(len(values), (i+1)*blockSize))
		}
		for i := s.base - 1; i > 0; i-- {
			s.tree[i] = s.join(s.tree[2*i], s.tree[2*i+1])
		}
	}
	if all := s.find(0, len(values)); all.count > 0 {
		s.lo, s.hi = s.values[all.least], s.values[all.greatest]
	}
	return s
}

// has reports whether s is made of values. A NaN is the same as itself.
func (s *series) has(values []float64) bool {
	return slices.EqualFunc(s.values, values, func(a, b float64) bool {
		return a == b || math.Float64bits(a) == math.Float64bits(b)
	})
}

// scan returns the extremes from first up to end by looking at every value.
func (s *series) scan(first, end int) (e extremes) {
	for i := first; i < end; i++ {
		v := s.values[i]
		if !isFinite(v) {
			continue
		}
		if e.count == 0 {
			e.first, e.least, e.greatest = i, i, i
		}
		if v < s.values[e.least] {
			e.least = i
		}
		if v > s.values[e.greatest] {
			e.greatest = i
		}
		e.last = i
		e.count++
	}
	return e
}

// join returns the extremes of two ranges, of which a comes first.
func (s *series) join(a, b extremes) extremes {
	switch {
	case b.count == 0:
		return a
	case a.count == 0:
		return b
	}
	if s.values[b.least] < s.values[a.least] {
		a.least = b.least
	}
	if s.values[b.greatest] > s.values[a.greatest] {
		a.greatest = b.greatest
	}
	a.last = b.last
	a.count += b.count
	return a
}

// find returns the extremes from first up to end, both of which are inside of the values.
func (s *series) find(first, end int) extremes {
	if end-first <= blockSize || s.base == 0 {
		return s.scan(first, end)
	}
	// Whole blocks come from the tree, and what is left over at both ends is looked at.
	i, j := (first+blockSize-1)/blockSize, end/blockSize
	left, right := s.scan(first, i*blockSize), s.scan(j*blockSize, end)
	for i, j = i+s.base, j+s.base; i < j; i, j = i/2, j/2 {
		if i&1 != 0 {
			left = s.join(left, s.tree[i])
			i++
		}
		if j&1 != 0 {
			j--
			right = s.join(s.tree[j], right)
		}
	}
	return s.join(left, right)
}

// position returns where value i is in a grid of w by h dots. Without a finite value ok is false, and y does not count.
func (s *series) position(i, w, h int) (x, y float64, ok bool) {
	x = float64(w-1) * float64(i) / float64(max(1, len(s.values)-1))
	v := s.values[i]
	if !isFinite(v) {
		return x, 0, false
	}
	if s.lo == s.hi {
		return x, float64(h / 2), true
	}
	// Halves, as the whole range may be more than a float64 holds.
	return x, float64(h-1) * ((s.hi/2 - v/2) / (s.hi/2 - s.lo/2)), true
}

// trace calls point for the points of the line in a grid of w by h dots, from left to right. The line does not lead to
// a point with start.
func (s *series) trace(w, h int, point func(x, y float64, start bool)) {
	switch {
	case w <= 0 || h <= 0:
	case len(s.values) > 4*w:
		s.traceDense(w, h, point)
	default:
		s.traceSparse(w, h, point)
	}
}

// traceDense is trace for many values per column. The first, the least, the greatest and the last one of each draw the
// same line as all of them.
func (s *series) traceDense(w, h int, point func(x, y float64, start bool)) {
	previous, first := -1, 0
	for col := range w {
		end := len(s.values)
		if col < w-1 {
			end = columnEnd(col, w, end)
		}
		e := s.find(first, end)
		first = end
		if e.count == 0 {
			continue
		}
		for _, i := range [...]int{e.first, min(e.least, e.greatest), max(e.least, e.greatest), e.last} {
			if i <= previous {
				continue
			}
			between := i - previous - 1 // Values that are left out. If any of them is a gap, the line has one.
			start := previous < 0 || between > 0 && s.find(previous+1, i).count != between
			x, y, _ := s.position(i, w, h)
			point(x, y, start)
			previous = i
		}
	}
}

// columnEnd returns the first of n values that is nearer to column col+1 of w than to col.
func columnEnd(col, w, n int) int {
	hi, lo := bits.Mul(uint(2*col+1), uint(n-1))
	quotient, rest := bits.Div(hi, lo, uint(2*(w-1)))
	if rest != 0 {
		quotient++
	}
	return int(quotient)
}

// traceSparse is trace for few values. The line between two that are far apart is a curve that goes no higher and no
// lower than they are, and that is level wherever the values turn.
func (s *series) traceSparse(w, h int, point func(x, y float64, start bool)) {
	const step = 2 // Dots from one point of a curve to the next.
	var x0, y0, before float64
	run := 0
	for i := range s.values {
		x, y, ok := s.position(i, w, h)
		if !ok {
			run = 0
			continue
		}
		if run > 0 && x-x0 > step {
			rise := y - y0
			from, to := rise, rise
			if run > 1 {
				from = slope(before, rise)
			}
			if i+1 < len(s.values) {
				if _, next, ok := s.position(i+1, w, h); ok {
					to = slope(rise, next-y)
				}
			}
			steps := int(math.Ceil((x - x0) / step))
			for k := 1; k < steps; k++ {
				t := float64(k) / float64(steps)
				point(x0+t*(x-x0), y0+t*(from+t*(3*rise-2*from-to+t*(from+to-2*rise))), false)
			}
		}
		point(x, y, run == 0)
		before, x0, y0 = y-y0, x, y
		run++
	}
}

// slope returns the slope of a curve between a piece that rises by a and one that rises by b.
func slope(a, b float64) float64 {
	if a*b <= 0 {
		return 0
	}
	return 2 * a * b / (a + b)
}

// stretch is the dots of a column from top to bottom. It is empty if bottom is less than top.
type stretch struct{ top, bottom int }

// column is what the line covers of a column of dots. It has several stretches if the values have gaps there.
type column struct {
	stretch
	before []stretch
}

// grid returns the line in a grid of w by h dots, column by column.
func (s *series) grid(w, h int) []column {
	if len(s.columns) == w && s.height == h {
		return s.columns
	}
	none := stretch{h, -1}
	cols := make([]column, max(w, 0))
	for i := range cols {
		cols[i].stretch = none
	}
	mark := func(x, y int) { cols[x].top, cols[x].bottom = min(cols[x].top, y), max(cols[x].bottom, y) }
	var x0, y0 int
	s.trace(w, h, func(x, y float64, start bool) {
		x1, y1 := int(math.Round(x)), int(math.Round(y))
		if start || x0 == x1 {
			if c := &cols[x1]; start && c.bottom >= 0 {
				c.before = append(c.before, c.stretch)
				c.stretch = none
			}
			mark(x1, y1)
		} else {
			across, down := x1-x0, y1-y0
			steps := max(across, down, -down)
			for i := 1; i <= steps; i++ {
				mark(x0+(across*i+steps/2)/steps, y0+int(math.Round(float64(down*i)/float64(steps))))
			}
		}
		x0, y0 = x1, y1
	})
	s.columns, s.height = cols, h
	return cols
}
