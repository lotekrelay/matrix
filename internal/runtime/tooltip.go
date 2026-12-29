package runtime

import (
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/internal/dispatch"
	"github.com/lotekrelay/matrix/internal/paint"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// tooltipStyle defines the elevated panel appearance for tooltip overlays.
var tooltipStyle = style.Style{
	Padding: style.XY(1, 0), Border: style.Border{Frame: style.FramePad},
	Surface: style.Surface{Material: style.Panel, Elevation: 3, Shadow: style.On},
}

// Horizontal and vertical cell counts consumed by tooltip border and padding.
const (
	tooltipAcross = 4
	tooltipDown   = 2
)

// maxTooltip is the maximum text width of a tooltip in columns.
const maxTooltip = 60

// capShare is the blend factor used to tint shortcut keycaps against the
// tooltip surface background.
const capShare = 0.14

// overlays builds any active overlay elements (such as tooltips) to paint above
// the DOM tree.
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
			// Append the shortcut key as a styled keycap after the final line.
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

// beside positions a tooltip of the given size adjacent to tip.Anchor within
// area, trying below, above, right, and left in order. It returns ok=false if
// the tooltip does not fit on any side.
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
