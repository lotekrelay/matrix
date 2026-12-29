package layout

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Invitation has all the parts of a card.
var Invitation = component.View(func(c *state.Ctx) element.Node {
	answer, setAnswer := state.UseState(c, "No answer yet")
	accept := func(*event.MouseEvent) {
		setAnswer("Accepted")
	}

	return component.Card(component.CardProps{
		Title:    "Dinner",
		Subtitle: "Friday at eight",
		Footer:   component.Text(answer),
		Actions: component.Button(component.ButtonProps{
			Label: "Accept", OnClick: accept,
			Material: style.Solid, Tone: style.Primary,
		}),
	},
		component.Text("There will be soup."),
	)
})
