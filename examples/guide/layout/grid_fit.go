package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

var months = []string{
	"January", "February", "March", "April",
	"May", "June", "July", "August",
	"September", "October", "November", "December",
}

// Year has as many columns as there is room for.
func Year() element.Node {
	key := func(month string) string { return month }
	show := func(_ int, month string) element.Node {
		return component.Text(month, style.Style{
			Material: style.Panel, TextAlign: style.Center,
		})
	}
	return component.Grid(component.Props{
		GridTemplateColumns: []style.Dimension{
			style.AutoFit(style.MinMax(11, style.Fr(1))),
		},
		Gap: 1,
	},
		element.Each(months, key, show),
	)
}
