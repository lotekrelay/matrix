package controls

import (
	"cmp"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Shipping displays a vertical RadioGroup with a description and a disabled option.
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

// Size arranges RadioGroup options horizontally with style.Row.
func Size() element.Node {
	return component.RadioGroup(component.RadioGroupProps[string]{
		Label: "Size", FlexDirection: style.Row,
		Value: state.Default("M"),
		Options: []component.Choice[string]{
			{Label: "Small", Value: "S"},
			{Label: "Medium", Value: "M"},
			{Label: "Large", Value: "L"},
		},
	})
}

// Drink organizes RadioGroup options under named group headings.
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
