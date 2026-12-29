package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Lengths are boxes of different widths in a padded panel.
func Lengths() element.Node {
	return component.Col(component.Props{
		Material: style.Panel,
		Padding:  style.XY(2, 1),
		Gap:      1,
	},
		bar("12 cells", 12),
		bar("Half", style.Full/2),
		bar("Full - 4", style.Full-4),
		component.Box(component.Props{
			Margin:   style.Edges{Left: 6},
			Padding:  style.XY(1, 0),
			Material: style.Tint, Tone: style.Success,
		}, component.Text("Margin of 6")),
	)
}

// bar is a box that is width wide, with its padding.
func bar(name string, width style.Dimension) element.Node {
	return component.Box(component.Props{
		Width: width, Padding: style.XY(1, 0),
		Material: style.Tint, Tone: style.Primary,
	}, component.Text(name))
}
