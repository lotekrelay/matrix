package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Ticket is a box with a border, a title in that, and space
// between the border and what is inside.
func Ticket() element.Node {
	return component.Box(component.Props{
		Width:   style.Full,
		Padding: style.XY(2, 1),
		Border: style.Border{
			Frame:      style.FrameRounded,
			Title:      "Night train",
			TitleAlign: style.Center,
		},
	},
		component.Text("Vienna to Venice", style.Style{
			Attrs: style.Bold,
		}),
		component.Text("21:27, coach 403, berth 6"),
	)
}
