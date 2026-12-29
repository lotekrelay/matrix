package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Bars push their children apart with spacers.
func Bars() element.Node {
	bar := component.Props{
		Material: style.Panel, Padding: style.XY(1, 0),
	}
	return component.Col(component.Props{Gap: 1},
		component.Row(bar,
			component.Text("Inbox"),
			component.Spacer(),
			component.Text("12 new"),
		),
		component.Row(bar,
			component.Text("‹"),
			component.Spacer(),
			component.Text("June"),
			component.Spacer(),
			component.Text("›"),
		),
	)
}
