package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Tracks has a column of six cells, and two that share
// what is left, the last with twice as much.
func Tracks() element.Node {
	return component.Grid(component.Props{
		GridTemplateColumns: []style.Dimension{
			6, style.Fr(1), style.Fr(2),
		},
		Gap: 1,
	},
		cell("6"), cell("1fr"), cell("2fr"),
		cell("a"), cell("b"), cell("c"),
	)
}

func cell(label string) element.Node {
	return component.Text(label, style.Style{
		Material: style.Tint, Tone: style.Primary,
		TextAlign: style.Center,
	})
}
