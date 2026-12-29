package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Looks is one card on different surfaces.
func Looks() element.Node {
	return component.Grid(component.Props{
		GridTemplateColumns: []style.Dimension{
			style.AutoFit(style.MinMax(16, style.Fr(1))),
		},
		ColumnGap: 1,
	},
		card("Flat", style.Surface{
			Elevation: style.Flat,
		}),
		card("Raised", style.Surface{
			Elevation: style.MaxElevation,
		}),
		card("Tint", style.Surface{
			Material: style.Tint, Tone: style.Success,
		}),
		card("Solid", style.Surface{
			Material: style.Solid, Tone: style.Danger,
		}),
	)
}

func card(name string, look style.Surface) element.Node {
	return component.Card(component.CardProps{
		Title: name, Subtitle: "A subtitle",
		Surface: look, Padding: style.XY(1, 0),
	})
}
