package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Tip can be closed. It has a header in place of a title.
var Tip = component.View(func(c *state.Ctx) element.Node {
	open, setOpen := state.UseState(c, true)
	show := func(*event.MouseEvent) { setOpen(true) }

	if !open {
		return component.Button(component.ButtonProps{
			Label: "Show the tip", OnClick: show,
			AlignSelf: style.Start,
		})
	}
	return component.Card(component.CardProps{
		Header: component.Row(component.Props{Gap: 1},
			component.Badge(component.BadgeProps{
				Label: "Tip", Tone: style.Warning,
			}),
			component.Text("Watering"),
		),
		OnClose: func() { setOpen(false) },
	},
		component.Text("Water plants in the evening."),
	)
})
