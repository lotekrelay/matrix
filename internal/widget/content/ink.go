package content

import (
	"strings"

	"github.com/lotekrelay/matrix/internal/widget"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// solidInk returns foreground and background ink for text painted on a solid tone surface.
func solidInk(th *style.Theme, tone style.Tone) style.Ink {
	fill, ink, _ := th.Paint(style.Surface{Material: style.Solid, Tone: tone}, 0)
	return style.Ink{FG: ink, BG: fill}
}

// markLine overlays highlight ranges onto spans. Ranges with a zero Ink use the warning match highlight.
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

// plain concatenates the text of spans without styling.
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

// joinLines flattens lines into a single span slice separated by newlines.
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

// breaks reports whether wrap can split a single line across multiple rows.
func breaks(wrap style.TextWrap) bool { return wrap == style.WrapWord || wrap == style.WrapChar }

// paperStyle returns the default recessed, non-interactive surface style for code and diff blocks.
// It adds a half-row pad border except in compact density or on plain surfaces.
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

// paperColor resolves the effective background color for a component using paperStyle.
func paperColor(th *style.Theme, own *style.Style) style.Color {
	if own.BG != style.NoColor {
		return own.BG
	}
	fill, _, _ := th.Paint(paperStyle(th, own.Surface).Surface, 0)
	return fill
}

func numberInk(th *style.Theme) style.Ink { return style.Ink{FG: th.FGDisabled} }

// rail returns the style for a non-selectable gutter column padded on the right.
func rail(*style.Theme) style.Style {
	return style.Style{FlexShrink: style.Off, Padding: style.Edges{Right: 2}, Ornament: style.On}
}

// digits returns the base-10 digit count of non-negative n.
func digits(n int) int {
	count := 1
	for ; n >= 10; n /= 10 {
		count++
	}
	return count
}
