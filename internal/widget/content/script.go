package content

import (
	"cmp"
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/graphics"
	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/typeset"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
)

// script lists visible text DOM nodes in tree order, which defines reading and selection order
// even across multi-column layouts.
type script []*dom.Node

// scriptOf collects visible, non-ornament text nodes under n in tree order.
func scriptOf(n *dom.Node) (all script) {
	if n == nil {
		return nil
	}
	n.Walk(func(n *dom.Node) bool {
		if !n.Shown() || n.Style().Ornament == style.On {
			return false
		}
		if n.Kind() == dom.Text && len(n.Attrs().Text) > 0 {
			all = append(all, n)
		}
		return true
	})
	return all
}

// spot identifies a byte offset boundary within a text node. The zero value represents no position.
type spot struct {
	node *dom.Node
	at   int
}

func (s script) index(p spot) int { return slices.Index(s, p.node) }

// compare orders two spots within s, returning -1, 0, or +1.
func (s script) compare(a, b spot) int {
	return cmp.Or(cmp.Compare(s.index(a), s.index(b)), cmp.Compare(a.at, b.at))
}

// settle validates p against s and clamps p.at to the node's current text length.
// It returns false if p.node is no longer in s.
func (s script) settle(p spot) (spot, bool) {
	if p.node == nil || s.index(p) < 0 {
		return spot{}, false
	}
	p.at = min(p.at, len(textOf(p.node)))
	return p, true
}

func textOf(n *dom.Node) string { return plain(n.Attrs().Text) }

// rowOf returns the screen row containing p.
func rowOf(p spot) int {
	cell, _, _ := p.node.TextCell(p.at)
	return cell.Y
}

// lineAt returns the typeset line of n at screen row (clamped to the nearest line)
// and its starting screen column.
func lineAt(n *dom.Node, row int) (l *typeset.Line, column int) {
	lines := n.Lines()
	if len(lines) == 0 {
		return nil, 0
	}
	box, scroll := n.Content(), n.Layout().Scroll
	l = &lines[min(max(row-box.Y+scroll.Y, 0), len(lines)-1)]
	return l, box.X - scroll.X + l.Indent(box.W, n.TextAlign())
}

// endOf returns the end byte offset of l, including any text elided behind an ellipsis.
func endOf(l *typeset.Line) int {
	if l.Cut {
		return l.Rest
	}
	return l.End
}

// at maps screen cell to the grapheme cluster byte range [from, to) rendered there.
// If no character occupies cell, from and to collapse to the closest visible text boundary.
func (s script) at(cell style.Point) (from, to spot, ok bool) {
	var node *dom.Node
	var view style.Rect
	nearest := style.Point{}
	for _, n := range s {
		r := n.Content().Intersect(n.Visible())
		if r.Empty() {
			continue
		}
		away := style.Point{X: beside(cell.X, r.X, r.Right()), Y: beside(cell.Y, r.Y, r.Bottom())}
		if node == nil || away.Y < nearest.Y || away.Y == nearest.Y && away.X < nearest.X {
			node, view, nearest = n, r, away
		}
	}
	if node == nil {
		return spot{}, spot{}, false
	}
	edge := func(at int) (spot, spot, bool) { return spot{node, at}, spot{node, at}, true }
	switch box := node.Content(); {
	case cell.Y < view.Y && view.Y == box.Y:
		return edge(0)
	case cell.Y >= view.Bottom() && view.Bottom() == box.Bottom():
		return edge(len(textOf(node)))
	}
	l, column := lineAt(node, min(max(cell.Y, view.Y), view.Bottom()-1))
	if l == nil {
		return edge(0)
	}
	column = cell.X - column
	if column < 0 || column >= l.Width {
		if (column < 0) != l.RTL {
			return edge(l.Start)
		}
		return edge(endOf(l))
	}
	for c := range l.Clusters() {
		if column >= c.Col && column < c.Col+c.Width {
			return spot{node, c.Start}, spot{node, c.End}, true
		}
	}
	return spot{node, l.End}, spot{node, endOf(l)}, true // hit the truncation ellipsis
}

// beside returns the distance from at to the half-open interval [lo, hi), or 0 if inside.
func beside(at, lo, hi int) int { return max(lo-at, at-hi+1, 0) }

// unit specifies the selection granularity for clicks and drags.
type unit uint8

const (
	byCharacter unit = iota
	byWord
	byLine
	unitCount
)

// unitAt returns the character, word, or line range containing screen cell.
// For word selection outside a word, it returns an empty range.
func (s script) unitAt(cell style.Point, by unit) (from, to spot, ok bool) {
	from, to, ok = s.at(cell)
	if !ok || by == byCharacter {
		return from, to, ok
	}
	content := textOf(from.node)
	if by == byWord {
		if from == to || uni.ClassOf(content[from.at:to.at]) == uni.WordSpace {
			return from, from, true
		}
		from.at, to.at = uni.PrevWord(content, to.at), uni.NextWord(content, from.at)
		return from, to, true
	}
	from.at = strings.LastIndexByte(content[:from.at], '\n') + 1
	if end := strings.IndexByte(content[to.at:], '\n'); end >= 0 {
		to.at += end
	} else {
		to.at = len(content)
	}
	// Treat sibling text nodes on the same row (e.g. parts of a log entry) as one line.
	joins := func(n *dom.Node) bool {
		box := n.Content()
		return n.Parent() == from.node.Parent() && cell.Y >= box.Y && cell.Y < box.Bottom()
	}
	i := s.index(from)
	for j := i - 1; j >= 0 && from.at == 0 && joins(s[j]); j-- {
		from = spot{s[j], 0}
	}
	for j := i + 1; j < len(s) && joins(s[j]); j++ {
		to = spot{s[j], len(textOf(s[j]))}
	}
	return from, to, true
}

// before steps p backward by one grapheme cluster or word, crossing into the previous node if needed.
func (s script) before(p spot, words bool) spot {
	i, content := s.index(p), textOf(p.node)
	if p.at == 0 {
		if i == 0 {
			return p
		}
		p.node = s[i-1]
		content = textOf(p.node)
		if p.at = len(content); !words {
			return p
		}
	}
	if words {
		p.at = uni.PrevWord(content, p.at)
	} else {
		p.at = uni.PrevCluster(content, p.at)
	}
	return p
}

// after steps p forward by one grapheme cluster or word, crossing into the next node if needed.
func (s script) after(p spot, words bool) spot {
	i, content := s.index(p), textOf(p.node)
	if p.at == len(content) {
		if i == len(s)-1 {
			return p
		}
		p = spot{node: s[i+1]}
		content = textOf(p.node)
		if !words {
			return p
		}
	}
	if words {
		p.at = uni.NextWord(content, p.at)
	} else {
		p.at = uni.NextClusterOffset(content, p.at)
	}
	return p
}

// down moves p vertically by rows (negative moves up) toward the target screen column.
func (s script) down(p spot, column, rows int) spot {
	from := rowOf(p)
	step := 1
	if rows < 0 {
		step = -1
	}
	first, last := s[0].Content().Y, 0
	for _, n := range s {
		first, last = min(first, n.Content().Y), max(last, n.Content().Bottom()-1)
	}
	// Advance past vertical gaps between text nodes that resolve back to the starting row.
	for row := min(max(from+rows, first), last); row >= first && row <= last; row += step {
		to, _, ok := s.near(style.Point{X: column, Y: row})
		if at := rowOf(to); ok && (at-from)*step > 0 {
			return to
		}
	}
	return p
}

// near behaves like [script.at] without clipping to visible bounds.
func (s script) near(cell style.Point) (from, to spot, ok bool) {
	var node *dom.Node
	nearest := style.Point{}
	for _, n := range s {
		r := n.Content()
		away := style.Point{X: beside(cell.X, r.X, r.Right()), Y: beside(cell.Y, r.Y, r.Bottom())}
		if node == nil || away.Y < nearest.Y || away.Y == nearest.Y && away.X < nearest.X {
			node, nearest = n, away
		}
	}
	if node == nil {
		return spot{}, spot{}, false
	}
	l, column := lineAt(node, cell.Y)
	if l == nil {
		return spot{node, 0}, spot{node, 0}, true
	}
	at := l.Offset(cell.X - column)
	return spot{node, at}, spot{node, at}, true
}

// line returns the start and end spots of the visual line containing p.
func line(p spot) (from, to spot) {
	l, _ := lineAt(p.node, rowOf(p))
	if l == nil {
		return p, p
	}
	return spot{p.node, l.Start}, spot{p.node, endOf(l)}
}

// each invokes visit for each non-empty slice of text nodes between from and to.
func (s script) each(from, to spot, visit func(n *dom.Node, start, end int)) {
	first, last := s.index(from), s.index(to)
	for i := first; i <= last; i++ {
		start, end := 0, len(textOf(s[i]))
		if i == first {
			start = from.at
		}
		if i == last {
			end = to.at
		}
		if start < end {
			visit(s[i], start, end)
		}
	}
}

// piece holds a selected text slice along with its screen bounds.
type piece struct {
	text        string
	top, bottom int  // screen rows of the first and last characters
	left, right int  // starting and ending screen columns
	margin      int  // left edge column of the owning node
	whole       bool // true for multi-line text (e.g. code blocks) that preserves its own indentation
}

// text extracts the selected string between from and to. Text within a single node stays
// unsplit regardless of wrapping or truncation; separate nodes are joined with spaces on
// the same row or newlines with relative screen indentation across rows.
func (s script) text(from, to spot) string {
	const mostBreaks = 2 // cap vertical gaps between nodes at one blank line
	var pieces []piece
	s.each(from, to, func(n *dom.Node, start, end int) {
		content := textOf(n)
		p := piece{text: content[start:end], margin: n.Content().X}
		cell, _, _ := n.TextCell(start)
		p.left, p.top = cell.X, cell.Y
		p.whole = strings.IndexByte(p.text, '\n') >= 0
		cell, width, _ := n.TextCell(uni.PrevCluster(content, end))
		p.right, p.bottom = cell.X+width, cell.Y
		pieces = append(pieces, p)
	})
	if len(pieces) == 0 {
		return ""
	}
	margin := pieces[0].margin
	for i, p := range pieces {
		if !p.whole && (i == 0 || p.top != pieces[i-1].bottom) {
			margin = min(margin, p.margin)
		}
	}
	var sb strings.Builder
	blanks := func(n int) { sb.WriteString(strings.Repeat(" ", max(n, 0))) }
	indent := func(p *piece) {
		if !p.whole {
			blanks(p.margin - margin)
		}
	}
	for i, p := range pieces {
		switch {
		case i == 0:
			if from.at == 0 {
				indent(&p)
			}
		case p.top == pieces[i-1].bottom:
			blanks(p.left - pieces[i-1].right)
		default:
			sb.WriteString(strings.Repeat("\n", min(max(p.top-pieces[i-1].bottom, 1), mostBreaks)))
			indent(&p)
		}
		sb.WriteString(p.text)
	}
	return sb.String()
}

// mark is a contiguous run of highlighted cells overlaid on a single row.
type mark struct {
	at    style.Point // top-left cell coordinate
	cells []graphics.Cell
}

func (m mark) equal(o mark) bool { return m.at == o.at && slices.Equal(m.cells, o.cells) }

// marks builds overlay cell runs in ink for the visible selected text between from and to.
func (s script) marks(from, to spot, ink style.Ink) (all []mark) {
	s.each(from, to, func(n *dom.Node, start, end int) {
		view := n.Content().Intersect(n.Visible())
		for y := view.Y; y < view.Bottom(); y++ {
			if l, column := lineAt(n, y); l != nil && l.Start < end && endOf(l) >= start &&
				y-n.Content().Y < len(n.Lines()) {
				all = appendMarks(all, n, l, style.Point{X: column, Y: y}, view, start, end, ink)
			}
		}
	})
	return all
}

// appendMarks appends highlight marks for bytes [start, end) of line l, positioned at corner and clipped to view.
func appendMarks(
	all []mark, n *dom.Node, l *typeset.Line, corner style.Point, view style.Rect, start, end int, ink style.Ink,
) []mark {
	row := make([]graphics.Cell, l.Width)
	taken := make([]bool, l.Width)
	set := func(column, width int, text string, own style.Ink) {
		own.FG, own.BG, own.UnderlineColor = ink.FG, ink.BG, style.NoColor
		own.Attrs &^= style.Reverse | style.Dim
		for i := range width {
			if x := corner.X + column + i; x < view.X || x >= view.Right() || column+i >= len(row) {
				continue
			}
			row[column+i], taken[column+i] = graphics.Cell{Ink: own}, true
			if i == 0 {
				row[column].Text, row[column].Width = text, width
			}
		}
	}
	spans, span, spanEnd := n.Attrs().Text, 0, 0
	for c := range l.Clusters() {
		for span < len(spans) && spanEnd+len(spans[span].Text) <= c.Start {
			spanEnd += len(spans[span].Text)
			span++
		}
		if c.Start < start || c.Start >= end || c.Width == 0 {
			continue
		}
		if c.Text == "\t" {
			for i := range c.Width {
				set(c.Col+i, 1, " ", spans[span].Ink)
			}
			continue
		}
		set(c.Col, c.Width, c.Text, spans[span].Ink)
	}
	if l.Cut && end > l.End {
		column, width := l.Column(l.End)
		set(column, width, "…", style.Ink{})
	}
	for i := 0; i < len(row); i++ {
		if !taken[i] {
			continue
		}
		from := i
		for i < len(row) && taken[i] {
			i++
		}
		all = append(all, mark{corner.Add(style.Point{X: from}), row[from:i]})
	}
	return all
}
