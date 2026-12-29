package controls

import (
	"errors"
	"strings"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
)

// Account has two fields that say what is wrong with them
// once the user has left them.
func Account() element.Node {
	validate := func(name string) error {
		if strings.Contains(name, " ") {
			return errors.New("it must be one word")
		}
		return nil
	}
	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "User name", Required: true,
			Hint: "One word", Validate: validate,
		}),
		component.Checkbox(component.ToggleProps{
			Label: "I have read the terms", Required: true,
		}),
	)
}
