package controls

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Site binds three Input style variants to a shared value.
var Site = component.View(func(c *state.Ctx) element.Node {
	name := state.UseBinding(c, state.Default("matrix"))

	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Site", Value: name, Placeholder: "name",
			Prefix: "https://", Suffix: ".dev",
			MaxLength: 12,
		}),
		component.Input(component.InputProps{
			Label: "One row", Value: name, Placeholder: "name",
			Height: 1,
		}),
		component.Input(component.InputProps{
			Label: "Plain", Value: name, Placeholder: "name",
			Material: style.Plain,
		}),
	)
})

// Login demonstrates autocomplete Suggestions and a masked password Input.
var Login = component.View(func(c *state.Ctx) element.Node {
	password, setPassword := state.UseState(c, "")
	cities := []string{"Lisbon", "Liverpool", "London", "Lyon"}
	length := utf8.RuneCountInString(password)

	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "City", Placeholder: "Type an L",
			Suggestions: cities,
		}),
		component.Input(component.InputProps{
			Label: "Password", Mask: '•',
			Value: state.Bind(password, setPassword),
			Hint:  fmt.Sprintf("%d characters", length),
		}),
	)
})

// Shopping appends submitted input values to a list via OnSubmit.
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
