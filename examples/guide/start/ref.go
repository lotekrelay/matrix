package start

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Measured has hold of its box, to focus and to measure it.
var Measured = component.View(func(c *state.Ctx) element.Node {
	box := state.UseRef[*element.Host](c, nil)
	size, setSize := state.UseState(c, "not measured")

	focus := func(*event.MouseEvent) { box.Current.Focus() }
	measure := func(*event.MouseEvent) {
		at := box.Current.Layout().Bounds
		setSize(fmt.Sprintf("%d by %d cells", at.W, at.H))
	}
	return component.Col(component.Props{Gap: 1},
		component.Box(component.Props{
			Ref: box, Label: "Size", Focusable: true,
			Padding: style.XY(2, 1), Material: style.Panel,
			When: style.When{
				style.Focused: {Material: style.Tint},
			},
		}, component.Text(size)),
		component.Row(component.Props{Gap: 2},
			component.Button(component.ButtonProps{
				Label: "Focus it", OnClick: focus,
			}),
			component.Button(component.ButtonProps{
				Label: "Measure it", OnClick: measure,
			}),
		),
	)
})
