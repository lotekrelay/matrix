package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Site is the same value in three looks.
var Site = component.View(func(c *state.Ctx) element.Node {
	name := state.UseBinding(c, state.Default("matrix"))

	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Site", Value: name, Placeholder: "name",
			Prefix: "https://", Suffix: ".dev",
			MaxLength: 12,
		}),
		component.Input(component.InputProps{
			Label: "One row", Value: name, Placeholder: "name",
			Height: 1,
		}),
		component.Input(component.InputProps{
			Label: "Plain", Value: name, Placeholder: "name",
			Material: style.Plain,
		}),
	)
})
