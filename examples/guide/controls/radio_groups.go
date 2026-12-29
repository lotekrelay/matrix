package controls

import (
	"cmp"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Drink has its options below the headings of their groups.
var Drink = component.View(func(c *state.Ctx) element.Node {
	drink, setDrink := state.UseState(c, "")

	return component.RadioGroup(component.RadioGroupProps[string]{
		Label: "Drink", Required: true,
		Hint:  "Yours: " + cmp.Or(drink, "none yet"),
		Value: state.Bind(drink, setDrink),
		Options: []component.Choice[string]{
			{Label: "Coffee", Group: "Hot", Value: "coffee"},
			{Label: "Tea", Group: "Hot", Value: "tea"},
			{Label: "Water", Group: "Cold", Value: "water"},
			{Label: "Juice", Group: "Cold", Value: "juice"},
		},
	})
})
