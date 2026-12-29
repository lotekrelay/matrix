package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Message is sent on Enter, as in a chat.
var Message = component.View(func(c *state.Ctx) element.Node {
	draft, setDraft := state.UseState(c, "")
	sent, setSent := state.UseState(c, "Nothing sent yet")
	send := func(message string) {
		setSent(message)
		setDraft("")
	}

	return component.Col(component.Props{Gap: 1},
		component.Text(sent),
		component.TextArea(component.TextAreaProps{
			Label: "Message", Rows: 1, MaxRows: 4,
			Value:         state.Bind(draft, setDraft),
			SubmitOnEnter: true, OnSubmit: send,
			Hint: "Shift+Enter for a new line",
		}),
	)
})
