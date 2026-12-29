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

// textData caches visual bidi spans and gradient colors for a text node's lines.
type textData struct {
	lines  []typeset.Line // Typeset slice backing the cached entries.
	visual map[int][]text.Span
	fade   fade
}

// maxVisual caps the number of cached visual-order span slices per text node.
const maxVisual = 512

// fade caches resolved per-column foreground colors for a text gradient.
type fade struct {
	stops  []style.Color
	dark   bool
	own    style.Color // Assumed terminal foreground color used during resolution.
	from   int         // Leftmost occupied text column relative to the content box.
	colors []style.Color
}

// visualOf returns line i's spans in visual left-to-right order, caching lines
// that required allocation or bidi reordering.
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

// isOf reports whether d's cached data belongs to the exact lines slice.
func (d *textData) isOf(lines []typeset.Line) bool {
	return d != nil && len(d.lines) == len(lines) && &d.lines[0] == &lines[0]
}

// textDataOf returns n's [textData] for lines, resetting the cache if lines changed.
func textDataOf(n *dom.Node, lines []typeset.Line) *textData {
	data := dataOf(n)
	if !data.text.isOf(lines) {
		data.text = &textData{lines: lines}
	}
	return data.text
}

// isPartOf reports whether non-empty slice part aliases an element of all.
func isPartOf(part, all []text.Span) bool {
	for i := range all {
		if &all[i] == &part[0] {
			return true
		}
	}
	return false
}

// drawText renders n's typeset lines, clipping to the content box unless n overflows.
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
	base.BG = style.NoColor // Surface fill already painted the background.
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

// runsOver reports whether an overflowing text line of n covers p, or ends
// immediately before p when end is true.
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

// drawSpans renders spans starting at (x, y), inheriting unspecified attributes
// from resolved base ink and applying per-column gradient colors from shades
// anchored at column left.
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

// fadeOf returns the cached per-column gradient colors for n's text, spanning
// from the leftmost line start to the rightmost line end so columns align vertically.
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
