package overlays

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Beside opens a panel on the side that is chosen, or on the
// other one if there is no room.
var Beside = component.View(func(c *state.Ctx) element.Node {
	side, setSide := state.UseState(c, style.Bottom)
	option := func(
		label string, side style.Side,
	) component.Choice[style.Side] {
		return component.Choice[style.Side]{
			Label: label, Value: side,
		}
	}

	return component.Row(component.Props{
		Gap: 4, AlignItems: style.Center,
	},
		component.RadioGroup(component.RadioGroupProps[style.Side]{
			Label: "Side", Value: state.Bind(side, setSide),
			Options: []component.Choice[style.Side]{
				option("Left", style.Left),
				option("Top", style.Top),
				option("Right", style.Right),
				option("Bottom", style.Bottom),
			},
		}),
		component.Popover(component.PopoverProps{
			Label: "Weather", Side: side, Width: 22,
			Content: component.Text("Sunny, with a light wind."),
		},
			component.Button(component.ButtonProps{
				Label: "Weather",
			}),
		),
	)
})
