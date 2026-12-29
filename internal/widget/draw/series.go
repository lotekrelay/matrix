package draw

import (
	"math"
	"math/bits"
	"slices"
)

// blockSize is the number of values per leaf in the range-extrema segment tree.
// Ranges shorter than blockSize are scanned linearly.
const blockSize = 64

// series stores a [Plot]'s data along with a range-extrema index and the most
// recently rasterized dot-grid cache.
type series struct {
	values []float64
	lo, hi float64 // min and max finite values; lo > hi when no values are finite

	tree []extremes // 1-indexed binary segment tree over blockSize chunks (children at 2i, 2i+1)
	base int        // leaf offset in tree, or 0 when no tree is built

	columns []column // cached dot-grid columns from the last grid call
	height  int      // dot height corresponding to columns
}

// extremes records the indices of the first, last, minimum, and maximum finite
// values in a range, along with the count of finite values. Index fields are
// only valid when count > 0.
type extremes struct {
	first, last, least, greatest int
	count                        int
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// newSeries clones values so later caller mutations do not invalidate the index,
// builds the range-extrema tree when needed, and computes the overall finite range.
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

// has reports whether s holds the same values, comparing NaNs by bit pattern.
func (s *series) has(values []float64) bool {
	return slices.EqualFunc(s.values, values, func(a, b float64) bool {
		return a == b || math.Float64bits(a) == math.Float64bits(b)
	})
}

// scan computes the extremes of s.values[first:end] linearly.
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

// join merges the extremes of two adjacent ranges where a precedes b.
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

// find returns the extremes of s.values[first:end].
func (s *series) find(first, end int) extremes {
	if end-first <= blockSize || s.base == 0 {
		return s.scan(first, end)
	}
	// Query complete blocks from the segment tree and scan partial edge blocks linearly.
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

// position maps value index i onto a w-by-h coordinate grid. If s.values[i] is
// non-finite, ok is false and y is 0.
func (s *series) position(i, w, h int) (x, y float64, ok bool) {
	x = float64(w-1) * float64(i) / float64(max(1, len(s.values)-1))
	v := s.values[i]
	if !isFinite(v) {
		return x, 0, false
	}
	if s.lo == s.hi {
		return x, float64(h / 2), true
	}
	// Halve terms before subtracting so hi - lo cannot overflow float64.
	return x, float64(h-1) * ((s.hi/2 - v/2) / (s.hi/2 - s.lo/2)), true
}

// trace emits polyline vertices from left to right within a w-by-h grid.
// When start is true, the vertex begins a new disconnected segment (such as at
// the start of the series or after a non-finite gap).
func (s *series) trace(w, h int, point func(x, y float64, start bool)) {
	switch {
	case w <= 0 || h <= 0:
	case len(s.values) > 4*w:
		s.traceDense(w, h, point)
	default:
		s.traceSparse(w, h, point)
	}
}

// traceDense downsamples dense series by emitting at most four points per
// column (first, min, max, and last), preserving the exact visual envelope.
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
			between := i - previous - 1 // Break the polyline if any skipped value is non-finite.
			start := previous < 0 || between > 0 && s.find(previous+1, i).count != between
			x, y, _ := s.position(i, w, h)
			point(x, y, start)
			previous = i
		}
	}
}

// columnEnd returns the first index among n values that maps closer to column
// col+1 than to col in a w-column grid, using double-width arithmetic to avoid
// overflow.
func columnEnd(col, w, n int) int {
	hi, lo := bits.Mul(uint(2*col+1), uint(n-1))
	quotient, rest := bits.Div(hi, lo, uint(2*(w-1)))
	if rest != 0 {
		quotient++
	}
	return int(quotient)
}

// traceSparse traces sparse series, interpolating wide gaps between adjacent
// points with a monotone cubic Hermite curve that does not overshoot local
// extrema.
func (s *series) traceSparse(w, h int, point func(x, y float64, start bool)) {
	const step = 2 // maximum horizontal spacing in dots between interpolated curve vertices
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

// slope returns the monotone tangent between adjacent deltas a and b (harmonic
// mean when signs match, zero at local extrema).
func slope(a, b float64) float64 {
	if a*b <= 0 {
		return 0
	}
	return 2 * a * b / (a + b)
}

// stretch is an inclusive vertical range [top, bottom] of dot rows in a column.
// A stretch with bottom < top is empty.
type stretch struct{ top, bottom int }

// column stores the vertical dot stretches covered by the series line in a
// single dot column. Disconnected segments in the same column are recorded in
// before.
type column struct {
	stretch
	before []stretch
}

// grid rasterizes the series line into a w-by-h dot grid, caching the result
// for the last requested dimensions.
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
