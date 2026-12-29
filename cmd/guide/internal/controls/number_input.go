package controls

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Seats binds an int count between 1 and 12, using Binding.Map to convert to float64.
var Seats = component.View(func(c *state.Ctx) element.Node {
	seats := state.UseBinding(c, state.Default(2))
	number := seats.Map(
		func(n int) float64 { return float64(n) },
		func(f float64) int { return int(f) },
	)

	return component.Col(component.Props{Gap: 1},
		component.NumberInput(component.NumberInputProps{
			Label: "Seats", Suffix: "of 12",
			Min: 1, Max: 12, Value: number,
		}),
		component.Text(fmt.Sprintf("Total $%d", seats.Get()*15)),
	)
})

// Target edits an unbounded temperature in 0.5-degree steps.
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
