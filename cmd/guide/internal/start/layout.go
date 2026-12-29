package start

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Lengths demonstrates fixed, fractional, and margin-offset box dimensions.
func Lengths() element.Node {
	return component.Col(component.Props{
		Material: style.Panel,
		Padding:  style.XY(2, 1),
		Gap:      1,
	},
		bar("12 cells", 12),
		bar("Half", style.Full/2),
		bar("Full - 4", style.Full-4),
		component.Box(component.Props{
			Margin:   style.Edges{Left: 6},
			Padding:  style.XY(1, 0),
			Material: style.Tint, Tone: style.Success,
		}, component.Text("Margin of 6")),
	)
}

func bar(name string, width style.Dimension) element.Node {
	return component.Box(component.Props{
		Width: width, Padding: style.XY(1, 0),
		Material: style.Tint, Tone: style.Primary,
	}, component.Text(name))
}

// Flexing demonstrates interactive JustifyContent and FlexGrow options in a row.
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

// Contact switches between a one-column and two-column grid at 50 cells wide.
func Contact() element.Node {
	name := style.Style{Attrs: style.Bold}
	return component.Grid(component.Props{
		ColumnGap: 2,
		When: style.When{
			style.MinWidth(50): {
				GridTemplateColumns: []style.Dimension{
					10, style.Fr(1),
				},
				RowGap: 1,
			},
		},
	},
		component.Text("Name", name),
		component.Text("Ada Lovelace"),
		component.Text("Address", name),
		component.Text("12 St James's Square, London"),
		component.Text("Phone", name),
		component.Text("None yet"),
	)
}
