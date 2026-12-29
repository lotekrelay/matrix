package controls

import (
	"strings"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Pizza constrains a MultiSelect to between one and three selections.
var Pizza = component.View(func(c *state.Ctx) element.Node {
	toppings, setToppings := state.UseState(c, []string{"basil"})

	return component.Col(component.Props{Gap: 1},
		component.MultiSelect(component.MultiSelectProps[string]{
			Label: "Toppings", Min: 1, Max: 3,
			Value: state.Bind(toppings, setToppings),
			Options: []component.Choice[string]{
				{Label: "Basil", Value: "basil"},
				{Label: "Mushrooms", Value: "mushrooms"},
				{Label: "Olives", Value: "olives"},
				{Label: "Onions", Value: "onions"},
				{Label: "Peppers", Value: "peppers"},
			},
		}),
		component.Text("With "+strings.Join(toppings, ", ")),
	)
})

// Months displays a MultiSelect with an interactive search filter.
var Months = component.View(func(c *state.Ctx) element.Node {
	options := make([]component.Choice[time.Month], 12)
	for i := range options {
		month := time.Month(i + 1)
		options[i] = component.Choice[time.Month]{
			Label: month.String(), Value: month,
		}
	}

	return component.MultiSelect(
		component.MultiSelectProps[time.Month]{
			Label: "Months", Options: options,
			Filter: component.Filter{Show: true},
			Value:  state.Default([]time.Month{time.May}),
		},
	)
})
