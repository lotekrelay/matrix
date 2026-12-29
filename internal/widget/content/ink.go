package content

import (
	"strings"

	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// solidInk returns the ink of text on the full color of tone, which it can be read on.
func solidInk(th *style.Theme, tone style.Tone) style.Ink {
	fill, ink, _ := th.Paint(style.Surface{Material: style.Solid, Tone: tone}, 0)
	return style.Ink{FG: ink, BG: fill}
}

// markLine lays ranges over the spans of a line. Those that come without an ink get that of a match.
func markLine(th *style.Theme, spans []text.Span, ranges []text.Range) []text.Span {
	if len(ranges) == 0 {
		return spans
	}
	marked := make([]text.Span, 0, len(spans)+2*len(ranges))
	within := make([]text.Range, 0, len(ranges))
	at := 0
	for _, span := range spans {
		within = within[:0]
		for _, r := range ranges {
			if r.Start >= at+len(span.Text) || r.End <= at {
				continue
			}
			if r.Ink == (style.Ink{}) {
				r.Ink = solidInk(th, style.Warning)
			}
			r.Start, r.End = r.Start-at, r.End-at
			within = append(within, r)
		}
		marked = append(marked, text.Mark(span.Text, span.Ink, within...)...)
		at += len(span.Text)
	}
	return marked
}

// plain returns the text of spans.
func plain(spans []text.Span) string {
	if len(spans) == 1 {
		return spans[0].Text
	}
	var sb strings.Builder
	for i := range spans {
		sb.WriteString(spans[i].Text)
	}
	return sb.String()
}

// joinLines returns lines as the spans of a single text.
func joinLines(lines [][]text.Span) []text.Span {
	count := len(lines)
	for _, line := range lines {
		count += len(line)
	}
	joined := make([]text.Span, 0, count)
	for i, line := range lines {
		if i > 0 {
			joined = append(joined, text.Span{Text: "\n"})
		}
		joined = append(joined, line...)
	}
	return joined
}

// breaks reports whether lines that do not fit go on in the next row.
func breaks(wrap style.TextWrap) bool { return wrap == style.WrapWord || wrap == style.WrapChar }

// paperStyle returns how a surface looks that code is on: sunk into the page, and without any reaction to the mouse.
// It begins and ends half a row in, as a block of code on a page has space around it. Where space is short, it is the
// lines of the code alone.
func paperStyle(th *style.Theme, s style.Surface) style.Style {
	if s.Material == style.MaterialAuto {
		s.Material = style.Panel
	}
	if s.Elevation == 0 {
		s.Elevation = -1
	}
	look := style.Style{
		Surface: s, When: widget.Still(th, s), Overflow: style.OverflowHidden,
		Padding: style.XY(1, widget.Spaced(th, 0, 0, 1)), Border: style.Border{Frame: style.FramePad},
	}
	if th.Density == style.Compact || s.Material == style.Plain {
		look.Border = style.Border{}
	}
	return look
}

// paperColor returns what the surface of a component is filled with whose own style is given.
func paperColor(th *style.Theme, own *style.Style) style.Color {
	if own.BG != style.NoColor {
		return own.BG
	}
	fill, _, _ := th.Paint(paperStyle(th, own.Surface).Surface, 0)
	return fill
}

// numberInk returns the ink of line numbers.
func numberInk(th *style.Theme) style.Ink { return style.Ink{FG: th.FGDisabled} }

// rail returns the style of a column that stands before text, and keeps off it by its space alone.
func rail(*style.Theme) style.Style {
	return style.Style{FlexShrink: style.Off, Padding: style.Edges{Right: 2}, Ornament: style.On}
}

// digits returns how many characters the decimal n has.
func digits(n int) int {
	count := 1
	for ; n >= 10; n /= 10 {
		count++
	}
	return count
}
