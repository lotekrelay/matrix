package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Delete asks before it does something that cannot be undone.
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
