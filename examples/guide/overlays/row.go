package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Overwrite is a question that takes one row.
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
