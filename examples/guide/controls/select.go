package controls

import (
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Reminder chooses a duration. None has been chosen at
// first, as no option stands for zero.
var Reminder = component.View(func(c *state.Ctx) element.Node {
	wait, setWait := state.UseState(c, time.Duration(0))

	return component.Col(component.Props{Gap: 1},
		component.Select(component.SelectProps[time.Duration]{
			Label: "Remind me", Placeholder: "Not at all",
			Value: state.Bind(wait, setWait),
			Options: []component.Choice[time.Duration]{
				{Label: "In five minutes", Value: 5 * time.Minute},
				{Label: "In an hour", Value: time.Hour},
				{Label: "Tomorrow", Value: 24 * time.Hour},
			},
		}),
		component.Text("The value is "+wait.String()),
	)
})
