package start

import (
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Greeter has the text of its input, so it can use it too.
var Greeter = component.View(func(c *state.Ctx) element.Node {
	name, setName := state.UseState(c, "Ada")

	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Name", Value: state.Bind(name, setName),
		}),
		component.Text("HELLO "+strings.ToUpper(name)),
	)
})
