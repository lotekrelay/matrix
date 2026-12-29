package controls

import (
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Pizza takes from one to three toppings.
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
