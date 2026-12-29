package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Alignment is a choice of one: a toggle is on if the
// choice is its own, and turning it on makes it so.
var Alignment = component.View(func(c *state.Ctx) element.Node {
	align, setAlign := state.UseState(c, style.Start)
	option := func(label string, a style.Align) element.Node {
		return component.Toggle(component.ToggleProps{
			Label: label,
			Value: state.Bind(align == a, func(bool) {
				setAlign(a)
			}),
		})
	}

	return component.Col(component.Props{Gap: 1},
		component.ButtonGroup(component.Props{Label: "Align"},
			option("Left", style.Start),
			option("Middle", style.Center),
			option("Right", style.End),
		),
		component.Text("Roses are red", style.Style{
			TextAlign: align,
		}),
	)
})
