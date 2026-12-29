package content

import (
	"strconv"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Selecting has text in several elements to select from.
// What is an ornament is left out.
var Selecting = component.View(func(c *state.Ctx) element.Node {
	selected, setSelected := state.UseState(c, "")

	step := func(sign, what string) element.Node {
		return component.Row(component.Props{Gap: 1},
			component.Text(sign, style.Style{
				Ornament: style.On,
			}),
			component.Text(what),
		)
	}
	return component.Col(component.Props{Gap: 1},
		component.Selectable(component.SelectableProps{
			Label: "Recipe", Focusable: true,
			CopyOnRelease: true,
			OnSelect:      setSelected,
		},
			component.Text("To make tea:", style.Style{
				Attrs: style.Bold,
			}),
			step("→", "Boil the water"),
			step("→", "Wait four minutes"),
		),
		component.Text("Selected: "+strconv.Quote(selected)),
	)
})
