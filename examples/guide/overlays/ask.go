package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Leave asks in a dialog, which keeps the focus until it is
// closed. Yes is highlighted at first.
var Leave = component.View(func(c *state.Ctx) element.Node {
	open, setOpen := state.UseState(c, false)
	left, setLeft := state.UseState(c, false)
	ask := func(*event.MouseEvent) { setOpen(true) }

	said := "You are here"
	if left {
		said = "You have left"
	}
	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Leave", OnClick: ask,
		}),
		component.Text(said),
		component.Dialog(component.DialogProps{
			Label: "Leave", Width: 40, NoClose: true,
			Open: state.Bind(open, setOpen),
		},
			component.Confirm(component.ConfirmProps{
				Title: "Leave the room?",
				Value: state.Default(true),
				OnSubmit: func(yes bool) {
					setLeft(yes)
					setOpen(false)
				},
			}, component.Text("The others will be told.")),
		),
	)
})
