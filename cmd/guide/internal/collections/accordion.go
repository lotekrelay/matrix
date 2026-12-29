package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/event"
	"github.com/lotekrelay/matrix/state"
)

// Questions renders a single-open accordion.
func Questions() element.Node {
	return component.Accordion(component.AccordionProps{
		Label:    "Questions",
		Expanded: state.Default([]string{"open"}),
		Panels: []component.Panel{
			{ID: "open", Label: "When are you open?",
				Content: component.Text(
					"From eight to six, except on Mondays.")},
			{ID: "dogs", Label: "Are dogs welcome?",
				Content: component.Text(
					"They are, and there is water at the door.")},
			{ID: "pay", Label: "Can I pay by card?", Badge: "new",
				Content: component.Text("Yes, from five euros.")},
		},
	})
}

// Settings renders a multi-open accordion with buttons
// bound to its expanded state.
var Settings = component.View(func(c *state.Ctx) element.Node {
	expanded, setExpanded := state.UseState(c, []string{"Sound"})
	openAll := func(*event.MouseEvent) {
		setExpanded([]string{"Sound", "Screen"})
	}
	closeAll := func(*event.MouseEvent) { setExpanded(nil) }
	check := func(label string) element.Node {
		return component.Checkbox(component.ToggleProps{
			Label: label,
		})
	}

	return component.Col(component.Props{Gap: 1},
		component.Row(component.Props{Gap: 1},
			component.Button(component.ButtonProps{
				Label: "Open all", OnClick: openAll,
			}),
			component.Button(component.ButtonProps{
				Label: "Close all", OnClick: closeAll,
			}),
		),
		component.Accordion(component.AccordionProps{
			Label: "Settings", Multiple: true,
			Expanded: state.Bind(expanded, setExpanded),
			Panels: []component.Panel{
				{Label: "Sound", Content: component.Col(
					component.Props{Gap: 1},
					check("Mute"), check("Click on every key"))},
				{Label: "Screen", Content: check("Dim at night")},
				{Label: "Network", Disabled: true,
					Description: "not connected"},
			},
		}),
	)
})
