package controls

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Target moves by half a degree and has no limits.
var Target = component.View(func(c *state.Ctx) element.Node {
	celsius, setCelsius := state.UseState(c, 20.5)

	return component.Col(component.Props{Gap: 1},
		component.NumberInput(component.NumberInputProps{
			Label: "Temperature", Suffix: "°C", Step: 0.5,
			Value: state.Bind(celsius, setCelsius),
		}),
		component.Text(fmt.Sprintf("%.1f °F", celsius*9/5+32)),
	)
})
