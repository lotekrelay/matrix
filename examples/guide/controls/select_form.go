package controls

import (
	"context"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Ticket is a form that needs a class to be chosen.
var Ticket = component.View(func(c *state.Ctx) element.Node {
	booked, setBooked := state.UseState(c, "nothing")
	book := func(_ context.Context, class string) error {
		setBooked(class)
		return nil
	}
	options := []component.Choice[string]{
		{Label: "First class", Value: "first"},
		{Label: "Second class", Value: "second"},
	}
	content := func(class state.Binding[string]) element.Node {
		return element.Fragment(
			component.Select(component.SelectProps[string]{
				Label: "Class", Required: true,
				Value: class, Options: options,
			}),
			component.Button(component.ButtonProps{
				Label: "Book", Submit: true,
				Material: style.Solid, AlignSelf: style.Start,
			}),
		)
	}

	return component.Col(component.Props{Gap: 1},
		component.Form(component.FormProps[string]{
			Action: book, Render: content,
		}),
		component.Text("Booked: "+booked),
	)
})
