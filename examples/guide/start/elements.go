package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Order is a tree: a column with a row in it, and in that
// two columns of text.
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
