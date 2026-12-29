package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Seats are boxes that can have the focus. The question that
// one opens takes the focus, and keeps it until it is gone.
var Seats = component.View(func(c *state.Ctx) element.Node {
	picked, pick := state.UseState(c, "")

	seat := func(name string) element.Node {
		return component.Box(component.Props{
			Label: name, Role: "button", Focusable: true,
			Padding: style.XY(2, 0), Material: style.Panel,
			OnClick: func(*event.MouseEvent) { pick(name) },
			When: style.When{
				style.FocusVisible: {
					Material: style.Solid, Tone: style.Primary,
				},
			},
		}, component.Text(name))
	}
	var question element.Node
	if picked != "" {
		done := func(*event.MouseEvent) { pick("") }
		question = component.Row(component.Props{
			Label: "Question", FocusTrap: true, Gap: 1,
			AlignItems: style.Center,
		},
			component.Text("Take "+picked+"?"),
			component.Button(component.ButtonProps{
				Label: "Yes", AutoFocus: true, OnClick: done,
			}),
			component.Button(component.ButtonProps{
				Label: "No", OnClick: done,
			}),
		)
	}
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{Gap: 2},
			seat("1A"), seat("1B"), seat("1C")),
		question,
	)
})
