package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Rename edits a name in a dialog, on a copy of it.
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
