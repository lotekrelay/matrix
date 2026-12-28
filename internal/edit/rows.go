package edit

import (
	"sort"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
)

// row is the part of a line that is shown in one row.
type row struct {
	start, end int
	line       int  // Index of the line.
	last       bool // The line ends in this row.
	seen       int  // Byte after the text that decided where this row and the ones before it end.
}

// shape is what the rows of a value depend on, other than the value.
type shape struct {
	width  int  // Cells that a row has. Zero does not wrap.
	single bool // The value is one line.
	mask   rune // As in Rules.
}

// layout is a value in rows. There is at least one. It is never changed.
type layout struct {
	shape
	value string
	rows  []row
}

// layoutOf returns the rows for c. It takes from the layout before it what is the same, so that a change to a long text
// costs little more than one to a short text: where a row ends depends only on what follows its start.
func layoutOf(c *content, s shape, old *layout) *layout {
	var prefix, suffix, shift int
	var known []row
	if old != nil && old.shape == s {
		if old.value == c.value {
			return old
		}
		prefix, suffix = common(old.value, c.value)
		known, shift = old.rows, len(c.value)-len(old.value)
	}

	// What comes after a character decides whether it ends there.
	keep := sort.Search(len(known), func(i int) bool { return known[i].seen+utf8.UTFMax > prefix })
	tail := sort.Search(len(known), func(i int) bool { return known[i].start+shift >= len(c.value)-suffix })
	tail = max(tail, keep)
	rows := make([]row, keep, max(len(known)+8, 1))
	copy(rows, known)

	at, line, seen := 0, 0, 0
	if keep > 0 {
		r := &rows[keep-1]
		at, line, seen = r.end, r.line, r.seen
		if r.last {
			at, line = c.afterBreak(r.end), line+1
		}
	}
	lineEnd := c.lineEnd(at)
	for {
		for tail < len(known) && known[tail].start+shift < at {
			tail++
		}
		if tail < len(known) && known[tail].start+shift == at {
			lines := line - known[tail].line
			for _, r := range known[tail:] {
				seen = max(seen, r.seen+shift)
				rows = append(rows, row{r.start + shift, r.end + shift, r.line + lines, r.last, seen})
			}
			break
		}
		end, read := s.rowEnd(c.value, at, lineEnd)
		r := row{start: at, end: end, line: line, last: end == lineEnd}
		if r.last {
			read = c.afterBreak(end)
			if read == end {
				read++ // Text that is added at the end belongs to this row.
			}
		}
		seen = max(seen, read)
		r.seen = seen
		rows = append(rows, r)
		at = end
		if r.last {
			at = c.afterBreak(end)
			if at == end {
				break
			}
			line, lineEnd = line+1, c.lineEnd(at)
		}
	}
	return &layout{shape: s, value: c.value, rows: rows}
}

// rowEnd returns where a row ends that starts at start, in a line that ends at end, and the byte after what it has read
// to tell. If the next row would start in the middle of a word, or with the space behind one, the row ends after the last
// space behind an earlier word. Every space has a place in some row, unlike in text that is only shown, since the caret
// can be before it, so a word that fills the row to its last cell goes to the next one with its space.
func (s shape) rowEnd(value string, start, end int) (rowEnd, read int) {
	if s.width <= 0 {
		return end, end
	}
	width, spaceEnd, word := 0, start, false
	at, rest := start, value[start:end]
	for state := -1; rest != ""; {
		var cluster string
		var w int
		cluster, rest, w, state = uni.NextCluster(rest, state)
		w = cellWidth(cluster, w, width, s.mask)
		space := s.mask == 0 && uni.ClassOf(cluster) == uni.WordSpace
		if at > start && width+w > s.width {
			if spaceEnd > start {
				return spaceEnd, at + len(cluster)
			}
			return at, at + len(cluster)
		}
		width += w
		at += len(cluster)
		if !space {
			word = true
		} else if word {
			spaceEnd = at
		}
	}
	return end, end
}

// find returns the index of the row that shows the caret at a place. Where a line wraps, that is the start of the next
// row.
func (l *layout) find(at int) int {
	return sort.Search(len(l.rows), func(i int) bool { return l.rows[i].start > at }) - 1
}

// first reports whether a line starts in row i.
func (l *layout) first(i int) bool {
	return i == 0 || l.rows[i-1].last
}
