package list

import "sort"

// blockSize is how many rows a [block] has.
const blockSize = 1024

// block is the heights of some rows next to each other.
type block struct {
	total int
	each  []int32 // Nil if each has as many lines as the unit.
}

// heights is how many lines each of many rows has. The rows are in blocks, so that a million rows of the same height
// take no memory of their own, and a row can get another height without the others being looked at.
type heights struct {
	count  int
	unit   int // Lines of a row that nothing else is known about.
	blocks []block
}

// newHeights returns the heights of count rows, each of unit lines.
func newHeights(count, unit int) *heights { return (&heights{unit: max(unit, 1)}).grow(count) }

// grow returns h with rows of its unit added up to count. The two share the heights that they have in common.
func (h *heights) grow(count int) *heights {
	next := &heights{count: count, unit: h.unit, blocks: make([]block, (count+blockSize-1)/blockSize)}
	copy(next.blocks, h.blocks)
	for i := h.count / blockSize; i < len(next.blocks); i++ {
		b := &next.blocks[i]
		b.total += (min(count, (i+1)*blockSize) - max(h.count, i*blockSize)) * h.unit
	}
	return next
}

// start returns the lines before row i, which may be the number of rows.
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

// of returns the height of row i.
func (h *heights) of(i int) int {
	if each := h.blocks[i/blockSize].each; each != nil {
		return int(each[i%blockSize])
	}
	return h.unit
}

// set gives row i another height.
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

// at returns the row that a line is in, or the closest one.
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

// group is the rows under a heading.
type group struct {
	title string
	first int // Its first row.
	lines int // Lines that this heading and those before it take up, with the space between groups.
}

// places is where rows and headings are, in lines from the top.
type places struct {
	*heights
	groups []group // Nil if there are no headings.
}

// groupOf returns the index of the group that a row is in.
func (p *places) groupOf(row int) int {
	return sort.Search(len(p.groups), func(i int) bool { return p.groups[i].first > row }) - 1
}

// before returns the lines of the headings above a row.
func (p *places) before(row int) int {
	if len(p.groups) == 0 {
		return 0
	}
	return p.groups[p.groupOf(row)].lines
}

// top returns the line that group g starts in.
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

// line returns the line that a row starts in.
func (p *places) line(row int) int { return p.start(row) + p.before(row) }

// row returns the row in a line, or for a heading the first row under it. It is -1 if there are none.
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

// total returns the number of lines.
func (p *places) total() int {
	total := p.start(p.count)
	if n := len(p.groups); n > 0 {
		total += p.groups[n-1].lines
	}
	return total
}
