package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Order builds a nested column and row tree displaying a receipt.
func Order() element.Node {
	bold := style.Style{Attrs: style.Bold}
	return component.Col(component.Props{Gap: 1},
		component.Text("Your order"),
		component.Row(component.Props{Gap: 2},
			component.Col(component.Props{},
				component.Text("Espresso"),
				component.Text("Croissant"),
				component.Text("Total", bold),
			),
			component.Col(component.Props{},
				component.Text("2.40"),
				component.Text("3.10"),
				component.Text("5.50", bold),
			),
		),
	)
}

// Hours demonstrates styling, sizing, and tooltip props on a box.
func Hours() element.Node {
	return component.Box(component.Props{
		Label:    "Opening hours",
		Tooltip:  "Closed on Mondays",
		Width:    30,
		Padding:  style.XY(2, 1),
		Gap:      1,
		Material: style.Tint,
		Tone:     style.Primary,
	},
		component.Text("Opening hours", style.Style{
			Attrs: style.Bold,
		}),
		component.Text("We open at eight and close at six."),
	)
}
