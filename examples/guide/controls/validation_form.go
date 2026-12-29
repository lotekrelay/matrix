package controls

import (
	"context"
	"errors"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Booking is what the form edits.
type Booking struct {
	Name   string
	Guests float64
}

// Table sends a booking, which fails for a large party.
func Table() element.Node {
	send := func(_ context.Context, b Booking) error {
		time.Sleep(time.Second) // The server.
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

// SendButton says how the form around it is doing.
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
