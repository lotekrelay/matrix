package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Weather renders as many forecast columns as fit the
// container width.
func Weather() element.Node {
	days := []string{
		"Mon 21°", "Tue 23°", "Wed 19°", "Thu 18°",
		"Fri 22°", "Sat 25°", "Sun 24°",
	}
	const width = 9 // Column width per day, including spacing.
	show := func(size style.Size) element.Node {
		n := min(max(size.W/width, 1), len(days))
		shown := make([]element.Node, n)
		for i := range shown {
			shown[i] = component.Text(days[i],
				style.Style{Width: width})
		}
		return element.Fragment(
			component.Row(component.Props{}, shown...),
			component.Text(fmt.Sprintf(
				"%d days in %d columns", n, size.W)),
		)
	}
	return component.Responsive(component.Props{
		Height: 3, Gap: 1,
	}, show)
}

// Contact switches from a column to a row at 50 columns
// wide and reveals the address.
func Contact() element.Node {
	wide := style.MinWidth(50)
	return component.Box(component.Props{
		Material: style.Panel, Padding: style.XY(1, 0),
		When: style.When{
			wide: {FlexDirection: style.Row, Gap: 2},
		},
	},
		component.Text("Ada", style.Style{
			Attrs: style.Bold,
		}),
		component.Text("Engines"),
		component.Text("12 St James's Sq", style.Style{
			Display: style.DisplayNone,
			When: style.When{
				wide: {Display: style.DisplayFlex},
			},
		}),
	)
}
