package controls

import (
	"slices"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Shopping adds what is typed to a list on Enter.
var Shopping = component.View(func(c *state.Ctx) element.Node {
	item, setItem := state.UseState(c, "")
	list, setList := state.UseState(c, []string{"Bread"})
	add := func(typed string) {
		if typed = strings.TrimSpace(typed); typed != "" {
			setList(append(slices.Clone(list), typed))
			setItem("")
		}
	}

	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Buy", Placeholder: "Milk, then Enter",
			Prefix: "+", Value: state.Bind(item, setItem),
			OnSubmit: add,
		}),
		component.Text(strings.Join(list, "\n")),
	)
})
