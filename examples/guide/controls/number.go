package controls

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Seats takes from one to twelve. The state is an int, so
// a map of the binding goes between it and the control.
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
