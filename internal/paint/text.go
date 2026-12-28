package paint

import (
	"slices"

	"github.com/lotekrelay/matrix/internal/dom"
	"github.com/lotekrelay/matrix/internal/overlay"
	"github.com/lotekrelay/matrix/internal/typeset"
	"github.com/lotekrelay/matrix/internal/uni"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// textData is what is kept about the text of a node.
type textData struct {
	lines  []typeset.Line // The lines that the rest is about.
	visual map[int][]text.Span
	fade   fade
}

// maxVisual is how many lines of a text are kept as they are shown.
const maxVisual = 512

// fade is the colors of a gradient by column.
type fade struct {
	stops  []style.Color
	dark   bool
	own    style.Color // What the terminal's own color counts as.
	from   int         // First column of the text, from the left side of its box.
	colors []style.Color
}

// visualOf returns line i of n from left to right. It is kept if putting it together took any work.
func visualOf(n *dom.Node, lines []typeset.Line, i int) []text.Span {
	data, _ := n.Paint.Data.(*nodeData)
	if data != nil && data.text.isOf(lines) {
		if spans, ok := data.text.visual[i]; ok {
			return spans
		}
	}
	spans := lines[i].Visual()
	if len(spans) == 0 || isPartOf(spans, n.Attrs().Text) {
		return spans
	}
	kept := textDataOf(n, lines)
	if kept.visual == nil {
		kept.visual = make(map[int][]text.Span)
	} else if len(kept.visual) >= maxVisual {
		clear(kept.visual)
	}
	kept.visual[i] = spans
	return spans
}

// isOf reports whether d is about lines.
func (d *textData) isOf(lines []typeset.Line) bool {
	return d != nil && len(d.lines) == len(lines) && &d.lines[0] == &lines[0]
}

// textDataOf returns what is kept about the text of n, which is laid out in lines.
func textDataOf(n *dom.Node, lines []typeset.Line) *textData {
	data := dataOf(n)
	if !data.text.isOf(lines) {
		data.text = &textData{lines: lines}
	}
	return data.text
}

// isPartOf reports whether part, which is not empty, is in the memory of all.
func isPartOf(part, all []text.Span) bool {
	for i := range all {
		if &all[i] == &part[0] {
			return true
		}
	}
	return false
}

// drawText draws the text of n. It is cut off at the content box, unless it runs on from there for something around n to
// scroll to it.
func (b *brush) drawText(n *dom.Node, in around) {
	box, clip := n.Content(), n.Clip()
	if !n.Overflows() {
		clip = clip.Intersect(box)
	}
	b.clipTo(clip)
	if b.clip.Empty() {
		return
	}
	lines := n.Lines()
	if len(lines) == 0 {
		return
	}
	theme, st, scroll := n.Theme(), n.Style(), n.Layout().Scroll
	dark := isDark(theme)
	base := st.Ink
	base.BG = style.NoColor // It is in the fill.
	base.FG = b.ink(textColor(in, theme), dark)
	base.UnderlineColor = b.ink(base.UnderlineColor, dark)
	var shades *fade
	if len(st.Gradient) > 0 {
		shades = b.fadeOf(n, lines, dark)
	}
	top := box.Y - scroll.Y
	for y := max(b.clip.Y, top); y < min(b.clip.Bottom(), top+len(lines)); y++ {
		line := &lines[y-top]
		x := box.X - scroll.X + line.Indent(box.W, n.TextAlign())
		b.drawSpans(x, y, visualOf(n, lines, y-top), &base, dark, shades, box.X-scroll.X)
	}
}

// runsOver reports whether a line of the text of n that runs on outside of its box is at the cell p, or ends right
// before it if end is true.
func runsOver(n *dom.Node, p style.Point, end bool) bool {
	if n.Kind() != dom.Text || !n.Overflows() || !n.Clip().Contains(p) {
		return false
	}
	lines, box := n.Lines(), n.Content()
	row := p.Y - box.Y
	if row < 0 || row >= len(lines) {
		return false
	}
	line := &lines[row]
	col := p.X - box.X - line.Indent(box.W, n.TextAlign())
	return col >= 0 && (col < line.Width || end && col == line.Width)
}

// drawSpans draws spans from column x of row y on. What they leave open comes from base, whose colors are ready, or
// from shades, which begins at column left.
func (b *brush) drawSpans(x, y int, spans []text.Span, base *style.Ink, dark bool, shades *fade, left int) {
	for i := range spans {
		if x >= b.clip.Right() {
			return
		}
		span := &spans[i]
		ink := *base
		if span.Ink != (style.Ink{}) {
			overlay.Set(&ink.FG, b.ink(span.FG, dark))
			ink.BG = b.ground(span.BG, dark)
			overlay.Flags(&ink.Attrs, span.Attrs, style.Regular)
			overlay.Set(&ink.Underline, span.Underline)
			overlay.Set(&ink.UnderlineColor, b.ink(span.UnderlineColor, dark))
			overlay.Set(&ink.Link, span.Link)
		}
		if shades == nil || span.FG != style.NoColor {
			x = b.write(x, y, span.Text, &ink)
			continue
		}
		for rest, state := span.Text, -1; rest != "" && x < b.clip.Right(); {
			var cluster string
			var width int
			cluster, rest, width, state = uni.NextCluster(rest, state)
			if at := x - left - shades.from; at >= 0 && at < len(shades.colors) {
				ink.FG = shades.colors[at]
			}
			if width > 0 {
				x = b.write(x, y, cluster, &ink)
			}
		}
	}
}

// fadeOf returns the colors of the gradient that the text of n runs through. It goes from the first column that any
// line begins in to the last that one ends in, so that equal columns have equal colors.
func (b *brush) fadeOf(n *dom.Node, lines []typeset.Line, dark bool) *fade {
	stops := n.Style().Gradient
	kept := &textDataOf(n, lines).fade
	width, align := n.Content().W, n.TextAlign()
	from, to := lines[0].Indent(width, align), 0
	for i := range lines {
		indent := lines[i].Indent(width, align)
		from, to = min(from, indent), max(to, indent+lines[i].Width)
	}
	count := max(to-from, 0)
	if kept.dark == dark && kept.own == b.fg && kept.from == from && len(kept.colors) == count &&
		slices.Equal(kept.stops, stops) {
		return kept
	}
	kept.stops, kept.dark, kept.own, kept.from = stops, dark, b.fg, from
	kept.colors = make([]style.Color, count)
	for i := range kept.colors {
		kept.colors[i] = b.ink(style.Gradient(float64(i)/float64(max(count-1, 1)), stops...), dark)
	}
	return kept
}
