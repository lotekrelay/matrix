package collections

import (
	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Questions shows one answer at a time.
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
