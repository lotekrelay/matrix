package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Contact is a column, and a row from 50 columns on. The
// address shows only then.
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
