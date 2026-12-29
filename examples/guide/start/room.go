package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Contact is a grid with one column, or with two where there
// is room for them.
func Contact() element.Node {
	name := style.Style{Attrs: style.Bold}
	return component.Grid(component.Props{
		ColumnGap: 2,
		When: style.When{
			style.MinWidth(50): {
				GridTemplateColumns: []style.Dimension{
					10, style.Fr(1),
				},
				RowGap: 1,
			},
		},
	},
		component.Text("Name", name),
		component.Text("Ada Lovelace"),
		component.Text("Address", name),
		component.Text("12 St James's Square, London"),
		component.Text("Phone", name),
		component.Text("None yet"),
	)
}
