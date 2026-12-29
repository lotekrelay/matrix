package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Flexing places three boxes in a row.
var Flexing = component.View(func(c *state.Ctx) element.Node {
	justify := state.UseBinding(c, state.Default(style.Start))
	grow := state.UseBinding(c, state.Default(false))

	middle := component.Props{
		Material: style.Solid, Tone: style.Primary,
		AlignSelf: style.Center,
	}
	if grow.Get() {
		middle.FlexGrow = 1
	}
	end := component.Props{
		Material: style.Tint, Tone: style.Primary,
	}
	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{
			Material: style.Panel, Height: 3, Gap: 1,
			JustifyContent: justify.Get(),
		},
			component.Box(end, component.Text(" one ")),
			component.Box(middle, component.Text(" two ")),
			component.Box(end, component.Text(" three ")),
		),
		component.Select(component.SelectProps[style.Align]{
			Label: "JustifyContent", Value: justify,
			Options: []component.Choice[style.Align]{
				{Label: "Start", Value: style.Start},
				{Label: "Center", Value: style.Center},
				{Label: "End", Value: style.End},
				{Label: "SpaceBetween", Value: style.SpaceBetween},
			},
		}),
		component.Checkbox(component.ToggleProps{
			Label: "Let two grow", Value: grow,
		}),
	)
})
