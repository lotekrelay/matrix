// Package typeset lays out styled text paragraphs into wrapped lines of terminal
// cells, providing measurement, visual span ordering, and caret/hit-test mapping.
//
// Input text is a slice of [text.Span] values whose byte offsets are indexed
// across the concatenated spans. Newlines ('\n') terminate paragraphs, and
// grapheme clusters do not cross span boundaries. Callers must strip or parse
// ANSI escape sequences with [text.Parse] or [text.Strip] before typesetting.
package typeset

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Options configures how [Wrap] breaks and orders text.
type Options struct {
	Width     int                 // Maximum cells per line (ignored for style.WrapNone).
	Wrap      style.TextWrap      // Wrapping mode; style.WrapAuto wraps at word boundaries.
	Direction style.TextDirection // Base paragraph direction; style.DirInherit defaults to LTR.
	MaxLines  int                 // Maximum number of lines to return; 0 means unlimited.
}

// Wrap lays out spans into lines according to o. It always returns at least one
// line (an empty line for empty input). When the text exceeds o.MaxLines, Wrap
// drops the excess lines, returns more=true, and ellipsizes the final line
// unless o.Wrap is [style.WrapNone].
//
// Returned lines reference spans directly; callers must not mutate spans while
// the lines are in use.
func Wrap(spans []text.Span, o Options) (lines []Line, more bool) {
	l := newLayout(spans, o)
	lines = make([]Line, 0, 1)
	src := &source{spans: spans, tab: l.tab}
	for l.next() {
		if o.MaxLines > 0 && len(lines) >= o.MaxLines {
			more = true
			break
		}
		level := src.level(&l, o.Direction)
		base := Line{
			src: src, First: true, RTL: level == uni.LevelRTL, bidi: l.bidi,
			Start: l.start.at, End: l.end, Rest: l.end, Width: l.width, span: l.start.span, spanAt: l.start.spanAt,
		}
		if !l.wraps() {
			if o.Wrap == style.WrapTruncate {
				base.Truncate(o.Width)
			}
			lines = append(lines, base)
			continue
		}
		room := 0
		if o.MaxLines > 0 {
			room = o.MaxLines - len(lines)
		}
		w := uni.NewWrapper(l.start.at, l.max, l.chars)
		l.wrap(&w, room)
		lines = slices.Grow(lines, len(w.Lines))
		at, col := l.start, 0
		for i, part := range w.Lines {
			if room > 0 && i == room {
				more = true
				break
			}
			if l.tabs {
				col += l.widthBetween(at, part.From, col)
			}
			at = at.forward(spans, part.From)
			line := base
			line.First = i == 0
			line.Start, line.End, line.Rest, line.Width = part.From, part.To, part.To, part.Width
			line.span, line.spanAt, line.col = at.span, at.spanAt, col
			lines = append(lines, line)
		}
		if more {
			break
		}
	}
	if more && o.Wrap != style.WrapNone {
		last := &lines[len(lines)-1]
		last.Ellipsize(o.Width)
		last.Rest = 0
		for i := range spans {
			last.Rest += len(spans[i].Text)
		}
	}
	return lines, more
}

// Measure returns the widest line width in cells and total line count that
// [Wrap] would produce with no line limit. Under [style.WrapTruncate], clipped
// lines are counted as width cells (even if a wide grapheme at the cut point
// would leave one cell unused). Measure does not allocate.
func Measure(spans []text.Span, width int, wrap style.TextWrap) (widest, lines int) {
	l := newLayout(spans, Options{Width: width, Wrap: wrap})
	for l.next() {
		if !l.wraps() {
			if wrap == style.WrapTruncate {
				l.width = min(l.width, max(width, 0))
			}
			widest = max(widest, l.width)
			lines++
			continue
		}
		w := uni.NewWrapper(l.start.at, l.max, l.chars)
		w.CountOnly()
		l.wrap(&w, 0)
		widest = max(widest, w.Widest)
		lines += w.Count
	}
	return widest, lines
}

// MaxWidth returns the single-line cell width of the widest paragraph in spans.
func MaxWidth(spans []text.Span) int {
	widest, _ := Measure(spans, 0, style.WrapNone)
	return widest
}

// MinWidth returns the minimum cell width needed to lay out spans without
// breaking indivisible segments: the widest word for word wrapping, the widest
// grapheme cluster for [style.WrapChar], or 0 for non-wrapping modes.
func MinWidth(spans []text.Span, wrap style.TextWrap) int {
	if wrap == style.WrapNone || wrap == style.WrapTruncate {
		return 0
	}
	widest, run := 0, 0
	var breaker uni.Breaker
	for i := range spans {
		for rest, state := spans[i].Text, -1; rest != ""; {
			var cluster string
			var width int
			cluster, rest, width, state = uni.NextCluster(rest, state)
			starts, space := breaker.Next(cluster)
			if starts || space || wrap == style.WrapChar {
				run = 0
			}
			if cluster == "\t" {
				width = 1 // Tabs clamp down to width 1 when the line width is narrow.
			}
			if !space || wrap == style.WrapChar {
				run += width
			}
			widest = max(widest, run)
		}
	}
	return widest
}

// place tracks a global byte offset together with its enclosing span.
type place struct{ at, span, spanAt int }

// forward advances p to global byte offset at (which must be >= p.at).
func (p place) forward(spans []text.Span, at int) place {
	for p.span < len(spans) && p.spanAt+len(spans[p.span].Text) <= at {
		p.spanAt += len(spans[p.span].Text)
		p.span++
	}
	p.at = at
	return p
}

// layout iterates over paragraphs in spans and measures each paragraph.
type layout struct {
	spans []text.Span
	max   int
	tab   int
	word  bool
	chars bool

	start, following place
	end              int // Exclusive byte offset of the current paragraph.
	width            int
	tabs             bool // Current paragraph contains tabs.
	bidi             bool // Current paragraph requires bidirectional reordering.
	done             bool
}

func newLayout(spans []text.Span, o Options) layout {
	l := layout{spans: spans, max: max(1, o.Width), tab: uni.TabWidth}
	switch o.Wrap {
	case style.WrapAuto, style.WrapWord:
		l.word = true
	case style.WrapChar:
		l.chars = true
	}
	if l.word || l.chars {
		l.tab = min(l.tab, l.max) // Clamp tab width so a single tab never exceeds the line.
	}
	return l
}

func (l *layout) wraps() bool { return (l.word || l.chars) && l.width > l.max }

// next advances to and measures the next paragraph, reporting whether one exists.
func (l *layout) next() bool {
	if l.done {
		return false
	}
	p := l.following.forward(l.spans, l.following.at)
	l.start, l.width, l.tabs = p, 0, false
	for p.span < len(l.spans) {
		s := l.spans[p.span].Text[p.at-p.spanAt:]
		n := strings.IndexByte(s, '\n')
		if n >= 0 {
			s = s[:n]
		}
		if strings.IndexByte(s, '\t') >= 0 {
			l.tabs = true
			l.width = tabbedWidth(s, l.width, l.tab)
		} else {
			l.width += uni.Width(s)
		}
		p.at += len(s)
		if n >= 0 {
			l.end = p.at
			l.following = place{p.at + 1, p.span, p.spanAt}
			return true
		}
		p.spanAt = p.at
		p.span++
	}
	l.end, l.done = p.at, true
	return true
}

// wrap feeds the current paragraph's clusters into w. If limit > 0, it stops
// early once the paragraph is guaranteed to exceed limit lines.
func (l *layout) wrap(w *uni.Wrapper, limit int) {
	for c := range clusters(l.spans, l.start, l.end, l.tab, 0) {
		w.Put(c.at, c.width, c.text)
		if limit > 0 && w.Exceeds(limit) {
			break
		}
	}
	w.Finish(l.end)
}

// widthBetween returns the cell width of text between p (at paragraph column
// col) and byte offset at.
func (l *layout) widthBetween(p place, at, col int) (width int) {
	for c := range clusters(l.spans, p, at, l.tab, col) {
		width += c.width
	}
	return width
}

// tabbedWidth returns the ending column after measuring s starting at column col.
func tabbedWidth(s string, col, tab int) int {
	for {
		i := strings.IndexByte(s, '\t')
		if i < 0 {
			return col + uni.Width(s)
		}
		col += uni.Width(s[:i])
		col += uni.TabStop(col, tab)
		s = s[i+1:]
	}
}
