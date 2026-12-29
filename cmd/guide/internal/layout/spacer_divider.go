package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Bars uses spacers to align items to the edges and
// center of a row.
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

// Menu demonstrates horizontal, vertical, labeled, and
// double-line dividers.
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
