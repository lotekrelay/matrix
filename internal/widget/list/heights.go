package list

import "sort"

// blockSize is the number of rows covered by each [block].
const blockSize = 1024

// block stores the total and optional per-row heights for up to blockSize contiguous rows.
type block struct {
	total int
	each  []int32 // Nil when every row in the block has the default unit height.
}

// heights tracks line heights for a sequence of rows in fixed-size blocks.
// Uniform-height blocks allocate no per-row slice, and updating a row updates
// only its block total.
type heights struct {
	count  int
	unit   int // Default height in lines for unmeasured rows.
	blocks []block
}

// newHeights allocates a [heights] table for count rows with default height unit.
func newHeights(count, unit int) *heights { return (&heights{unit: max(unit, 1)}).grow(count) }

// grow returns a copy of h extended to count rows using h.unit, sharing existing block slices.
func (h *heights) grow(count int) *heights {
	next := &heights{count: count, unit: h.unit, blocks: make([]block, (count+blockSize-1)/blockSize)}
	copy(next.blocks, h.blocks)
	for i := h.count / blockSize; i < len(next.blocks); i++ {
		b := &next.blocks[i]
		b.total += (min(count, (i+1)*blockSize) - max(h.count, i*blockSize)) * h.unit
	}
	return next
}

// start returns the cumulative line offset before row i (i may equal h.count).
func (h *heights) start(i int) (line int) {
	at := i / blockSize
	for _, b := range h.blocks[:at] {
		line += b.total
	}
	rest := i % blockSize
	if rest == 0 {
		return line
	}
	each := h.blocks[at].each
	if each == nil {
		return line + rest*h.unit
	}
	for _, n := range each[:rest] {
		line += int(n)
	}
	return line
}

// of returns the height in lines of row i.
func (h *heights) of(i int) int {
	if each := h.blocks[i/blockSize].each; each != nil {
		return int(each[i%blockSize])
	}
	return h.unit
}

// set updates the height of row i to lines.
func (h *heights) set(i, lines int) {
	b := &h.blocks[i/blockSize]
	if b.each == nil {
		b.each = make([]int32, blockSize)
		for j := range b.each {
			b.each[j] = int32(h.unit)
		}
	}
	b.total += lines - int(b.each[i%blockSize])
	b.each[i%blockSize] = int32(lines)
}

// at returns the row containing line, clamped to the valid row range (or -1 if empty).
func (h *heights) at(line int) int {
	line = max(line, 0)
	for i, b := range h.blocks {
		if line >= b.total {
			line -= b.total
			continue
		}
		if b.each == nil {
			return i*blockSize + line/h.unit
		}
		for j, n := range b.each {
			if line -= int(n); line < 0 {
				return i*blockSize + j
			}
		}
	}
	return h.count - 1
}

// group describes a contiguous range of rows under an optional heading.
type group struct {
	title string
	first int // Index of the group's first row.
	lines int // Cumulative lines consumed by headings and inter-group gaps up through this group.
}

// places maps between row indices and line offsets, accounting for group headings and gaps.
type places struct {
	*heights
	groups []group // Nil when ungrouped.
}

// groupOf returns the group index containing row.
func (p *places) groupOf(row int) int {
	return sort.Search(len(p.groups), func(i int) bool { return p.groups[i].first > row }) - 1
}

// before returns the cumulative heading and gap lines preceding row.
func (p *places) before(row int) int {
	if len(p.groups) == 0 {
		return 0
	}
	return p.groups[p.groupOf(row)].lines
}

// top returns the starting line offset of group g, or the total line count when g == len(p.groups).
func (p *places) top(g int) int {
	if g == len(p.groups) {
		return p.total()
	}
	top := p.start(p.groups[g].first)
	if g > 0 {
		top += p.groups[g-1].lines
	}
	return top
}

// line returns the starting line offset of row.
func (p *places) line(row int) int { return p.start(row) + p.before(row) }

// row returns the row at line, mapping headings to their first row, or -1 when empty.
func (p *places) row(line int) int {
	if p.count == 0 || len(p.groups) == 0 {
		return p.at(line)
	}
	g := max(sort.Search(len(p.groups), func(i int) bool { return p.top(i) > line })-1, 0)
	last := p.count - 1
	if g+1 < len(p.groups) {
		last = p.groups[g+1].first - 1
	}
	return min(max(p.at(line-p.groups[g].lines), p.groups[g].first), last)
}

// total returns the total height in lines, including all headings and gaps.
func (p *places) total() int {
	total := p.start(p.count)
	if n := len(p.groups); n > 0 {
		total += p.groups[n-1].lines
	}
	return total
}
