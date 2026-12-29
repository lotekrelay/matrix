package controls

import (
	"errors"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Profile has an error from elsewhere, a value that can only
// be read, and a control that takes no input.
var Profile = component.View(func(c *state.Ctx) element.Node {
	name, setName := state.UseState(c, "ada")
	var taken error
	if name == "ada" { // As if a server had said so.
		taken = errors.New("the name ada is taken")
	}

	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Name", Err: taken,
			Value: state.Bind(name, setName),
		}),
		component.Input(component.InputProps{
			Label: "Number", ReadOnly: true,
			Value: state.Default("1815"),
		}),
		component.Switch(component.ToggleProps{
			Label: "Newsletter", Disabled: true,
		}),
	)
})
