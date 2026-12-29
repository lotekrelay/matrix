package edit

import (
	"sort"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
)

// row describes a single visual row representing byte range [start, end) of a logical line.
type row struct {
	start, end int
	line       int  // 0-based logical line index.
	last       bool // Reports whether the logical line ends in this row.
	seen       int  // Exclusive byte offset of the furthest lookahead read to break this or any earlier row.
}

// shape captures the non-content inputs that determine line wrapping.
type shape struct {
	width  int  // Wrap width in cells; 0 disables wrapping.
	single bool // Single-line mode.
	mask   rune // Mask rune from Rules.
}

// layout holds an immutable visual row layout for value under shape.
// rows always contains at least one entry.
type layout struct {
	shape
	value string
	rows  []row
}

// layoutOf computes the wrapped row layout for c under shape s, reusing unchanged
// prefix and suffix rows from old when the shape matches.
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

	// Leave a UTFMax margin so new bytes that combine with a row's final cluster trigger re-layout.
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
				read++ // Invalidate this final row if text is appended at EOF.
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

// rowEnd returns the byte offset where a wrapped row starting at start (within line [start, end))
// breaks, plus the exclusive byte offset read to determine that break.
// When a cluster overflows s.width, it breaks after the last whitespace run following a word if
// one exists, otherwise before the overflowing cluster. Unlike read-only text wrapping, trailing
// spaces are kept in the row so the caret can rest on them.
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

// find returns the row index containing byte offset at.
// At a soft-wrap boundary, it selects the start of the following row.
func (l *layout) find(at int) int {
	return sort.Search(len(l.rows), func(i int) bool { return l.rows[i].start > at }) - 1
}

// first reports whether row i begins a new logical line.
func (l *layout) first(i int) bool {
	return i == 0 || l.rows[i-1].last
}
