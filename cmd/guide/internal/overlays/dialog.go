package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Rename edits a file name in a modal dialog using a
// temporary draft state.
var Rename = component.View(func(c *state.Ctx) element.Node {
	name, setName := state.UseState(c, "Untitled")
	draft, setDraft := state.UseState(c, "")
	open, setOpen := state.UseState(c, false)

	start := func(*event.MouseEvent) {
		setDraft(name)
		setOpen(true)
	}
	cancel := func(*event.MouseEvent) { setOpen(false) }
	save := func() {
		setName(draft)
		setOpen(false)
	}

	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Rename", OnClick: start,
		}),
		component.Text(name),
		component.Dialog(component.DialogProps{
			Title: "Rename the file",
			Open:  state.Bind(open, setOpen),
			Actions: element.Fragment(
				component.Button(component.ButtonProps{
					Label: "Cancel", OnClick: cancel,
				}),
				component.Button(component.ButtonProps{
					Label: "Save", Material: style.Solid,
					OnClick: func(*event.MouseEvent) { save() },
				}),
			),
		},
			component.Input(component.InputProps{
				Label: "Name", Value: state.Bind(draft, setDraft),
				OnSubmit: func(string) { save() },
			}),
		),
	)
})

// Plain demonstrates toggling NoClose and NoBackdrop on a
// dialog.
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
