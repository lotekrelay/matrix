package runtime

import (
	"github.com/lotekrelay/matrix/internal/dispatch"
	"github.com/lotekrelay/matrix/internal/paint"
	"github.com/lotekrelay/matrix/style"
	"github.com/lotekrelay/matrix/text"
)

// tooltipStyle is what a tooltip looks like. Its padding is also the least space between its text and the edge of the
// screen.
var tooltipStyle = style.Style{
	Padding: style.XY(1, 0),
	Surface: style.Surface{Material: style.Panel, Elevation: 3, Shadow: style.On},
}

// maxTooltip is how many columns the text of a tooltip can have.
const maxTooltip = 60

// overlays returns what is drawn above the tree.
func (r *Root) overlays() []paint.Overlay {
	tip, shown := r.events.Tooltip()
	if !shown {
		return nil
	}
	area := r.area()
	lines := text.Wrap(tip.Text, max(1, min(area.W-2, maxTooltip)), style.WrapWord)
	o := paint.Overlay{Style: &tooltipStyle, Theme: tip.Node.Theme()}
	size := style.Size{H: len(lines)}
	for _, line := range lines {
		size.W = max(size.W, text.Width(line)+2)
		o.Lines = append(o.Lines, []text.Span{{Text: line}})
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
