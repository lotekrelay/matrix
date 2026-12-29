package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Plain leaves out parts of a dialog. Escape and a click
// outside of it close it all the same.
var Plain = component.View(func(c *state.Ctx) element.Node {
	open, setOpen := state.UseState(c, false)
	noClose, setNoClose := state.UseState(c, true)
	noBackdrop, setNoBackdrop := state.UseState(c, true)
	show := func(*event.MouseEvent) { setOpen(true) }

	return component.Col(component.Props{
		Gap: 1, AlignItems: style.Start,
	},
		component.Button(component.ButtonProps{
			Label: "Open", OnClick: show,
		}),
		component.Col(component.Props{Gap: 1},
			component.Checkbox(component.ToggleProps{
				Label: "NoClose",
				Value: state.Bind(noClose, setNoClose),
			}),
			component.Checkbox(component.ToggleProps{
				Label: "NoBackdrop",
				Value: state.Bind(noBackdrop, setNoBackdrop),
			}),
		),
		component.Dialog(component.DialogProps{
			Title: "A word of advice", Width: 36,
			Open:       state.Bind(open, setOpen),
			NoClose:    noClose,
			NoBackdrop: noBackdrop,
		}, component.Text("Press Escape, or click beside this.")),
	)
})
