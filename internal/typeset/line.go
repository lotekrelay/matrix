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

// Line represents a single laid-out line of text. Each Line retains the
// paragraph context needed to render and query it independently.
type Line struct {
	Start int  // Starting byte offset in the source text.
	End   int  // Exclusive ending byte offset of displayed text.
	Rest  int  // Exclusive ending byte offset including text replaced by ellipsis (equals End if uncut).
	Width int  // Display width in terminal cells.
	First bool // True for the first line of a paragraph; false for wrapped continuations.
	Cut   bool // True if the line was truncated and ends with an ellipsis.
	RTL   bool // True if the line's paragraph has right-to-left base direction.

	src    *source
	span   int // Index of the span containing Start.
	spanAt int // Starting byte offset of src.spans[span].
	col    int // Starting column within the paragraph (used for tab expansion).
	bidi   bool
}

// source holds shared paragraph state referenced by wrapped [Line] values.
type source struct {
	spans  []text.Span
	levels []uint8 // Bidi embedding level per byte up to the last bidirectional paragraph.
	tab    int
}

// level resolves the direction of the current paragraph in l, populates
// s.levels if bidirectional reordering is needed, and returns the base level.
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

// cut returns the substring of s (whose first byte is at global offset at)
// overlapping the byte range [from, to).
func cut(s string, at, from, to int) string {
	return s[max(from-at, 0):min(to-at, len(s))]
}

// Ellipsize shortens l to at most width cells with a trailing ellipsis, even if
// the text would otherwise fit. It is a no-op if l already ends with an
// ellipsis and fits within width.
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

// Truncate calls [Line.Ellipsize] if l is wider than width, and does nothing otherwise.
func (l *Line) Truncate(width int) {
	if l.Width > width {
		l.Ellipsize(width)
	}
}

// Indent returns the leading cell offset for l inside a container of the given
// width. Start and end edges swap for right-to-left lines; any alignment other
// than [style.Center] or [style.End] is treated as start.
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

// Spans returns the line's text in logical order with tabs expanded to spaces
// and any ellipsis appended. The returned slice may alias the input spans and
// must not be modified.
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

// Visual returns the line's spans in left-to-right visual display order,
// applying bidirectional reordering, mirroring, and ellipsis placement.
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

// markInk returns the [style.Ink] for the trailing ellipsis, taken from the
// span immediately preceding the cut point.
func (l *Line) markInk() style.Ink {
	spans := l.src.spans
	if len(spans) == 0 {
		return style.Ink{}
	}
	p := place{l.spanAt, l.span, l.spanAt}.forward(spans, max(l.Start, l.End-1))
	return spans[min(p.span, len(spans)-1)].Ink
}

// order returns visual-order indices into clusters for bidirectional rendering.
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

// Cluster describes a single grapheme cluster on a [Line] and its visual column position.
type Cluster struct {
	Start int    // Starting byte offset in the source text.
	End   int    // Exclusive ending byte offset in the source text.
	Text  string // Original cluster text (tabs remain "\t").
	Col   int    // Starting cell column from the left edge of the line.
	Width int    // Cell width of the cluster (may be 0).
}

// Clusters yields the line's grapheme clusters in logical order, excluding any
// trailing ellipsis.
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

// Column returns the visual starting column and cell width of the cluster at
// byte offset, relative to the left edge of the line (add [Line.Indent] for
// container coordinates). Offsets before the line map to the logical start edge
// with width 0; offsets at or past End map to the ellipsis if cut, or to the
// logical end edge with width 0. Start and end edges swap on RTL lines.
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

// edge returns the column at the right edge (if right is true) or left edge of l.
func (l *Line) edge(right bool) int {
	return btoi(right) * l.Width
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Offset returns the starting byte offset of the cluster displayed at visual
// column col relative to the left edge of the line. Columns outside the line
// clamp to the Start or End on that side, and columns on the ellipsis return End.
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

// cluster is an unpositioned grapheme cluster before visual column assignment.
type cluster struct {
	at    int
	text  string
	width int
	span  int
}

func (l *Line) clusters() iter.Seq[cluster] {
	return clusters(l.src.spans, place{l.Start, l.span, l.spanAt}, l.End, l.src.tab, l.col)
}

// clusters yields grapheme clusters in spans from start up to byte offset end,
// tracking paragraph column col for tab stops.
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

// expandTabs replaces tabs in s (starting at column col) with spaces up to
// multiples of tab, returning the expanded string and ending column.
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
