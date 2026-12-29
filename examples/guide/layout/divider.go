package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Menu is set apart by lines in both directions.
func Menu() element.Node {
	middle := style.Style{AlignSelf: style.Center}
	return component.Col(component.Props{},
		component.Divider(component.Props{Label: "Lunch"}),
		component.Row(component.Props{Gap: 1, Height: 3},
			component.Text("Soup", middle),
			component.Divider(component.Props{
				FlexDirection: style.Column, Label: "or",
			}),
			component.Text("Salad", middle),
		),
		component.Divider(component.Props{}),
		component.Text("Served from noon to two"),
		component.Divider(component.Props{
			Border: style.Border{Frame: style.FrameDouble},
		}),
	)
}
