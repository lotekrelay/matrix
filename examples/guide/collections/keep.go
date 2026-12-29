package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Drafts has a text field in each tab, which keeps what is
// typed for as long as it is mounted.
var Drafts = component.View(func(c *state.Ctx) element.Node {
	keep, setKeep := state.UseState(c, false)
	field := func(label string) element.Node {
		return component.Input(component.InputProps{
			Label: label, Placeholder: "Type something",
		})
	}

	return component.Col(component.Props{Gap: 1},
		component.Switch(component.ToggleProps{
			Label: "KeepMounted", Value: state.Bind(keep, setKeep),
		}),
		component.Tabs(component.TabsProps{
			Label: "Drafts", KeepMounted: keep,
			Panels: []component.Panel{
				{Label: "Letter", Content: field("Letter")},
				{Label: "Postcard", Content: field("Postcard")},
			},
		}),
	)
})
