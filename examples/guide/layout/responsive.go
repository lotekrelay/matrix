package layout

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Weather shows as many days as there is room for.
func Weather() element.Node {
	days := []string{
		"Mon 21°", "Tue 23°", "Wed 19°", "Thu 18°",
		"Fri 22°", "Sat 25°", "Sun 24°",
	}
	const width = 9 // Of a day, with the space after it.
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
