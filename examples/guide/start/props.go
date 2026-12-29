package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/style"
)

// Hours is a box that its props make a panel of.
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
