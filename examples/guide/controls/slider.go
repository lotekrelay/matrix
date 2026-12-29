package controls

import (
	"fmt"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Tip changes a number that is shown elsewhere as well.
var Tip = component.View(func(c *state.Ctx) element.Node {
	tip, setTip := state.UseState(c, 10.0)
	const bill = 40.0

	return component.Col(component.Props{Gap: 1},
		component.Slider(component.SliderProps{
			Label: "Tip in percent", ShowValue: true,
			Min: 0, Max: 20, Step: 1, Ticks: 4,
			Value: state.Bind(tip, setTip),
		}),
		component.Text(fmt.Sprintf(
			"$%.2f and a tip of $%.2f", bill, bill*tip/100,
		)),
	)
})
