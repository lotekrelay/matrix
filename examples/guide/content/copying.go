package content

import (
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
)

// Copying puts something else on the clipboard than what is
// selected: a quotation of it.
var Copying = component.View(func(c *state.Ctx) element.Node {
	copied, setCopied := state.UseState(c, "")

	quote := func(ev *event.ClipboardEvent) {
		ev.Text = "> " +
			strings.ReplaceAll(ev.Text, "\n", "\n> ")
		setCopied(ev.Text)
	}
	return component.Col(component.Props{Gap: 1},
		component.Selectable(component.SelectableProps{
			Label: "Proverb", Focusable: true,
			OnCopy: quote,
		},
			component.Text("The owl knows."),
			component.Text("It does not tell."),
		),
		component.Text("Copied:\n"+copied),
	)
})
