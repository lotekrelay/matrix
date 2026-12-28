// Package typeset lays out paragraphs of styled text in lines of cells. It measures them for the layout, and tells the
// painter what to draw and the mouse and the caret where in the text they are.
//
// The text is a sequence of spans, and offsets into it are those of the bytes in all of them joined. A line break (\n)
// ends a paragraph. Clusters do not reach from one span into the next. Text with escape sequences has to go through
// text.Parse or text.Strip first.
package typeset

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// Options are how a text is laid out.
type Options struct {
	Width     int                 // Cells that a line has. It does not matter to style.WrapNone.
	Wrap      style.TextWrap      // What becomes of a line that is wider; style.WrapAuto wraps at words.
	Direction style.TextDirection // Base direction; style.DirInherit is left to right.
	MaxLines  int                 // Lines that there is room for. Zero is no limit.
}

// Wrap lays out spans. It returns at least one line, which is empty for a text without any characters. With more lines
// than MaxLines it leaves out the rest and reports that there are more. The last line then ends in an ellipsis that
// stands for all of them, unless text runs on with [style.WrapNone].
//
// The lines refer to spans, which must not change while they are in use.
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

// Measure returns the cells that the widest line of what [Wrap] returns takes up, and how many lines there are, without
// a limit to them. A line that is cut off counts as width cells, though it takes up one less if the next character is a
// wide one. Measure costs less than Wrap and allocates nothing.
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

// MaxWidth returns the cells that the widest paragraph of spans takes up on one line.
func MaxWidth(spans []text.Span) int {
	widest, _ := Measure(spans, 0, style.WrapNone)
	return widest
}

// MinWidth returns the fewest cells that lines need to have if nothing is to be broken that can be kept whole: those of
// the widest word, or of the widest character with [style.WrapChar]. Text that does not wrap has no such width, since
// it is cut off at any, and gets 0.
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
				width = 1 // It shrinks to that before it is too wide for a line.
			}
			if !space || wrap == style.WrapChar {
				run += width
			}
			widest = max(widest, run)
		}
	}
	return widest
}

// place is an offset into a text, and the span that it is in.
type place struct{ at, span, spanAt int }

// forward returns the place of offset at, which is not before p.
func (p place) forward(spans []text.Span, at int) place {
	for p.span < len(spans) && p.spanAt+len(spans[p.span].Text) <= at {
		p.spanAt += len(spans[p.span].Text)
		p.span++
	}
	p.at = at
	return p
}

// layout goes through the paragraphs of a text.
type layout struct {
	spans []text.Span
	max   int
	tab   int
	word  bool
	chars bool

	start, following place
	end              int // Where the paragraph ends.
	width            int
	tabs             bool // The paragraph has tabs.
	bidi             bool // It is not simply shown from left to right.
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
		l.tab = min(l.tab, l.max) // A tab cannot be broken, so it has to fit.
	}
	return l
}

func (l *layout) wraps() bool { return (l.word || l.chars) && l.width > l.max }

// next measures the next paragraph, if there is one.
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

// wrap puts the clusters of the paragraph into w. With a limit it stops when there are sure to be more lines.
func (l *layout) wrap(w *uni.Wrapper, limit int) {
	for c := range clusters(l.spans, l.start, l.end, l.tab, 0) {
		w.Put(c.at, c.width, c.text)
		if limit > 0 && w.Exceeds(limit) {
			break
		}
	}
	w.Finish(l.end)
}

// widthBetween returns the cells from p, in column col of the paragraph, up to the offset at.
func (l *layout) widthBetween(p place, at, col int) (width int) {
	for c := range clusters(l.spans, p, at, l.tab, col) {
		width += c.width
	}
	return width
}

// tabbedWidth returns the column that s ends in if it begins in column col.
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
