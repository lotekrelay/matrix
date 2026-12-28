package typeset

import (
	"iter"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

const ellipsis = "…"

// Line is one line of a text. It can be kept and shown on its own, since all that it needs of its paragraph comes along.
type Line struct {
	Start int  // First byte of the text that it shows.
	End   int  // Byte after the last.
	Rest  int  // Byte after the text that its ellipsis stands for, and End if it has none.
	Width int  // Cells that it takes up.
	First bool // It is the first line of its paragraph. The others follow a break that wrapping made.
	Cut   bool // It ends in an ellipsis.
	RTL   bool // Its paragraph runs right to left.

	src    *source
	span   int // The span that it starts in,
	spanAt int // and where that one starts.
	col    int // The column of its paragraph that it starts in, if there are tabs in that.
	bidi   bool
}

// source is what the lines of a text have in common.
type source struct {
	spans  []text.Span
	levels []uint8 // The embedding level of each byte up to the last bidirectional paragraph.
	tab    int
}

// level resolves the direction of the paragraph that l is at, and returns its base level.
func (s *source) level(l *layout, dir style.TextDirection) uint8 {
	l.bidi = dir == style.DirRTL
	for p := l.start; p.at < l.end && !l.bidi; p = p.forward(l.spans, p.spanAt+len(l.spans[p.span].Text)) {
		l.bidi = uni.HasRTL(cut(l.spans[p.span].Text, p.spanAt, p.at, l.end))
	}
	if !l.bidi {
		return uni.LevelLTR
	}
	var sb strings.Builder
	for p := l.start; p.at < l.end; p = p.forward(l.spans, p.spanAt+len(l.spans[p.span].Text)) {
		sb.WriteString(cut(l.spans[p.span].Text, p.spanAt, p.at, l.end))
	}
	base := uni.LevelLTR
	if dir == style.DirRTL || dir == style.DirAuto && uni.BaseLevel(sb.String()) == uni.LevelRTL {
		base = uni.LevelRTL
	}
	s.levels = slices.Grow(s.levels, l.end-len(s.levels))[:l.start.at]
	s.levels = append(s.levels, uni.Levels(sb.String(), base)...)
	return base
}

// cut returns the part of s, which starts at offset at, from one offset to another.
func cut(s string, at, from, to int) string {
	return s[max(from-at, 0):min(to-at, len(s))]
}

// Ellipsize cuts the line to at most width cells, the last of which is an ellipsis, even if it would fit without one.
// It does nothing to a line that already ends in one and fits.
func (l *Line) Ellipsize(width int) {
	if l.Cut && l.Width <= width {
		return
	}
	end, taken := l.Start, 0
	for c := range l.clusters() {
		if taken+c.width+1 > width {
			break
		}
		taken += c.width
		end = c.at + len(c.text)
	}
	l.Cut, l.End, l.Width = true, end, min(taken+1, max(width, 0))
}

// Truncate is [Line.Ellipsize] for a line that is wider than width, and leaves any other as it is.
func (l *Line) Truncate(width int) {
	if l.Width > width {
		l.Ellipsize(width)
	}
}

// Indent returns the free cells before the line inside a box of the given width. The start and the end of a line that
// runs right to left are on the other side. Whatever is not [style.Center] or [style.End] is the start.
func (l *Line) Indent(width int, align style.Align) int {
	free := max(0, width-l.Width)
	switch {
	case align == style.Center:
		return free / 2
	case (align == style.End) != l.RTL:
		return free
	}
	return 0
}

// Spans returns the text of the line as it is written, with spaces for tabs and with its ellipsis. The result can be a
// part of the spans that the text was made from, so it must not be changed.
func (l *Line) Spans() []text.Span {
	spans := l.src.spans
	last, at, tabs := l.span, l.spanAt, false
	for ; last < len(spans) && at < l.End; last++ {
		tabs = tabs || strings.IndexByte(cut(spans[last].Text, at, l.Start, l.End), '\t') >= 0
		at += len(spans[last].Text)
	}
	if !l.Cut && !tabs && at == l.End && l.spanAt == l.Start {
		return spans[l.span:last:last]
	}
	out := make([]text.Span, 0, last-l.span+1)
	at = l.spanAt
	col := l.col
	for i := l.span; i < last; i++ {
		part := cut(spans[i].Text, at, l.Start, l.End)
		at += len(spans[i].Text)
		if tabs {
			part, col = expandTabs(part, col, l.src.tab)
		}
		if part != "" {
			out = append(out, text.Span{Text: part, Ink: spans[i].Ink})
		}
	}
	if l.Cut && l.Width > 0 {
		ink := l.markInk()
		if n := len(out) - 1; n >= 0 && out[n].Ink == ink {
			out[n].Text += ellipsis
		} else {
			out = append(out, text.Span{Text: ellipsis, Ink: ink})
		}
	}
	return out
}

// Visual returns the line as it is shown from left to right: [Line.Spans] in the order that bidirectional text has on
// the screen.
func (l *Line) Visual() []text.Span {
	if !l.bidi {
		return l.Spans()
	}
	clusters := slices.Collect(l.clusters())
	var out []text.Span
	var sb strings.Builder
	var ink style.Ink
	end := func() {
		if sb.Len() > 0 {
			out = append(out, text.Span{Text: sb.String(), Ink: ink})
			sb.Reset()
		}
	}
	add := func(next style.Ink) {
		if next != ink {
			end()
			ink = next
		}
	}
	mark := func() {
		add(l.markInk())
		sb.WriteString(ellipsis)
	}
	marked := l.Cut && l.Width > 0
	if marked && l.RTL {
		mark()
	}
	for _, i := range l.order(clusters) {
		c := &clusters[i]
		add(l.src.spans[c.span].Ink)
		switch {
		case c.text == "\t":
			for range c.width {
				sb.WriteByte(' ')
			}
		case l.src.levels[c.at]&1 != 0:
			sb.WriteString(uni.Mirror(c.text))
		default:
			sb.WriteString(c.text)
		}
	}
	if marked && !l.RTL {
		mark()
	}
	end()
	return out
}

// markInk returns the ink of the ellipsis, which is that of the text before it.
func (l *Line) markInk() style.Ink {
	spans := l.src.spans
	if len(spans) == 0 {
		return style.Ink{}
	}
	p := place{l.spanAt, l.span, l.spanAt}.forward(spans, max(l.Start, l.End-1))
	return spans[min(p.span, len(spans)-1)].Ink
}

// order returns the clusters of the line in the order that they are shown in, by their index.
func (l *Line) order(clusters []cluster) []int {
	base := uni.LevelLTR
	if l.RTL {
		base = uni.LevelRTL
	}
	return uni.VisualOrder(len(clusters), base, func(i int) (rune, uint8) {
		r, _ := utf8.DecodeRuneInString(clusters[i].text)
		return r, l.src.levels[clusters[i].at]
	})
}

// Cluster is a grapheme cluster of a line and the cells that show it.
type Cluster struct {
	Start int    // First byte of it in the text.
	End   int    // Byte after the last.
	Text  string // The cluster as it is written. A tab is a tab.
	Col   int    // First of its cells, from the left end of the line.
	Width int    // How many cells it takes up, which can be none.
}

// Clusters yields what the line shows in the order that it is written in, without the ellipsis.
func (l *Line) Clusters() iter.Seq[Cluster] {
	return func(yield func(Cluster) bool) {
		if !l.bidi {
			col := 0
			for c := range l.clusters() {
				if !yield(Cluster{c.at, c.at + len(c.text), c.text, col, c.width}) {
					return
				}
				col += c.width
			}
			return
		}
		clusters := slices.Collect(l.clusters())
		cols := make([]int, len(clusters))
		col := 0
		if l.Cut && l.RTL {
			col = min(1, l.Width)
		}
		for _, i := range l.order(clusters) {
			cols[i] = col
			col += clusters[i].width
		}
		for i, c := range clusters {
			if !yield(Cluster{c.at, c.at + len(c.text), c.text, cols[i], c.width}) {
				return
			}
		}
	}
}

// Column returns the cells that show the cluster at offset, from the left end of the line; add [Line.Indent] for those
// of the box. An offset that has no cells of its own gets the place where it would be, and a width of 0: the start of
// the line for one before it, and the end for one after it, which are on the right and on the left if the line runs
// right to left. An offset in what was cut off is at the ellipsis.
func (l *Line) Column(offset int) (col, width int) {
	switch {
	case offset < l.Start:
		return l.edge(l.RTL), 0
	case offset >= l.End && l.Cut:
		return l.edge(!l.RTL) - btoi(!l.RTL && l.Width > 0), min(1, l.Width)
	case offset >= l.End:
		return l.edge(!l.RTL), 0
	}
	for c := range l.Clusters() {
		if offset < c.End {
			return c.Col, c.Width
		}
	}
	return l.edge(!l.RTL), 0
}

// edge returns the column of the right or the left end of the line.
func (l *Line) edge(right bool) int {
	return btoi(right) * l.Width
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Offset returns the offset of the cluster that column col shows, from the left end of the line. Beside the line it is
// the start or the end of it, whichever is on that side, and on the ellipsis the end.
func (l *Line) Offset(col int) int {
	switch {
	case col < 0 && !l.RTL, col >= l.Width && l.RTL:
		return l.Start
	case col < 0, col >= l.Width:
		return l.End
	}
	for c := range l.Clusters() {
		if col >= c.Col && col < c.Col+c.Width {
			return c.Start
		}
	}
	return l.End
}

// cluster is a [Cluster] before it is known where it shows.
type cluster struct {
	at    int
	text  string
	width int
	span  int
}

func (l *Line) clusters() iter.Seq[cluster] {
	return clusters(l.src.spans, place{l.Start, l.span, l.spanAt}, l.End, l.src.tab, l.col)
}

// clusters yields the clusters of spans from start, in column col of its paragraph, up to the offset end.
func clusters(spans []text.Span, start place, end, tab, col int) iter.Seq[cluster] {
	return func(yield func(cluster) bool) {
		for p := start; p.at < end; {
			s := cut(spans[p.span].Text, p.spanAt, p.at, end)
			for state := -1; s != ""; {
				c := cluster{at: p.at, span: p.span}
				c.text, s, c.width, state = uni.NextCluster(s, state)
				if c.text == "\t" {
					c.width = uni.TabStop(col, tab)
				}
				if !yield(c) {
					return
				}
				p.at += len(c.text)
				col += c.width
			}
			p.spanAt += len(spans[p.span].Text)
			p.span++
			p.at = p.spanAt
		}
	}
}

// expandTabs returns s, which begins in column col, with spaces for tabs, and the column that it ends in.
func expandTabs(s string, col, tab int) (string, int) {
	if strings.IndexByte(s, '\t') < 0 {
		return s, col + uni.Width(s)
	}
	var sb strings.Builder
	for {
		i := strings.IndexByte(s, '\t')
		if i < 0 {
			sb.WriteString(s)
			return sb.String(), col + uni.Width(s)
		}
		sb.WriteString(s[:i])
		col += uni.Width(s[:i])
		n := uni.TabStop(col, tab)
		for range n {
			sb.WriteByte(' ')
		}
		col += n
		s = s[i+1:]
	}
}
