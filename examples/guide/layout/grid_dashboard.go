package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Dashboard has tiles in two columns and three rows. The
// first covers both columns, and the second two rows.
func Dashboard() element.Node {
	return component.Grid(component.Props{
		GridTemplateColumns: style.Repeat(2, style.Fr(1)),
		GridTemplateRows:    []style.Dimension{4, 4, 4},
		ColumnGap:           2,
	},
		tile("Requests", "1,204 a second", style.Style{
			ColumnSpan: 2,
		}),
		tile("Memory", "61%", style.Style{
			GridColumn: 2, GridRow: 2, RowSpan: 2,
		}),
		tile("Errors", "3", style.Style{}),
		tile("Queue", "17", style.Style{}),
	)
}

// tile is a panel with a name and a value. Its fill begins
// and ends half a row in, which sets it apart from the next.
func tile(name, value string, at style.Style) element.Node {
	return component.Col(component.Props{
		Style: style.Merge(style.Style{
			Surface: style.Surface{Material: style.Panel},
			Border:  style.Border{Frame: style.FramePad},
			Padding: style.XY(1, 0),
		}, at),
	},
		component.Text(name),
		component.Text(value, style.Style{
			Attrs: style.Bold,
		}),
	)
}
