package content

import (
	"maps"
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/typeset"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// extra is a persistent binary segment tree indexed by line sequence number, storing
// the count of extra wrapped rows beyond 1 per line. A nil subtree represents lines
// that take a single row or have not yet been measured.
type extra struct {
	left, right *extra
	rows        int
}

func (e *extra) total() int {
	if e == nil {
		return 0
	}
	return e.rows
}

func joinExtra(left, right *extra) *extra {
	if left == nil && right == nil {
		return nil
	}
	return &extra{left, right, left.total() + right.total()}
}

// with returns a new tree over [0, size) with line set to rows extra rows.
func (e *extra) with(size, line, rows int) *extra {
	switch {
	case e == nil && rows == 0:
		return nil
	case size == 1 && e.total() == rows:
		return e
	case size == 1 && rows == 0:
		return nil
	case size == 1:
		return &extra{rows: rows}
	}
	var left, right *extra
	if e != nil {
		left, right = e.left, e.right
	}
	if half := size / 2; line < half {
		left = left.with(half, line, rows)
	} else {
		right = right.with(half, line-half, rows)
	}
	if e != nil && left == e.left && right == e.right {
		return e
	}
	return joinExtra(left, right)
}

// without returns a new tree with entries in [lo, hi) cleared.
func (e *extra) without(size, lo, hi int) *extra {
	if e == nil || lo >= hi || lo >= size || hi <= 0 {
		return e
	}
	if lo <= 0 && hi >= size {
		return nil
	}
	half := size / 2
	return joinExtra(e.left.without(half, lo, hi), e.right.without(half, lo-half, hi-half))
}

// logLine caches parsed spans and measured dimensions for a single log line.
type logLine struct {
	spans []text.Span
	text  string
	width int // unwrapped display width in cells
	rows  int // wrapped height in rows (0 when invalidated)
}

// readLine parses raw into spans and measures its unwrapped width without applying wrap layout.
func readLine(raw string, ansi bool) *logLine {
	raw = strings.TrimRight(raw, "\r\n")
	if strings.IndexByte(raw, '\n') >= 0 {
		raw = strings.ReplaceAll(raw, "\n", " ")
	}
	l := &logLine{rows: 1}
	if ansi {
		l.spans = text.Parse(raw)
		l.text = plain(l.spans)
		for i := range l.spans {
			if span := &l.spans[i]; span.Link != "" && span.Underline == style.UnderlineAuto {
				span.Underline = style.UnderlineSingle // visually mark clickable ANSI hyperlinks
			}
		}
	} else if l.text = text.Strip(raw); l.text != "" {
		l.spans = []text.Span{{Text: l.text}}
	}
	l.width = typeset.MaxWidth(l.spans)
	return l
}

// anchor pins a viewport position to a specific line and byte offset so scrolling
// remains stable across line drops and re-wrapping above it.
type anchor struct {
	line   int // stable line sequence number
	offset int // byte offset where the anchored wrapped row begins
}

// layout captures the settings that affect line parsing and wrapping.
type layout struct {
	ansi  bool
	wrap  style.TextWrap // wrap mode, or [style.WrapNone]
	width int            // available cell width when wrapping
}

// wraps tracks wrapped row heights and cached parsed lines for a [Stream].
// Unmeasured lines default to 1 row so operations stay independent of total log length.
type wraps struct {
	layout
	log    *history
	size   int // power-of-two capacity of the extra tree
	extra  *extra
	lines  map[int]*logLine // recently visible parsed lines, keyed by sequence number
	widest int              // widest unwrapped line measured so far, in cells
}

// follow derives a new wraps cache for log and how, invalidating changed, dropped, or re-wrapped lines.
func (w *wraps) follow(log *history, changed []stretch, how layout) *wraps {
	next := &wraps{layout: how, log: log, size: max(w.size, 1), extra: w.extra, widest: w.widest}
	if how.ansi == w.ansi {
		next.lines = maps.Clone(w.lines)
	}
	if next.lines == nil {
		next.lines = make(map[int]*logLine)
	}
	end := log.first + len(log.lines)
	maps.DeleteFunc(next.lines, func(number int, _ *logLine) bool {
		i := number - log.first
		return i < 0 || number >= end || touches(changed, i, i+1)
	})
	if how != w.layout {
		next.extra = nil
		for number, l := range next.lines {
			known := *l
			known.rows = 0
			next.lines[number] = &known
		}
	} else {
		next.extra = next.extra.without(next.size, 0, log.first).without(next.size, end, next.size)
		for _, s := range changed {
			next.extra = next.extra.without(next.size, log.first+s.lo, log.first+s.hi)
		}
	}
	for next.size < end {
		next.size *= 2
		next.extra = joinExtra(next.extra, nil)
	}
	if len(log.lines) == 0 {
		next.widest = 0
	}
	return next
}

// line returns the parsed and measured logLine at index i, caching its wrapped row count.
func (w *wraps) line(i int) *logLine {
	number := w.log.first + i
	l := w.lines[number]
	if l != nil && l.rows > 0 {
		return l
	}
	if l == nil {
		l = readLine(w.log.lines[i], w.ansi)
	}
	l.rows = 1
	if breaks(w.wrap) && l.width > w.width {
		_, l.rows = typeset.Measure(l.spans, w.width, w.wrap)
	}
	w.lines[number] = l
	w.extra = w.extra.with(w.size, number, l.rows-1)
	w.widest = max(w.widest, l.width)
	return l
}

// keep evicts cached parsed lines outside [lo, hi) while retaining their row counts in extra.
func (w *wraps) keep(lo, hi int) {
	maps.DeleteFunc(w.lines, func(number int, _ *logLine) bool {
		return number < w.log.first+lo || number >= w.log.first+hi
	})
}

func (w *wraps) count() int { return len(w.log.lines) }

// total returns the total display row count across all lines.
func (w *wraps) total() int { return w.start(w.count()) }

// start returns the first display row of line i.
func (w *wraps) start(i int) int {
	row, line := i, w.log.first+i
	e := w.extra
	for size := w.size; e != nil && line > 0; size /= 2 {
		if line >= size {
			return row + e.rows
		}
		if half := size / 2; line < half {
			e = e.left
		} else {
			line -= half
			row += e.left.total()
			e = e.right
		}
	}
	return row
}

// locate maps a display row to its line index (clamped) and sub-row offset within that line.
func (w *wraps) locate(row int) (i, sub int) {
	last := w.count() - 1
	if row <= 0 || last < 0 {
		return 0, 0
	}
	// Dropped lines still occupy 1 base row each in the sequence-indexed tree.
	row, line := row+w.log.first, -w.log.first
	e := w.extra
	for size := w.size; e != nil; size /= 2 {
		if size == 1 {
			return clampLine(line, last, row)
		}
		half := size / 2
		if before := half + e.left.total(); row < before {
			e = e.left
		} else {
			row -= before
			line += half
			e = e.right
		}
	}
	return clampLine(line+row, last, 0)
}

func clampLine(line, last, sub int) (int, int) {
	if line > last {
		return last, 0
	}
	return line, sub
}

// starts returns the starting byte offset of each wrapped row in line i.
func (w *wraps) starts(i int) []int {
	rows, _ := typeset.Wrap(w.line(i).spans, typeset.Options{Width: w.width, Wrap: w.wrap})
	starts := make([]int, len(rows))
	for k := range rows {
		starts[k] = rows[k].Start
	}
	return starts
}

// anchor converts a display row into a stable line-and-byte anchor.
func (w *wraps) anchor(row int) anchor {
	i, sub := w.locate(row)
	a := anchor{line: w.log.first + i}
	if sub > 0 {
		starts := w.starts(i)
		a.offset = starts[min(sub, len(starts)-1)]
	}
	return a
}

// row resolves an anchor back to its current display row, clamping if the line was dropped.
func (w *wraps) row(a anchor) int {
	i := a.line - w.log.first
	if i < 0 || w.count() == 0 {
		return 0
	}
	if i >= w.count() {
		return w.start(w.count() - 1)
	}
	row := w.start(i)
	if a.offset > 0 && w.line(i).rows > 1 {
		at, exact := slices.BinarySearch(w.starts(i), a.offset)
		if !exact {
			at--
		}
		row += at
	}
	return row
}

// show returns the top display row and visible line index range [first, last) for a viewport
// of height page, clamping v if its anchor is out of range.
//
// It pre-measures one page above and below the viewport so wheel and page-scroll steps
// land accurately on wrapped lines.
func (w *wraps) show(v *view, page int) (top, first, last int) {
	count := w.count()
	back := func(i int) int {
		for rows := 0; i > 0 && rows < page; {
			i--
			rows += w.line(i).rows
		}
		return i
	}
	if !v.follows {
		at := min(max(v.top.line-w.log.first, 0), max(count-1, 0))
		back(at)
		for i, rows := at, 0; i < count && rows < 2*page; i++ {
			rows += w.line(i).rows
		}
		top = w.row(v.top)
		v.follows = w.total() <= page // Content fits in one page, so stay pinned to the bottom.
	}
	if most := max(w.total()-page, 0); v.follows || top > most {
		first = back(count)
		back(first)
		if top = max(w.total()-page, 0); !v.follows {
			v.top = w.anchor(top)
		}
	}
	first, _ = w.locate(top)
	for last = first; last < count && w.start(last) < top+page; last++ {
		w.line(last)
	}
	w.keep(first-2*page, last+2*page)
	return top, first, last
}
