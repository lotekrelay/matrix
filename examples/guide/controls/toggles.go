package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Sound is one value with three controls.
var Sound = component.View(func(c *state.Ctx) element.Node {
	on := state.UseBinding(c, state.Default(true))
	status := "The sound is off"
	if on.Get() {
		status = "The sound is on"
	}

	return component.Col(component.Props{Gap: 1},
		component.Checkbox(component.ToggleProps{
			Label: "Checkbox", Value: on,
		}),
		component.Switch(component.ToggleProps{
			Label: "Switch", Value: on,
		}),
		component.Toggle(component.ToggleProps{
			Label: "Toggle", Value: on,
			AlignSelf: style.Start,
		}),
		component.Text(status),
	)
})
