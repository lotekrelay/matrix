package runtime

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dispatch"
	"github.com/lotekrelay/matrix/internal/paint"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// tooltipStyle is what a tooltip looks like: a small box above the page, with the room around its text that any box
// has. Its padding is also the least space between its text and the edge of the screen.
var tooltipStyle = style.Style{
	Padding: style.XY(1, 0), Border: style.Border{Frame: style.FramePad},
	Surface: style.Surface{Material: style.Panel, Elevation: 3, Shadow: style.On},
}

// Columns and rows that the border and the padding of a tooltip take up.
const (
	tooltipAcross = 4
	tooltipDown   = 2
)

// maxTooltip is how many columns the text of a tooltip can have.
const maxTooltip = 60

// capShare is how much of the color of its text the cap of a key takes on over the tooltip.
const capShare = 0.14

// overlays returns what is drawn above the tree.
func (r *Root) overlays() []paint.Overlay {
	tip, shown := r.events.Tooltip()
	if !shown {
		return nil
	}
	area := r.area()
	theme := tip.Node.Theme()
	lines := text.Wrap(tip.Text, max(1, min(area.W-tooltipAcross, maxTooltip)), style.WrapWord)
	o := paint.Overlay{Style: &tooltipStyle, Theme: theme}
	size := style.Size{H: len(lines) + tooltipDown}
	for i, line := range lines {
		spans, width := []text.Span{{Text: line}}, text.Width(line)
		if tip.Key != "" && i == len(lines)-1 {
			// The key that does the same stands after what the tooltip says, on a cap as a key has one.
			fill, ink, _ := theme.Paint(tooltipStyle.Surface, 0)
			key := " " + event.KeyName(tip.Key) + " "
			spans = append(spans, text.Span{Text: "  "},
				text.Span{Text: key, Ink: style.Ink{FG: ink, BG: style.Mix(fill, ink, capShare)}})
			width += 2 + text.Width(key)
		}
		size.W = max(size.W, width+tooltipAcross)
		o.Lines = append(o.Lines, spans)
	}
	at, ok := beside(tip, size, area)
	if !ok {
		return nil
	}
	o.Bounds = style.Rect{Point: at, Size: size}
	return []paint.Overlay{o}
}

// beside returns where a box of the given size fits next to what a tooltip is about: below it, or else above it, to its
// right or to its left. It is false if there is no room on any side.
func beside(tip dispatch.Tooltip, size, area style.Size) (at style.Point, ok bool) {
	a := tip.Anchor
	middle := style.Point{
		X: min(max(a.X+(a.W-size.W)/2, 0), max(area.W-size.W, 0)),
		Y: min(max(a.Y+(a.H-size.H)/2, 0), max(area.H-size.H, 0)),
	}
	switch {
	case a.Bottom()+size.H <= area.H:
		return style.Point{X: middle.X, Y: a.Bottom()}, true
	case a.Y >= size.H:
		return style.Point{X: middle.X, Y: a.Y - size.H}, true
	case size.H > area.H:
	case a.Right()+size.W <= area.W:
		return style.Point{X: a.Right(), Y: middle.Y}, true
	case a.X >= size.W:
		return style.Point{X: a.X - size.W, Y: middle.Y}, true
	}
	return style.Point{}, false
}
