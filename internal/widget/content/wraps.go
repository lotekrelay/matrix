package content

import (
	"maps"
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/typeset"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// extra counts the rows that lines take up beyond one for each. It is a binary tree over the numbers of the lines, in
// which nothing stands for all that have a single row or have not been measured. A change makes new nodes on the way to
// it and shares all others, so an older tree stays as it was.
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

// with returns the tree over size lines with rows for the given one.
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

// without returns the tree without what is known of the lines from lo up to hi.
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

// logLine is a line of a log as it shows.
type logLine struct {
	spans []text.Span
	text  string
	width int // Cells that it takes up in a single row.
	rows  int // Rows that it takes up.
}

// readLine returns a line without what is known only for a width.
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
				span.Underline = style.UnderlineSingle // It is to be seen that there is something to click on.
			}
		}
	} else if l.text = text.Strip(raw); l.text != "" {
		l.spans = []text.Span{{Text: l.text}}
	}
	l.width = typeset.MaxWidth(l.spans)
	return l
}

// anchor is a place in a log that stays with its line, whatever is dropped or takes up other rows before it.
type anchor struct {
	line   int // The number of the line.
	offset int // The byte in it that the row starts with.
}

// layout is how the lines of a log are laid out.
type layout struct {
	ansi  bool
	wrap  style.TextWrap // What wraps the lines, or [style.WrapNone].
	width int            // Cells for a line that wraps.
}

// wraps is the rows that the lines of a log are in. Lines that have not been looked at count as one row, so that
// nothing depends on how long the log is.
type wraps struct {
	layout
	log    *history
	size   int // Lines that extra is for, which is a power of two.
	extra  *extra
	lines  map[int]*logLine // Those around the ones that show, by their number.
	widest int              // Cells of the widest line that has been looked at.
}

// follow returns the rows of log, in which the lines at changed are others than before.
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

// line returns line i, and from then on it is known how many rows it takes up.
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

// keep forgets the text of all lines but those from lo up to hi. Their rows stay known.
func (w *wraps) keep(lo, hi int) {
	maps.DeleteFunc(w.lines, func(number int, _ *logLine) bool {
		return number < w.log.first+lo || number >= w.log.first+hi
	})
}

// count returns the number of lines.
func (w *wraps) count() int { return len(w.log.lines) }

// total returns the number of rows.
func (w *wraps) total() int { return w.start(w.count()) }

// start returns the first row of line i.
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

// locate returns the line in a row, or the closest one, and which of its rows that is.
func (w *wraps) locate(row int) (i, sub int) {
	last := w.count() - 1
	if row <= 0 || last < 0 {
		return 0, 0
	}
	// Lines that were dropped have a row each in the tree.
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

// starts returns the bytes that the rows of line i start with.
func (w *wraps) starts(i int) []int {
	rows, _ := typeset.Wrap(w.line(i).spans, typeset.Options{Width: w.width, Wrap: w.wrap})
	starts := make([]int, len(rows))
	for k := range rows {
		starts[k] = rows[k].Start
	}
	return starts
}

// anchor returns the anchor of a row.
func (w *wraps) anchor(row int) anchor {
	i, sub := w.locate(row)
	a := anchor{line: w.log.first + i}
	if sub > 0 {
		starts := w.starts(i)
		a.offset = starts[min(sub, len(starts)-1)]
	}
	return a
}

// row returns the row of an anchor. That of a line which is gone is the closest one.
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

// show returns the row at the top of a view of page rows, and the lines from first up to last that show in it. It
// changes v to where the view is if it cannot be where v has it.
//
// A page before and after that is looked at as well, so that the next step of the wheel or a page key goes exactly as
// far as it is meant to.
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
		v.follows = w.total() <= page // There is nothing to scroll, so it is at the end.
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
