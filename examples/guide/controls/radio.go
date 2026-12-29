package controls

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Shipping is one of three. The last cannot be chosen.
var Shipping = component.View(func(c *state.Ctx) element.Node {
	days, setDays := state.UseState(c, 5)
	arrives := map[int]string{5: "next week", 2: "on Friday"}

	return component.Col(component.Props{Gap: 1},
		component.RadioGroup(component.RadioGroupProps[int]{
			Label: "Shipping",
			Value: state.Bind(days, setDays),
			Options: []component.Choice[int]{
				{Label: "Standard", Value: 5},
				{Label: "Express", Description: "$9", Value: 2},
				{Label: "Today", Disabled: true, Value: 0},
			},
		}),
		component.Text("It arrives "+arrives[days]),
	)
})
