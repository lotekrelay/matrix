package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Delete renders an inline destructive confirmation prompt.
var Delete = component.View(func(c *state.Ctx) element.Node {
	answer, setAnswer := state.UseState(c, "It has 48 photos")

	return component.Confirm(component.ConfirmProps{
		Title: "Delete the album?", Tone: style.Danger,
		Subtitle: answer,
		Yes:      "Delete", No: "Keep",
		OnSubmit: func(yes bool) {
			if yes {
				setAnswer("It is gone")
			} else {
				setAnswer("It is still there")
			}
		},
	})
})

// Leave renders a confirmation prompt inside a modal Dialog
// with yes highlighted initially.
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

// Overwrite renders a sequence of single-row confirmation
// prompts.
var Overwrite = component.View(func(c *state.Ctx) element.Node {
	answers := state.UseBinding(c, state.Default([]string{}))
	submit := func(yes bool) {
		said := "kept"
		if yes {
			said = "replaced"
		}
		answers.Update(func(all []string) []string {
			return append(all[:len(all):len(all)], said)
		})
	}
	files := []string{"notes.txt", "plan.txt", "cover.png"}
	at := len(answers.Get())

	rows := make([]element.Node, 0, len(files))
	for i, said := range answers.Get() {
		rows = append(rows, component.Text(files[i]+" "+said))
	}
	if at < len(files) {
		rows = append(rows, component.Confirm(component.ConfirmProps{
			FlexDirection: style.Row, OnSubmit: submit,
			Title: "Replace " + files[at] + "?",
		}))
	}
	return component.Col(component.Props{}, rows...)
})
