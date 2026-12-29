package controls

import (
	"fmt"
	"unicode/utf8"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
)

// Login completes a city and hides a password.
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
