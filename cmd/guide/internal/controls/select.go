package controls

import (
	"context"
	"time"

	"github.com/lotekrelay/matrix/component"
	"github.com/lotekrelay/matrix/element"
	"github.com/lotekrelay/matrix/state"
	"github.com/lotekrelay/matrix/style"
)

// Reminder selects a time.Duration, starting unselected because no option matches zero.
var Reminder = component.View(func(c *state.Ctx) element.Node {
	wait, setWait := state.UseState(c, time.Duration(0))

	return component.Col(component.Props{Gap: 1},
		component.Select(component.SelectProps[time.Duration]{
			Label: "Remind me", Placeholder: "Not at all",
			Value: state.Bind(wait, setWait),
			Options: []component.Choice[time.Duration]{
				{Label: "In five minutes", Value: 5 * time.Minute},
				{Label: "In an hour", Value: time.Hour},
				{Label: "Tomorrow", Value: 24 * time.Hour},
			},
		}),
		component.Text("The value is "+wait.String()),
	)
})

// Language displays a Select dropdown with filtering enabled.
var Language = component.View(func(c *state.Ctx) element.Node {
	names := []string{
		"C", "Clojure", "Elixir", "Erlang", "Go", "Haskell",
		"Java", "Kotlin", "Lua", "OCaml", "Python", "Ruby",
		"Rust", "Scheme", "Swift", "Zig",
	}
	options := make([]component.Choice[string], len(names))
	for i, name := range names {
		options[i] = component.Choice[string]{
			Label: name, Value: name,
		}
	}

	return component.Select(component.SelectProps[string]{
		Label: "Language", Value: state.Default("Go"),
		Options: options,
		Filter: component.Filter{
			Show: true, Placeholder: "Search languages",
		},
	})
})

// Ticket wraps a required Select inside a Form.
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
