package controls

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Account demonstrates Required and Validate errors shown when a field loses focus.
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

// Profile demonstrates external Err, ReadOnly, and Disabled field states.
var Profile = component.View(func(c *state.Ctx) element.Node {
	name, setName := state.UseState(c, "ada")
	var taken error
	if name == "ada" { // Simulate a server-side validation error.
		taken = errors.New("the name ada is taken")
	}

	return component.Col(component.Props{Gap: 1},
		component.Input(component.InputProps{
			Label: "Name", Err: taken,
			Value: state.Bind(name, setName),
		}),
		component.Input(component.InputProps{
			Label: "Number", ReadOnly: true,
			Value: state.Default("1815"),
		}),
		component.Switch(component.ToggleProps{
			Label: "Newsletter", Disabled: true,
		}),
	)
})

// Booking holds the reservation data edited by [Table].
type Booking struct {
	Name   string
	Guests float64
}

// Table submits a Booking form and returns an error for parties larger than six.
func Table() element.Node {
	send := func(_ context.Context, b Booking) error {
		time.Sleep(time.Second)
		if b.Guests > 6 {
			return errors.New("no table is that large")
		}
		return nil
	}
	fields := func(b state.Binding[Booking]) element.Node {
		return element.Fragment(
			component.Input(component.InputProps{
				Label: "Name", Required: true,
				Value: b.Field(func(b *Booking) *string {
					return &b.Name
				}),
			}),
			component.NumberInput(component.NumberInputProps{
				Label: "Guests", Min: 1, Max: 10,
				Value: b.Field(func(b *Booking) *float64 {
					return &b.Guests
				}),
			}),
			SendButton(),
		)
	}
	return component.Form(component.FormProps[Booking]{
		Value:  state.Default(Booking{Guests: 2}),
		Action: send, Render: fields,
	})
}

// SendButton displays the enclosing form's status via FormStatus.
var SendButton = component.View(func(c *state.Ctx) element.Node {
	form := state.Use(c, component.FormStatus)
	status := "Ready to send"
	switch {
	case form.Pending:
		status = "Sending"
	case form.Err != nil:
		status = "Not sent"
	case form.Invalid:
		status = "Something is missing"
	}
	return component.Row(component.Props{
		Gap: 2, AlignItems: style.Center,
	},
		component.Button(component.ButtonProps{
			Label: "Send", Submit: true, Material: style.Solid,
		}),
		component.Text(status),
	)
})
